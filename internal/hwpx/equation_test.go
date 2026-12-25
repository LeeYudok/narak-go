package hwpx

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseBlocksRendersEquationToLaTeX(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eq.hwpx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("Contents/section0.xml")
	if err != nil {
		t.Fatal(err)
	}
	xmlBody := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<hs:sec>` +
		`<hp:p><hp:run><hp:t>수식:</hp:t></hp:run>` +
		`<hp:run><hp:equation><hp:script>{a + b} over {c}</hp:script></hp:equation></hp:run>` +
		`<hp:run><hp:t> 끝</hp:t></hp:run></hp:p>` +
		`</hs:sec>`
	if _, err := w.Write([]byte(xmlBody)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	blocks, err := ParseBlocks(path)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("blocks = %+v, want 1 block", blocks)
	}
	want := `수식: $\frac{a+b}{c}$ 끝`
	if blocks[0].Paragraph != want {
		t.Fatalf("paragraph = %q, want %q", blocks[0].Paragraph, want)
	}
}
