package narakconvert

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/docx"
	"narak/internal/hwpx"
	"narak/internal/markdown"
	"narak/internal/odf"
	"narak/internal/pdf"
	"narak/internal/pptx"
	"narak/internal/rtf"
)

func TestConvertGeneratedOfficeDocuments(t *testing.T) {
	const phrase = "Quarterly report"
	for _, tc := range []struct {
		ext   string
		codec docir.Codec
	}{
		{".docx", docx.Codec{}},
		{".hwpx", hwpx.Codec{}},
		{".odt", odf.Codec{}},
		{".pdf", pdf.Codec{}},
		{".pptx", pptx.Codec{}},
		{".rtf", rtf.Codec{}},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "report"+tc.ext)
			data, err := tc.codec.Encode(docir.FromMarkdown(phrase))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(input, data, 0o600); err != nil {
				t.Fatal(err)
			}
			res, err := ConvertToMarkdown(input, filepath.Join(dir, "markdown"))
			if err != nil {
				t.Fatal(err)
			}
			if res.Source != input || res.Format != "markdown" || !strings.Contains(res.Markdown, phrase) {
				t.Fatalf("conversion result = %+v", res)
			}
			out, err := os.ReadFile(res.Output)
			if err != nil || string(out) != res.Markdown {
				t.Fatalf("written Markdown = %q, %v, want %q", out, err, res.Markdown)
			}
		})
	}
}

func TestConvertEmptyDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ConvertToMarkdown(path, ""); !errors.Is(err, markdown.ErrEmptyOutput) {
		t.Fatalf("error = %v, want ErrEmptyOutput", err)
	}
}
