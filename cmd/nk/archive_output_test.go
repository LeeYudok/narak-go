package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestConvertArchiveOutputDir(t *testing.T) {
	t.Chdir(t.TempDir())
	src := "docs.zip"
	out := filepath.Dir(src)
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	e, err := w.Create("guide/report.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Write([]byte("# Title\n\nBody\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runConvert([]string{"-r", src}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "report.txt.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# Title\n\nBody\n" {
		t.Fatalf("got %q", string(data))
	}
}
