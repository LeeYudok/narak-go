package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunConvertManifest(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.txt")
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(good, []byte("title: Good\n\nContent"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("title: Bad\n\nContent"), 0644); err != nil {
		t.Fatal(err)
	}

	badDir := filepath.Join(dir, "out", "bad.txt.md")
	if err := os.MkdirAll(badDir, 0755); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out")
	manifest := filepath.Join(dir, "index.jsonl")

	if err := os.WriteFile(manifest, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	// Missing input
	err := runConvert([]string{"-o", out, "-manifest", manifest, filepath.Join(dir, "missing.txt")})
	if err == nil {
		t.Fatal("expected error for missing input")
	}

	// All failed - preserve old index
	if data, err := os.ReadFile(manifest); err != nil || string(data) != "old" {
		t.Fatalf("old index: %q %v", data, err)
	}
	err = runConvert([]string{"-o", out, "-manifest", manifest, bad})
	if err == nil {
		t.Fatal("expected error for bad input")
	}
	data, err := os.ReadFile(manifest)
	if err != nil || string(data) != "old" {
		t.Fatal("old manifest should be preserved on all-failed")
	}

	// Partial failure - one success, one fail
	err = runConvert([]string{"-o", out, "-manifest", manifest, good, bad})
	if err == nil {
		t.Fatal("expected error for partial failure")
	}
	data, err = os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "good.txt") {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
}
