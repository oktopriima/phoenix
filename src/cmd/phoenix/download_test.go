package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarGz(t *testing.T, files map[string]string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestExtractStripsTheTopDirectory(t *testing.T) {
	dst := t.TempDir()
	err := extractTarGz(tarGz(t, map[string]string{
		"phoenix-master/go.mod":     "module x\n",
		"phoenix-master/pkg/a/a.go": "package a\n",
		"pax_global_header":         "ignored",
	}), dst)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "pkg/a/a.go")); err != nil || string(b) != "package a\n" {
		t.Fatalf("got %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "pax_global_header")); err == nil {
		t.Fatal("top-level files outside the project folder must be ignored")
	}
}

func TestExtractRejectsPathTraversal(t *testing.T) {
	for _, name := range []string{"phoenix-master/../../evil.txt", "/etc/evil.txt", "../evil.txt"} {
		dst := filepath.Join(t.TempDir(), "dst")
		err := extractTarGz(tarGz(t, map[string]string{name: "x"}), dst)
		if err == nil || !strings.Contains(err.Error(), "unsafe path") {
			t.Errorf("%q: got %v, want an unsafe path error", name, err)
		}
		if _, statErr := os.Stat(filepath.Join(dst, "..", "evil.txt")); statErr == nil {
			t.Errorf("%q: archive wrote outside the destination", name)
		}
	}
}
