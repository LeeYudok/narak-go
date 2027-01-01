package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunConvertPreservesSource(t *testing.T) {
	for _, flag := range []string{"-log", "-manifest"} {
		for _, kind := range []string{"direct", "hard", "soft", "directory"} {
			t.Run(flag+"/"+kind, func(t *testing.T) {
				tmp := t.TempDir()
				source := filepath.Join(tmp, "source.txt")
				if err := os.WriteFile(source, []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}

				dest := source
				input := source
				switch kind {
				case "direct":
				case "hard":
					alias := filepath.Join(tmp, "alias.txt")
					if err := os.Link(source, alias); err != nil {
						t.Skipf("hard link unavailable: %v", err)
					}
					dest = alias
				case "soft":
					alias := filepath.Join(tmp, "link.txt")
					if err := os.Symlink(source, alias); err != nil {
						t.Skipf("symlink unavailable: %v", err)
					}
					dest = alias
				case "directory":
					input = tmp
				}

				if err := runConvert([]string{flag, dest, input}); err == nil {
					t.Fatal("expected error, got nil")
				}

				got, err := os.ReadFile(source)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != "keep" {
					t.Fatalf("source modified: got %q", got)
				}
			})
		}
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(src, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "index.jsonl")
	if err := runConvert([]string{"-log", dest, "-manifest", dest, src}); err == nil {
		t.Fatal("accepted shared log and manifest")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("unexpected index: %v", err)
	}
}
