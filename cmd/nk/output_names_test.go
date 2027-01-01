package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunConvertDuplicateOutputNames(t *testing.T) {
	for _, n := range []string{"1", "4"} {
		t.Run("workers"+n, func(t *testing.T) {
			base := t.TempDir()
			a := filepath.Join(t.TempDir(), "same.txt")
			b := filepath.Join(t.TempDir(), "same.txt")
			if err := os.WriteFile(a, []byte("a\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(b, []byte("b\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(base, "out")
			if err := runConvert([]string{"-j", n, "-o", out, a, b}); err == nil {
				t.Fatal("expected error")
			}
			assertNoOutput(t, out)
		})
	}
}

func TestRunConvertRecursiveDuplicateOutputNames(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	left := filepath.Join(root, "left", "docs")
	right := filepath.Join(root, "right", "docs")
	for _, dir := range []string{left, right} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(left, "same.txt"), []byte("left\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(right, "same.txt"), []byte("right\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(base, "out")
	if err := runConvert([]string{"-r", "-o", out, root}); err == nil {
		t.Fatal("expected error")
	}
	assertNoOutput(t, out)
}

func assertNoOutput(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no output, got %d entries", len(entries))
	}
}
