package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseFFmpegTime(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
	}{
		{"00:00:00.000000", 0},
		{"00:01:02.500000", 62500 * time.Millisecond},
		{"01:00:00.000000", time.Hour},
		{"00:00:10", 10 * time.Second},
		{"bogus", 0},
	}
	for _, tt := range tests {
		if got := parseFFmpegTime(tt.in); got != tt.want {
			t.Errorf("parseFFmpegTime(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestMp4CopyCompatible(t *testing.T) {
	if !mp4CopyCompatible("h264", "aac") {
		t.Error("h264/aac should be copy-compatible")
	}
	if mp4CopyCompatible("vp6f", "nellymoser") {
		t.Error("vp6f/nellymoser must not be copy-compatible")
	}
	if mp4CopyCompatible("h264", "nellymoser") {
		t.Error("nellymoser audio must not be copy-compatible")
	}
}

func TestDetectStreams(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"cameraVoip_4_4.flv",
		"screenshare_5_2.flv",
		"ftchat0.flv",
		"mainstream.flv",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	audio, video, err := DetectStreams(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if filepath.Base(audio) != "cameraVoip_4_4.flv" {
		t.Errorf("audio = %s, want cameraVoip_4_4.flv", filepath.Base(audio))
	}
	if filepath.Base(video) != "screenshare_5_2.flv" {
		t.Errorf("video = %s, want screenshare_5_2.flv", filepath.Base(video))
	}
}

func TestDetectStreamsMissing(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := DetectStreams(dir); err == nil {
		t.Fatal("expected error for empty directory")
	}
}

func TestResolveContentDirFolder(t *testing.T) {
	dir := t.TempDir()
	got, cleanup, err := ResolveContentDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleanup != "" {
		t.Errorf("cleanup = %q, want empty for directory input", cleanup)
	}
	if got != dir {
		t.Errorf("got %q, want %q", got, dir)
	}
}

func TestResolveContentDirZip(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "content.zip")
	if err := os.WriteFile(zipPath, makeTestZip(t), 0o644); err != nil {
		t.Fatal(err)
	}

	got, cleanup, err := ResolveContentDir(zipPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer os.RemoveAll(cleanup)

	if filepath.Base(got) != "content" {
		t.Errorf("got %q, want nested content dir", got)
	}
	if _, err := os.Stat(filepath.Join(got, "voip.flv")); err != nil {
		t.Errorf("extracted file missing: %v", err)
	}
}
