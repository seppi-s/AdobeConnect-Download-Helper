package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func makeTestZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("content/voip.flv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("fake flv")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
