package main

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// CheckFFmpeg reports whether ffmpeg is available.
func CheckFFmpeg() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found — install it first:\n" +
			"  Debian/Ubuntu : sudo apt-get update && sudo apt-get install -y ffmpeg\n" +
			"  Fedora        : sudo dnf install -y ffmpeg\n" +
			"  Arch          : sudo pacman -S ffmpeg\n" +
			"  macOS         : brew install ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return fmt.Errorf("ffprobe not found — it usually ships with ffmpeg; install the ffmpeg package")
	}
	return nil
}

// ResolveContentDir accepts a zip file or an already-extracted folder and
// returns the directory holding the *.flv streams. When a temp directory is
// created for extraction it is returned in cleanup so the caller can remove it.
func ResolveContentDir(input string) (contentDir, cleanup string, err error) {
	info, err := os.Stat(input)
	if err != nil {
		return "", "", fmt.Errorf("input does not exist: %w", err)
	}

	if info.IsDir() {
		dir, err := filepath.Abs(input)
		if err != nil {
			return "", "", err
		}
		return dir, "", nil
	}

	if !strings.HasSuffix(strings.ToLower(input), ".zip") {
		return "", "", fmt.Errorf("input must be a .zip file or a directory: %s", input)
	}

	tmp, err := os.MkdirTemp("", "adobe-connect-*")
	if err != nil {
		return "", "", err
	}
	fmt.Printf(">> Extracting %s ...\n", filepath.Base(input))
	if err := extractZip(input, tmp); err != nil {
		os.RemoveAll(tmp)
		return "", "", err
	}

	dir := tmp
	if _, err := os.Stat(filepath.Join(tmp, "content")); err == nil {
		dir = filepath.Join(tmp, "content")
	}
	return dir, tmp, nil
}

func extractZip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("not a valid zip archive: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		target := filepath.Join(dest, f.Name)
		if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("zip entry escapes destination: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extractZipEntry(f, target); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}

// DetectStreams finds the primary audio and screen-share video FLV streams.
func DetectStreams(contentDir string) (audio, video string, err error) {
	findFirst := func(patterns ...string) string {
		for _, p := range patterns {
			matches, _ := filepath.Glob(filepath.Join(contentDir, p))
			if len(matches) > 0 {
				return matches[0]
			}
		}
		return ""
	}

	audio = findFirst("cameraVoip_*.flv", "voip.flv", "mainstream.flv")
	video = findFirst("screenshare_*.flv", "ftcontent*.flv")

	if audio == "" {
		return "", "", fmt.Errorf("no audio stream found in %s (looked for cameraVoip_*.flv, voip.flv, mainstream.flv)", contentDir)
	}
	if video == "" {
		return "", "", fmt.Errorf("no screen-share video stream found in %s (looked for screenshare_*.flv, ftcontent*.flv)", contentDir)
	}
	return audio, video, nil
}

// probeCodec returns the codec name of the first stream matching selector
// (e.g. "v:0", "a:0"), or "" when it cannot be determined.
func probeCodec(path, selector string) string {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-select_streams", selector,
		"-show_entries", "stream=codec_name",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// probeDuration returns the container duration, or 0 when unknown.
func probeDuration(path string) time.Duration {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		return 0
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || secs <= 0 {
		return 0
	}
	return time.Duration(secs * float64(time.Second))
}

// mp4CopyCompatible reports whether both source codecs can be stream-copied
// into an MP4 container without re-encoding.
func mp4CopyCompatible(videoCodec, audioCodec string) bool {
	return videoCodec == "h264" && audioCodec == "aac"
}

// MergeAV merges the audio and video FLV streams into a single MP4 file.
// When the source codecs are not MP4-compatible (typical for Adobe Connect:
// vp6f/nellymoser/speex) it re-encodes straight to H.264/AAC with progress
// output, otherwise it uses a fast stream copy.
func MergeAV(audio, video, output string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	vCodec := probeCodec(video, "v:0")
	aCodec := probeCodec(audio, "a:0")
	total := maxDuration(probeDuration(video), probeDuration(audio))

	fmt.Printf(">> Codecs: video=%s audio=%s\n", orUnknown(vCodec), orUnknown(aCodec))

	if mp4CopyCompatible(vCodec, aCodec) {
		fmt.Println(">> Merging (fast stream copy) ...")
		copyCmd := []string{
			"-i", audio, "-i", video,
			"-map", "0:a:0", "-map", "1:v:0",
			"-c", "copy", "-shortest",
			output,
		}
		if err := runFFmpeg(copyCmd, 0); err == nil {
			fmt.Println("\n>> Merge done (stream copy, no re-encode).")
			return validateOutput(output)
		}
		fmt.Println("\n>> Stream copy failed unexpectedly; re-encoding to H.264/AAC ...")
	} else {
		fmt.Println(">> Codecs are not MP4-compatible — re-encoding to H.264/AAC ...")
	}
	fmt.Printf(">> This can take several minutes for long recordings (%s of material).\n", total.Round(time.Second))

	encodeCmd := []string{
		"-i", audio, "-i", video,
		"-map", "0:a:0", "-map", "1:v:0",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-shortest", "-movflags", "+faststart",
		output,
	}
	if err := runFFmpeg(encodeCmd, total); err != nil {
		os.Remove(output)
		return fmt.Errorf("ffmpeg merge failed: %w", err)
	}
	fmt.Println("\n>> Merge done (re-encoded to H.264/AAC MP4).")
	return validateOutput(output)
}

// runFFmpeg executes ffmpeg and, when total is known, prints live encoding
// progress based on the encoder's -progress output.
func runFFmpeg(args []string, total time.Duration) error {
	full := append([]string{"-nostats", "-progress", "pipe:1", "-hide_banner", "-loglevel", "error", "-y"}, args...)
	cmd := exec.Command("ffmpeg", full...)
	cmd.Stderr = os.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "out_time=") {
			continue
		}
		elapsed := parseFFmpegTime(strings.TrimPrefix(line, "out_time="))
		if total > 0 {
			pct := float64(elapsed) / float64(total) * 100
			if pct > 100 {
				pct = 100
			}
			fmt.Printf("\r   Encoding ... %.0f%% (%s / %s)", pct, elapsed.Round(time.Second), total.Round(time.Second))
		} else {
			fmt.Printf("\r   Encoding ... %s done", elapsed.Round(time.Second))
		}
	}
	return cmd.Wait()
}

// parseFFmpegTime parses ffmpeg's out_time=HH:MM:SS.uuuuuu format.
func parseFFmpegTime(s string) time.Duration {
	s = strings.TrimSpace(s)
	parts := strings.SplitN(s, ".", 2)
	hms := strings.Split(parts[0], ":")
	if len(hms) != 3 {
		return 0
	}
	h, _ := strconv.Atoi(hms[0])
	m, _ := strconv.Atoi(hms[1])
	sec, _ := strconv.Atoi(hms[2])
	d := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	if len(parts) == 2 {
		if frac, err := strconv.ParseFloat("0."+parts[1], 64); err == nil {
			d += time.Duration(frac * float64(time.Second))
		}
	}
	return d
}

// validateOutput sanity-checks that the result is a playable media file.
func validateOutput(output string) error {
	info, err := os.Stat(output)
	if err != nil {
		return fmt.Errorf("output file missing after merge: %w", err)
	}
	if info.Size() == 0 {
		os.Remove(output)
		return fmt.Errorf("output file is empty — merge failed")
	}
	if d := probeDuration(output); d <= 0 {
		os.Remove(output)
		return fmt.Errorf("output file is not playable (missing metadata) — merge failed")
	}
	return nil
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
