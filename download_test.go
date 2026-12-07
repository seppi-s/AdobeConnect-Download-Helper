package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testClient(t *testing.T) *http.Client {
	t.Helper()
	c, err := NewSessionClient()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDownloadFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(makeTestZip(t))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "content.zip")
	if err := DownloadFile(testClient(t), srv.URL+"/output/content.zip?download=zip", dest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
}

func TestDownloadFileRejectsLoginPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("<html>Adobe Connect Central Login</html>"), 3))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "content.zip")
	err := DownloadFile(testClient(t), srv.URL, dest)
	if !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("expected ErrAuthRequired, got %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Error("invalid download must not be kept at destination")
	}
}

func TestDownloadFileRejectsHtmlBodyWithOctetStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte("<html>login required</html>"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "content.zip")
	if err := DownloadFile(testClient(t), srv.URL, dest); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("expected ErrAuthRequired for HTML body, got %v", err)
	}
}

func TestDownloadFileHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "content.zip")
	if err := DownloadFile(testClient(t), srv.URL, dest); err == nil {
		t.Fatal("expected error for 404 response")
	}
}

func TestDownloadFileUsesSessionCookie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("BREEZESESSION"); err != nil || c.Value != "abc123" {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>login</html>"))
			return
		}
		w.Write(makeTestZip(t))
	}))
	defer srv.Close()

	client := testClient(t)
	if err := SetSessionCookie(client, srv.URL, "abc123"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "content.zip")
	if err := DownloadFile(client, srv.URL, dest); err != nil {
		t.Fatalf("unexpected error with session cookie: %v", err)
	}
}
