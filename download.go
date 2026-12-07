package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DownloadFile downloads url to destPath using the given session client,
// showing simple progress, with retries, and verifies the result is a real
// zip archive. Returns ErrAuthRequired when the server answers with a login
// page instead of the file.
func DownloadFile(client *http.Client, url, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	tmp := destPath + ".part"
	defer os.Remove(tmp)

	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			fmt.Printf("   Retry %d/%d ...\n", attempt, maxAttempts)
			time.Sleep(2 * time.Second)
		}
		lastErr = downloadOnce(client, url, tmp)
		if lastErr == nil {
			break
		}
		if errors.Is(lastErr, ErrAuthRequired) {
			break
		}
	}
	if lastErr != nil {
		if errors.Is(lastErr, ErrAuthRequired) {
			return lastErr
		}
		return fmt.Errorf("download failed after %d attempts: %w", maxAttempts, lastErr)
	}

	if err := validateZip(tmp); err != nil {
		return err
	}

	return os.Rename(tmp, destPath)
}

func downloadOnce(client *http.Client, url, dest string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("server returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	if ct := resp.Header.Get("Content-Type"); strings.Contains(strings.ToLower(ct), "text/html") {
		peek, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: server returned an HTML page instead of the zip (first bytes: %q)",
			ErrAuthRequired, strings.TrimSpace(string(peek[:min(len(peek), 120)])))
	}

	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 128*1024)
	lastPct := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			if total > 0 {
				pct := int(written * 100 / total)
				if pct != lastPct {
					fmt.Printf("\r   Downloading ... %d%% (%s / %s)", pct, humanSize(written), humanSize(total))
					lastPct = pct
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			fmt.Println()
			return rerr
		}
	}
	fmt.Println()
	return f.Sync()
}

func validateZip(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		return fmt.Errorf("%w: downloaded file is an HTML/XML page, not the zip", ErrAuthRequired)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("downloaded file is not a valid zip archive (server may have returned an error page)")
	}
	defer r.Close()
	if len(r.File) == 0 {
		return fmt.Errorf("downloaded zip archive is empty")
	}
	return nil
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}
