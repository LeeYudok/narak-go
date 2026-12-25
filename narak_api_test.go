package narak_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/internal/detect"
	"narak/internal/markdown"
	"narak/narakconvert"
)

func TestCodecForRegisteredFormats(t *testing.T) {
	for _, tc := range []struct{ input, format string }{
		{"sample.HWP", "hwp"}, {".hwt", "hwp"},
		{".hwpx", "hwpx"}, {".hwtx", "hwpx"},
		{".hml", "hwpml"}, {".hwpml", "hwpml"},
		{".docx", "docx"}, {".rtf", "rtf"}, {".odt", "odt"},
		{".xlsx", "xlsx"}, {".xlsm", "xlsx"},
		{".pptx", "pptx"}, {".pptm", "pptx"},
		{".pdf", "pdf"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			codec, err := narak.CodecFor(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := codec.Format(); got != tc.format {
				t.Fatalf("format = %q, want %q", got, tc.format)
			}
			const phrase = "Report text"
			doc := &narak.Document{Sections: []narak.Section{{Blocks: []narak.Block{
				{Paragraph: &narak.Paragraph{Text: phrase}},
				{Table: &narak.Table{Rows: 1, Cols: 1, Cells: []narak.Cell{{Text: phrase, RowSpan: 1, ColSpan: 1}}}},
			}}}}
			data, err := codec.Encode(doc)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := codec.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, section := range decoded.Sections {
				for _, block := range section.Blocks {
					if block.Paragraph != nil && strings.Contains(block.Paragraph.Text, phrase) {
						return
					}
					if block.Table != nil {
						for _, cell := range block.Table.Cells {
							if cell.Text == phrase {
								return
							}
						}
					}
				}
			}
			t.Fatalf("decoded document lost %q: %+v", phrase, decoded)
		})
	}
	if codec, err := narak.CodecFor(".xyz"); codec != nil || err == nil {
		t.Errorf("unsupported format returned codec %v, error %v", codec, err)
	}
}

func TestMarkdownEntryPoints(t *testing.T) {
	dir := t.TempDir()
	const phrase = "Quarterly report"
	for _, ext := range []string{".docx", ".rtf", ".odt", ".pptx", ".pdf", ".hwpx"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(dir, "report"+ext)
			if err := narak.WriteMarkdown(path, phrase); err != nil {
				t.Fatal(err)
			}
			got, err := narak.ToMarkdown(path)
			if err != nil {
				t.Fatal(err)
			}
			compat, err := narakconvert.ConvertToMarkdown(path, "")
			if err != nil {
				t.Fatal(err)
			}
			if got != compat.Markdown || !strings.Contains(got, phrase) {
				t.Errorf("public result %q, compatibility result %q", got, compat.Markdown)
			}
		})
	}
	empty := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := narak.ToMarkdown(empty); !errors.Is(err, markdown.ErrEmptyOutput) {
		t.Errorf("empty text: %v, want ErrEmptyOutput", err)
	}
	unknown := filepath.Join(dir, "unknown.xyz")
	if err := os.WriteFile(unknown, []byte{0, 1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	var unsupported *detect.Error
	if _, err := narak.ToMarkdown(unknown); !errors.As(err, &unsupported) || unsupported.Kind != detect.KindUnsupported {
		t.Errorf("unknown format: %v, want KindUnsupported", err)
	}
}

func TestWriteMarkdownWithTemplate(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "template.hwpx")
	if err := narak.WriteMarkdown(tpl, "# {{project}}"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "result.hwpx")
	if err := narak.WriteMarkdownWithTemplate(out, tpl, "Body text", map[string]string{"project": "Quarterly report"}); err != nil {
		t.Fatal(err)
	}
	md, err := narak.ToMarkdown(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Quarterly report", "Body text"} {
		if !strings.Contains(md, want) {
			t.Errorf("merged Markdown = %q, missing %q", md, want)
		}
	}
	if err := narak.WriteMarkdownWithTemplate(out, filepath.Join(dir, "absent.hwpx"), "Body text", nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing template: %v, want ErrNotExist", err)
	}
	if err := narak.WriteMarkdownWithTemplate(filepath.Join(dir, "result.md"), tpl, "Body text", nil); err == nil {
		t.Fatal("template write accepted a Markdown destination")
	}
}

func TestConvertDirectHWP(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.HWP")
	dst := filepath.Join(dir, "result.HWPX")
	if err := narak.WriteMarkdown(src, "Direct conversion text"); err != nil {
		t.Fatal(err)
	}
	if err := narak.Convert(src, dst); err != nil {
		t.Fatal(err)
	}
	md, err := narak.ToMarkdown(dst)
	if err != nil || !strings.Contains(md, "Direct conversion text") {
		t.Fatalf("converted document = %q, %v", md, err)
	}
}
