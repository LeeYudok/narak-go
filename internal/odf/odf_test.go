package odf

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTextOfPreservesInlineOrder(t *testing.T) {
	text := func(s string) *element { return &element{local: "#text", text: s} }
	span := func(s string) *element { return &element{local: "span", kids: []*element{text(s)}} }
	p := &element{local: "p", kids: []*element{
		text("이 문서는 "), span("굵게"), text(", "), span("기울임"), text("를 포함한다."),
	}}
	got := textOf(p)
	want := "이 문서는 굵게, 기울임를 포함한다."
	if got != want {
		t.Errorf("textOf = %q, want %q", got, want)
	}
}

func TestPruneEmptyColumns(t *testing.T) {
	in := [][]string{{"", "a", "b"}, {"", "1", "2"}}
	want := [][]string{{"a", "b"}, {"1", "2"}}
	if got := pruneEmptyColumns(in); !reflect.DeepEqual(got, want) {
		t.Errorf("pruneEmptyColumns = %v, want %v", got, want)
	}
}

func TestTableRowsSkipsEmptyRow(t *testing.T) {
	tbl := &element{local: "table", kids: []*element{
		row("엔터리", "값"),
		row("", ""),
		row("둘째", "2"),
	}}
	rows := tableRows(tbl)
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d: %v", len(rows), rows)
	}
}

func row(cells ...string) *element {
	r := &element{local: "table-row"}
	for _, c := range cells {
		td := &element{local: "table-cell", kids: []*element{{local: "p", kids: []*element{{local: "#text", text: c}}}}}
		r.kids = append(r.kids, td)
	}
	return r
}

func writeODFZip(t *testing.T, ext string, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rich"+ext)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConvertTextRichODT(t *testing.T) {
	contentXML := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">
  <office:body><office:text>
    <text:h text:outline-level="2">개요 제목</text:h>
    <text:p>본문 <text:a xlink:href="https://example.com/odt">링크</text:a> 및 각주<text:note><text:note-citation>1</text:note-citation><text:note-body><text:p>각주 설명</text:p></text:note-body></text:note></text:p>
    <text:list>
      <text:list-item><text:p>항목 1</text:p>
        <text:list><text:list-item><text:p>하위 항목</text:p></text:list-item></text:list>
      </text:list-item>
    </text:list>
    <text:p><draw:frame draw:name="fig1"><draw:image xlink:href="Pictures/pic1.png"/><svg:title>다이어그램</svg:title></draw:frame></text:p>
  </office:text></office:body>
</office:document-content>`
	src := writeODFZip(t, ".odt", map[string][]byte{
		"content.xml":       []byte(contentXML),
		"Pictures/pic1.png": []byte("\x89PNG\r\n\x1a\nfake"),
	})
	outDir := t.TempDir()
	if err := ConvertText(src, outDir); err != nil {
		t.Fatalf("ConvertText: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "rich.odt.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{
		"## 개요 제목",
		"[링크](https://example.com/odt)",
		"각주[^1]",
		"- 항목 1",
		"  - 하위 항목",
		"![다이어그램](rich.odt_assets/image1.png)",
		"[^1]: 각주 설명",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "rich.odt_assets", "image1.png")); err != nil {
		t.Errorf("extracted image missing: %v", err)
	}
}

func TestConvertSpreadsheetRepeatedAndSpanned(t *testing.T) {
	contentXML := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:spreadsheet>
    <table:table table:name="실적">
      <table:table-row>
        <table:table-cell table:number-columns-spanned="2"><text:p>합계</text:p></table:table-cell>
        <table:covered-table-cell/>
        <table:table-cell table:number-columns-repeated="1024"/>
      </table:table-row>
      <table:table-row table:number-rows-repeated="2">
        <table:table-cell table:number-columns-repeated="2"><text:p>10</text:p></table:table-cell>
      </table:table-row>
    </table:table>
  </office:spreadsheet></office:body>
</office:document-content>`
	src := writeODFZip(t, ".ods", map[string][]byte{"content.xml": []byte(contentXML)})
	outDir := t.TempDir()
	if err := ConvertSpreadsheet(src, outDir); err != nil {
		t.Fatalf("ConvertSpreadsheet: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "rich.ods.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{"## 실적", "|합계|합계|", "|10|10|"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if strings.Count(md, "|10|10|") != 2 {
		t.Errorf("expected 2 repeated rows in:\n%s", md)
	}
}

func TestPAE_ODT_AnnotationSeparatedFromHeading_Spec(t *testing.T) {
	contentXML := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:dc="http://purl.org/dc/elements/1.1/">
  <office:body><office:text>
    <text:h text:outline-level="1">Apache Tika <office:annotation><dc:creator>Bart Hanssens</dc:creator><dc:date>2009-10-05T19:10:26</dc:date><text:p>Tika is part of Lucene.</text:p></office:annotation>Test Document</text:h>
  </office:text></office:body>
</office:document-content>`
	src := writeODFZip(t, ".odt", map[string][]byte{"content.xml": []byte(contentXML)})
	outDir := t.TempDir()
	if err := ConvertText(src, outDir); err != nil {
		t.Fatalf("ConvertText: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "rich.odt.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{"# Apache Tika Test Document", "## Comments", "- **Bart Hanssens**: Tika is part of Lucene."} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if strings.Contains(md, "2009-10-05T19:10:26") {
		t.Errorf("annotation timestamp leaked into output:\n%s", md)
	}
}
