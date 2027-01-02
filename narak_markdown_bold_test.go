package narak_test

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/internal/docir"
)

const boldTestMarkdown = `# **보고서 제목**

**전체 굵은 문단**

일반 **부분 굵게** 설명

**앞쪽 굵게** 문장

코드 ` + "`**인라인유지**`" + ` 와 **강조**

` + "```" + `md
**코드블록유지**
` + "```" + `

| 구분 | 내용 |
| --- | --- |
| **셀전체** | 일반 **셀부분** 끝 |
| ` + "`**셀코드**`" + ` | **첫줄**<br>일반 **둘째줄** |
`

func assertBoldDocument(t *testing.T, doc *narak.Document) {
	t.Helper()
	findPara := func(substr string) *narak.Paragraph {
		for _, sec := range doc.Sections {
			for _, blk := range sec.Blocks {
				if blk.Paragraph != nil && strings.Contains(blk.Paragraph.Text, substr) {
					return blk.Paragraph
				}
			}
		}
		t.Fatalf("paragraph containing %q not found", substr)
		return nil
	}
	assertSpanBold := func(p *narak.Paragraph, target string, wantBold bool) {
		t.Helper()
		if len(p.Runs) > 0 {
			for _, r := range p.Runs {
				if strings.Contains(r.Text, target) {
					got := r.CharStyle != nil && r.CharStyle.Bold
					if got != wantBold {
						t.Errorf("para %q run %q: bold=%v, want %v (runs=%+v)", p.Text, r.Text, got, wantBold, p.Runs)
					}
					return
				}
			}
			t.Errorf("para %q: run containing %q not found in %+v", p.Text, target, p.Runs)
			return
		}
		got := p.CharStyle != nil && p.CharStyle.Bold
		if got != wantBold {
			t.Errorf("para %q: bold=%v, want %v (charStyle=%+v)", p.Text, got, wantBold, p.CharStyle)
		}
	}

	h := findPara("보고서 제목")
	if strings.Contains(h.Text, "**") {
		t.Errorf("heading kept asterisks: %q", h.Text)
	}

	full := findPara("전체 굵은 문단")
	if strings.Contains(full.Text, "**") {
		t.Errorf("full bold para kept asterisks: %q", full.Text)
	}
	assertSpanBold(full, "전체 굵은 문단", true)

	mixed := findPara("부분 굵게")
	if strings.Contains(mixed.Text, "**") {
		t.Errorf("mixed para kept asterisks: %q", mixed.Text)
	}
	assertSpanBold(mixed, "일반", false)
	assertSpanBold(mixed, "부분 굵게", true)
	assertSpanBold(mixed, "설명", false)

	lead := findPara("앞쪽 굵게")
	if strings.Contains(lead.Text, "**") {
		t.Errorf("leading bold para kept asterisks: %q", lead.Text)
	}
	assertSpanBold(lead, "앞쪽 굵게", true)
	assertSpanBold(lead, "문장", false)

	inline := findPara("**인라인유지**")
	assertSpanBold(inline, "**인라인유지**", false)
	assertSpanBold(inline, "강조", true)

	code := findPara("**코드블록유지**")
	assertSpanBold(code, "**코드블록유지**", false)

	var tbl *narak.Table
	for _, sec := range doc.Sections {
		for _, blk := range sec.Blocks {
			if blk.Table != nil {
				tbl = blk.Table
			}
		}
	}
	if tbl == nil {
		t.Fatal("table not found")
	}
	cellAt := func(r, c int) narak.Cell {
		for _, cell := range tbl.Cells {
			if cell.Row == r && cell.Col == c {
				return cell
			}
		}
		t.Fatalf("cell (%d,%d) not found", r, c)
		return narak.Cell{}
	}

	c10 := cellAt(1, 0)
	if strings.Contains(c10.Text, "**") {
		t.Errorf("cell(1,0) kept asterisks: %q", c10.Text)
	}
	if len(c10.Paragraphs) == 0 {
		t.Errorf("cell(1,0) missing styled paragraph: %+v", c10)
	} else {
		assertSpanBold(&c10.Paragraphs[0], "셀전체", true)
	}

	c11 := cellAt(1, 1)
	if strings.Contains(c11.Text, "**") {
		t.Errorf("cell(1,1) kept asterisks: %q", c11.Text)
	}
	if len(c11.Paragraphs) == 0 {
		t.Errorf("cell(1,1) missing styled paragraph: %+v", c11)
	} else {
		assertSpanBold(&c11.Paragraphs[0], "일반", false)
		assertSpanBold(&c11.Paragraphs[0], "셀부분", true)
		assertSpanBold(&c11.Paragraphs[0], "끝", false)
	}

	c20 := cellAt(2, 0)
	if !strings.Contains(c20.Text, "**셀코드**") {
		t.Errorf("cell(2,0) lost code markers: %q", c20.Text)
	}
	if len(c20.Paragraphs) != 0 && c20.Paragraphs[0].CharStyle != nil && c20.Paragraphs[0].CharStyle.Bold {
		t.Errorf("cell(2,0) should not be bold: %+v", c20.Paragraphs[0])
	}

	c21 := cellAt(2, 1)
	if strings.Contains(c21.Text, "**") {
		t.Errorf("cell(2,1) kept asterisks: %q", c21.Text)
	}
	if len(c21.Paragraphs) < 2 {
		t.Fatalf("cell(2,1) expected 2 paragraphs, got %+v", c21.Paragraphs)
	}
	assertSpanBold(&c21.Paragraphs[0], "첫줄", true)
	assertSpanBold(&c21.Paragraphs[1], "일반", false)
	assertSpanBold(&c21.Paragraphs[1], "둘째줄", true)
}

