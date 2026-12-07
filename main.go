package main

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var in = bufio.NewReader(os.Stdin)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		if err := runCommand(args); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if err := runMenu(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runCommand(args []string) error {
	switch args[0] {
	case "link":
		if len(args) != 2 {
			return fmt.Errorf("usage: adobe-connect link <url>")
		}
		return printLinks(args[1])
	case "download":
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("usage: adobe-connect download <url> [target-dir]")
		}
		dir := "."
		if len(args) == 3 {
			dir = args[2]
		}
		return downloadFlow(args[1], dir, "")
	case "merge":
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("usage: adobe-connect merge <zip-or-dir> [output.mp4]")
		}
		out := "merged.mp4"
		if len(args) == 3 {
			out = args[2]
		}
		return mergeFlow(args[1], out)
	case "run":
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("usage: adobe-connect run <url> [target-dir]")
		}
		dir := "."
		if len(args) == 3 {
			dir = args[2]
		}
		return pipelineFlow(args[1], dir)
	default:
		return fmt.Errorf("unknown command %q (valid: link, download, merge, run)", args[0])
	}
}

func runMenu() error {
	fmt.Println("============================================================")
	fmt.Println(" Adobe Connect — link fix, download & A/V merge")
	fmt.Println("============================================================")
	for {
		fmt.Println("")
		fmt.Println("  1) Build links from a pasted URL")
		fmt.Println("  2) Download content.zip")
		fmt.Println("  3) Merge zip/folder into one MP4")
		fmt.Println("  4) Full pipeline (link -> download -> merge)")
		fmt.Println("  5) Quit")
		choice := ask("Choose an option", "1")

		switch choice {
		case "1":
			if err := printLinks(askPaste("Paste the Adobe Connect link")); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			}
		case "2":
			raw := askPaste("Paste the Adobe Connect link")
			dir := ask("Save directory (created if missing)", ".")
			if err := downloadFlow(raw, dir, ""); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			}
		case "3":
			input := ask("Path to content.zip or extracted folder", "")
			out := ask("Output MP4 file", "merged.mp4")
			if err := mergeFlow(input, out); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			}
		case "4":
			raw := askPaste("Paste the Adobe Connect link")
			dir := ask("Save directory (created if missing)", ".")
			if err := pipelineFlow(raw, dir); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			}
		case "5", "q", "quit", "exit":
			fmt.Println("Bye.")
			return nil
		default:
			fmt.Println("Unknown option, try again.")
		}
	}
}

func printLinks(raw string) error {
	info, err := ParseAdobeLink(raw)
	if err != nil {
		return err
	}
	fmt.Println("")
	fmt.Println(" Room ID  :", info.RoomPath)
	fmt.Println(" Host     :", info.Base)
	fmt.Println("")
	fmt.Println(" [1] WATCH online (HTML5, proto=true):")
	fmt.Println("    ", info.ViewLink)
	fmt.Println("")
	fmt.Println(" [2] DOWNLOAD content.zip:")
	fmt.Println("    ", info.DownloadLink)
	fmt.Println("")
	return nil
}

func downloadFlow(raw, dir, name string) error {
	info, err := ParseAdobeLink(raw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create save directory %q: %w", dir, err)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if name == "" {
		name = ask("File name", "content-"+strings.ReplaceAll(info.RoomPath, "/", "-")+".zip")
	}
	dest := filepath.Join(absDir, name)

	client, err := NewSessionClient()
	if err != nil {
		return err
	}

	fmt.Println(">> Downloading")
	fmt.Println("  ", info.DownloadLink)
	fmt.Println(">> Saving to:", dest)

	err = DownloadFile(client, info.DownloadLink, dest)
	if errors.Is(err, ErrAuthRequired) {
		fmt.Println(">> This server requires a login session for the download.")
		if aerr := authenticate(client, info.Base); aerr != nil {
			return aerr
		}
		fmt.Println(">> Retrying download with the session ...")
		err = DownloadFile(client, info.DownloadLink, dest)
		if errors.Is(err, ErrAuthRequired) {
			if sess := sessionValue(client, info.Base); sess != "" {
				alt := info.DownloadLink + "&session=" + url.QueryEscape(sess)
				fmt.Println(">> Retrying with the session token in the URL ...")
				err = DownloadFile(client, alt, dest)
			}
		}
	}
	if err != nil {
		return err
	}
	fmt.Println(">> Saved:", dest)
	return nil
}

