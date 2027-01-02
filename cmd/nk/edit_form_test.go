package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

func TestEditAdvancedFormHWPAndHWPX(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 10, G: 100, B: 200, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	for _, ext := range []string{".hwpx", ".hwp"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "form"+ext)
			dst := filepath.Join(dir, "filled"+ext)
			sealPath := filepath.Join(dir, "seal.png")
			specPath := filepath.Join(dir, "edits.json")
			if err := os.WriteFile(sealPath, pngBuf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			doc := &narak.Document{
				Sections: []narak.Section{{
					Name: "section0",
					Blocks: []narak.Block{
						{Paragraph: &narak.Paragraph{Text: "확인: □ 동의"}},
						{Paragraph: &narak.Paragraph{Text: "직인: {{SEAL}}"}},
						{Table: &narak.Table{
							Rows: 2, Cols: 2,
							Cells: []narak.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "성명"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: ""},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "기존"},
							},
						}},
					},
				}},
			}
			if err := narak.Write(src, doc); err != nil {
				t.Fatal(err)
			}
			spec := `{
				"label_cells": [{"label": "성명", "value": "홍길동"}],
				"checkboxes": [{"label": "동의", "checked": true}],
				"table_rows": [{"table_index": 0, "append_rows": [["추가", "완료"]]}],
				"images": [{"marker": "{{SEAL}}", "path": "seal.png", "width_mm": 15, "height_mm": 15}],
				"page_controls": {"header": "양식 머리말", "footer": "양식 꼬리말", "page_num": true}
			}`
			if err := os.WriteFile(specPath, []byte(spec), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runEdit([]string{"-map", specPath, "-o", dst, src}); err != nil {
				t.Fatalf("runEdit(%s): %v", ext, err)
			}
			if err := runValidate([]string{dst}); err != nil {
				t.Fatalf("runValidate(%s): %v", ext, err)
			}
			md, err := narak.ToMarkdown(dst)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"■ 동의", "홍길동", "완료"} {
				if !strings.Contains(md, want) {
					t.Errorf("missing %q in:\n%s", want, md)
				}
			}
		})
	}
}