func TestMarkdownBold_WriteMarkdown(t *testing.T) {
	dir := t.TempDir()
	for _, ext := range []string{".hwpx", ".hwp"} {
		t.Run(ext, func(t *testing.T) {
			out := filepath.Join(dir, "bold"+ext)
			if err := narak.WriteMarkdown(out, boldTestMarkdown); err != nil {
				t.Fatalf("WriteMarkdown(%s): %v", ext, err)
			}
			doc, err := narak.Read(out)
			if err != nil {
				t.Fatalf("Read(%s): %v", ext, err)
			}
			assertBoldDocument(t, doc)

			md, err := narak.ToMarkdown(out)
			if err != nil {
				t.Fatalf("ToMarkdown(%s): %v", ext, err)
			}
			if !strings.Contains(md, "**코드블록유지**") || !strings.Contains(md, "**인라인유지**") {
				t.Errorf("ToMarkdown lost code markers:\n%s", md)
			}
			if strings.Contains(md, "**전체 굵은 문단**") || strings.Contains(md, "**부분 굵게**") || strings.Contains(md, "**셀전체**") {
				t.Errorf("ToMarkdown kept bold markers:\n%s", md)
			}

			if ext == ".hwpx" {
				zr, err := zip.OpenReader(out)
				if err != nil {
					t.Fatal(err)
				}
				defer zr.Close()
				var headerXML, sectionXML string
				for _, f := range zr.File {
					if f.Name == "Contents/header.xml" || f.Name == "Contents/section0.xml" {
						rc, err := f.Open()
						if err != nil {
							t.Fatal(err)
						}
						b, err := io.ReadAll(rc)
						rc.Close()
						if err != nil {
							t.Fatal(err)
						}
						if f.Name == "Contents/header.xml" {
							headerXML = string(b)
						} else {
							sectionXML = string(b)
						}
					}
				}
				if !strings.Contains(headerXML, "<hh:bold/>") {
					t.Errorf("Contents/header.xml missing <hh:bold/>")
				}
				if !strings.Contains(sectionXML, "전체 굵은 문단") || strings.Contains(sectionXML, "**전체 굵은 문단**") {
					t.Errorf("Contents/section0.xml unexpected bold paragraph")
				}
			}
		})
	}
}

func TestMarkdownBold_WriteMarkdownWithTemplate(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "tpl.hwpx")
	if err := narak.WriteMarkdown(tpl, "**양식:** {{project}}"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "merged.hwpx")
	if err := narak.WriteMarkdownWithTemplate(out, tpl, boldTestMarkdown, map[string]string{"project": "굵게 테스트"}); err != nil {
		t.Fatalf("WriteMarkdownWithTemplate: %v", err)
	}
	doc, err := narak.Read(out)
	if err != nil {
		t.Fatalf("Read merged: %v", err)
	}
	assertBoldDocument(t, doc)
	md := docir.ToMarkdown(doc)
	if !strings.Contains(md, "양식: 굵게 테스트") {
		t.Errorf("template slot missing in:\n%s", md)
	}
}

func TestMarkdownBold_Convert(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "input.md")
	if err := os.WriteFile(src, []byte(boldTestMarkdown), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".hwpx", ".hwp"} {
		t.Run(ext, func(t *testing.T) {
			dst := filepath.Join(dir, "out"+ext)
			if err := narak.Convert(src, dst); err != nil {
				t.Fatalf("Convert(%s): %v", ext, err)
			}
			doc, err := narak.Read(dst)
			if err != nil {
				t.Fatalf("Read(%s): %v", ext, err)
			}
			assertBoldDocument(t, doc)
		})
	}
}

func TestMarkdownBold_PreservesOtherFormatsAndRead(t *testing.T) {
	dir := t.TempDir()
	const sample = "문장 **유지** 끝"

	docxPath := filepath.Join(dir, "plain.docx")
	if err := narak.WriteMarkdown(docxPath, sample); err != nil {
		t.Fatal(err)
	}
	mdOut, err := narak.ToMarkdown(docxPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mdOut, "**유지**") {
		t.Errorf("docx output altered bold markers: %q", mdOut)
	}

	mdPath := filepath.Join(dir, "plain.md")
	if err := narak.WriteMarkdown(mdPath, sample); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "**유지**") {
		t.Errorf("md output altered bold markers: %q", string(raw))
	}
	doc, err := narak.Read(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Sections[0].Blocks[0].Paragraph
	if p.Text != sample || p.CharStyle != nil || len(p.Runs) != 0 {
		t.Errorf("Read(.md) altered markdown paragraph: %+v", p)
	}
}
