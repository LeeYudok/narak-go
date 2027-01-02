package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

func TestConvertMarkdownBold(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.md")
	md := "일반 **강조** 문장\n\n`" + `**코드**` + "`\n\n| **헤더** | **값** |\n| --- | --- |\n| 일반 | **굵은셀** |\n"
	if err := os.WriteFile(src, []byte(md), 0o600); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(dir, "tpl.hwpx")
	if err := narak.WriteMarkdown(tpl, "표지 문서"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		dst  string
		args []string
	}{
		{"to hwp", filepath.Join(dir, "out.hwp"), []string{"-t", filepath.Join(dir, "out.hwp"), src}},
		{"to hwpx", filepath.Join(dir, "out.hwpx"), []string{"-t", filepath.Join(dir, "out.hwpx"), src}},
		{"to hwpx with template", filepath.Join(dir, "templated.hwpx"), []string{"-t", filepath.Join(dir, "templated.hwpx"), "-template", tpl, src}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := runConvert(tc.args); err != nil {
				t.Fatalf("runConvert(%v): %v", tc.args, err)
			}
			doc, err := narak.Read(tc.dst)
			if err != nil {
				t.Fatalf("Read(%s): %v", tc.dst, err)
			}
			foundParaBold := false
			foundCode := false
			foundCellBold := false
			for _, sec := range doc.Sections {
				for _, blk := range sec.Blocks {
					if blk.Paragraph != nil {
						if strings.Contains(blk.Paragraph.Text, "**코드**") {
							foundCode = true
						}
						for _, r := range blk.Paragraph.Runs {
							if r.Text == "강조" && r.CharStyle != nil && r.CharStyle.Bold {
								foundParaBold = true
							}
						}
					}
					if blk.Table != nil {
						for _, cell := range blk.Table.Cells {
							if cell.Text == "굵은셀" && len(cell.Paragraphs) > 0 && cell.Paragraphs[0].CharStyle != nil && cell.Paragraphs[0].CharStyle.Bold {
								foundCellBold = true
							}
						}
					}
				}
			}
			if !foundParaBold || !foundCode || !foundCellBold {
				t.Fatalf("bold check failed: paraBold=%v code=%v cellBold=%v", foundParaBold, foundCode, foundCellBold)
			}
		})
	}
}