// authenticate obtains a server session: env vars first, then interactive
// login (username/password) or a pasted BREEZESESSION cookie.
func authenticate(client *http.Client, base string) error {
	if user := os.Getenv("ADOBE_USER"); user != "" {
		fmt.Printf(">> Logging in as %s (from ADOBE_USER) ...\n", user)
		return Login(client, base, user, os.Getenv("ADOBE_PASS"))
	}
	if sess := normalizeSessionInput(os.Getenv("ADOBE_SESSION")); sess != "" {
		fmt.Println(">> Using BREEZESESSION from ADOBE_SESSION.")
		return SetSessionCookie(client, base, sess)
	}

	for {
		fmt.Println("")
		fmt.Println("  1) Log in with username + password")
		fmt.Println("  2) Paste a BREEZESESSION cookie (browser dev tools -> cookies)")
		fmt.Println("  3) Abort")
		switch ask("Choose", "1") {
		case "1":
			user := ask("Username", "")
			pass, err := readPassword("Password (input hidden)")
			if err != nil {
				return err
			}
			if err := Login(client, base, user, pass); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				continue
			}
			fmt.Println(">> Logged in.")
			return nil
		case "2":
			sess := normalizeSessionInput(ask("BREEZESESSION value", ""))
			if sess == "" {
				fmt.Println("Empty value, try again.")
				continue
			}
			return SetSessionCookie(client, base, sess)
		case "3":
			return errors.New("download aborted: authentication required")
		}
	}
}

func readPassword(prompt string) (string, error) {
	fmt.Printf("%s: ", prompt)
	off := exec.Command("stty", "-echo")
	off.Stdin = os.Stdin
	if err := off.Run(); err == nil {
		defer func() {
			on := exec.Command("stty", "echo")
			on.Stdin = os.Stdin
			on.Run()
			fmt.Println()
		}()
	}
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func mergeFlow(input, output string) error {
	if err := CheckFFmpeg(); err != nil {
		return err
	}
	contentDir, cleanup, err := ResolveContentDir(input)
	if err != nil {
		return err
	}
	if cleanup != "" {
		defer os.RemoveAll(cleanup)
	}

	audio, video, err := DetectStreams(contentDir)
	if err != nil {
		return err
	}
	fmt.Println(">> Audio stream :", filepath.Base(audio))
	fmt.Println(">> Video stream :", filepath.Base(video))

	absOut, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	fmt.Println(">> Output       :", absOut)
	if err := MergeAV(audio, video, absOut); err != nil {
		return err
	}
	printPlayHint(absOut)
	return nil
}

func pipelineFlow(raw, dir string) error {
	info, err := ParseAdobeLink(raw)
	if err != nil {
		return err
	}
	if err := printLinks(raw); err != nil {
		return err
	}
	name := "content-" + strings.ReplaceAll(info.RoomPath, "/", "-") + ".zip"
	if err := downloadFlow(raw, dir, name); err != nil {
		return err
	}
	zipPath := filepath.Join(dir, name)
	out := filepath.Join(dir, "merged.mp4")
	return mergeFlow(zipPath, out)
}

func printPlayHint(path string) {
	fmt.Println("")
	fmt.Println("============================================================")
	fmt.Println(" Done:", path)
	fmt.Println(" Open in VLC -> Playback -> Speed for 1.5x / 2x.")
	fmt.Println("============================================================")
}

func ask(prompt, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	line, _ := in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func askPaste(prompt string) string {
	fmt.Printf("%s: ", prompt)
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}
