package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNkClassifyAnchors(t *testing.T) {
	t.Run("runClassify sorts files and rejects missing args", func(t *testing.T) {
		if err := runClassify(nil); err == nil {
			t.Fatal("expected usage error for empty args")
		}
		tmp := t.TempDir()
		inDir := filepath.Join(tmp, "in")
		outDir := filepath.Join(tmp, "out")
		if err := os.MkdirAll(inDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inDir, "doc.pdf"), []byte("%PDF-1.4\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := runClassify([]string{"-o", outDir, "-j", "1", inDir}); err != nil {
			t.Fatalf("runClassify failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(outDir, "_format", "F01_pdf", "doc.pdf")); err != nil {
			t.Errorf("classified pdf missing: %v", err)
		}
	})

	t.Run("addAnchors numbers non-empty blocks", func(t *testing.T) {
		got := addAnchors("# Title\n\nParagraph 1\n\n   \n\nParagraph 2")
		for _, want := range []string{"<!-- block: b-1 -->\n# Title", "<!-- block: b-2 -->\nParagraph 1", "<!-- block: b-3 -->\nParagraph 2"} {
			if !strings.Contains(got, want) {
				t.Errorf("addAnchors missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("runConvert anchors and non-md output formats", func(t *testing.T) {
		tmp := t.TempDir()
		inFile := filepath.Join(tmp, "note.txt")
		if err := os.WriteFile(inFile, []byte("First paragraph\n\nSecond paragraph\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, format := range []string{"md", "text", "html", "chunks"} {
			outDir := filepath.Join(tmp, "out_"+format)
			if err := runConvert([]string{"-anchors", "-F", format, "-o", outDir, inFile}); err != nil {
				t.Fatalf("runConvert(-F %s) failed: %v", format, err)
			}
			entries, err := os.ReadDir(outDir)
			if err != nil || len(entries) == 0 {
				t.Errorf("expected output file for format %s", format)
			}
		}
		if err := runConvert([]string{"-F", "bogus", "-o", filepath.Join(tmp, "out_bad"), inFile}); err == nil {
			t.Error("expected error for unsupported format bogus")
		}
	})

	t.Run("printUsage writes help without error", func(t *testing.T) {
		printUsage()
	})
}
