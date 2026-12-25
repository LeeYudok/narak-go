package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"narak/internal/docir"
)

// withSection returns an HWPX package whose Contents/section0.xml is body,
// wrapped in an hs:sec root. The rest of the package comes from encoding an
// empty document.
func withSection(t *testing.T, body string) []byte {
	t.Helper()
	base, err := (Codec{}).Encode(&docir.Document{})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "Contents/section0.xml" {
			sec := `<?xml version="1.0" encoding="UTF-8"?><hs:sec xmlns:hs="urn:hs" xmlns:hp="urn:hp">` + body + `</hs:sec>`
			if _, err := io.WriteString(w, sec); err != nil {
				t.Fatal(err)
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(w, rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func para(text string) string {
	return `<hp:p paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0"><hp:run charPrIDRef="0"><hp:t>` + text + `</hp:t></hp:run></hp:p>`
}

// TestPAE_HWPX_BlankParagraphsAndBreaks_Spec keeps the empty lines and the
// page and column breaks of a source HWPX (#117). A report's cover page was
// spaced with empty paragraphs; the decoder dropped them and the cover ran
// into the next page. An empty paragraph that only anchors a table is the
// table's own line and gives no blank paragraph.
func TestPAE_HWPX_BlankParagraphsAndBreaks_Spec(t *testing.T) {
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Blank: true}},
		{Paragraph: &docir.Paragraph{Text: "표지"}},
		{Paragraph: &docir.Paragraph{Blank: true}},
		{Paragraph: &docir.Paragraph{Blank: true}},
		{Paragraph: &docir.Paragraph{Text: "1. 개요", Heading: 1}, PageBreak: true},
		{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{RowSpan: 1, ColSpan: 1, Text: "칸"}}}, PageBreak: true},
		{Paragraph: &docir.Paragraph{Text: "다음 단"}, ColumnBreak: true},
	}}}}).Normalize()
	if n := len(doc.Sections[0].Blocks); n != 7 {
		t.Fatalf("Normalize kept %d blocks, want 7", n)
	}
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	sec := readEntry(t, out, "Contents/section0.xml")
	if got := strings.Count(sec, `pageBreak="1"`); got != 2 {
		t.Fatalf("pageBreak=1 written %d times, want 2", got)
	}
	if got := strings.Count(sec, `columnBreak="1"`); got != 1 {
		t.Fatalf("columnBreak=1 written %d times, want 1", got)
	}

	// A Hancom-like body: the section properties sit in an empty first
	// paragraph, a table hangs in a paragraph without text, and a paragraph
	// of spaces is an empty line too.
	src := withSection(t, `<hp:p paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0"><hp:run charPrIDRef="0"><hp:secPr/><hp:ctrl><hp:colPr colCount="1"/></hp:ctrl></hp:run><hp:run charPrIDRef="0"/></hp:p>`+
		para("제목")+para("   ")+
		`<hp:p paraPrIDRef="0" styleIDRef="0" pageBreak="1" columnBreak="0"><hp:run charPrIDRef="0"><hp:tbl rowCnt="1" colCnt="1"><hp:tr><hp:tc><hp:subList>`+para("칸")+`</hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc></hp:tr></hp:tbl><hp:t/></hp:run></hp:p>`+
		para("끝"))
	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, b := range got.Sections[0].Blocks {
		switch {
		case b.Table != nil && b.PageBreak:
			kinds = append(kinds, "table+break")
		case b.Table != nil:
			kinds = append(kinds, "table")
		case b.Paragraph.Blank:
			kinds = append(kinds, "blank")
		default:
			kinds = append(kinds, b.Paragraph.Text)
		}
	}
	if want := "blank,제목,blank,table+break,끝"; strings.Join(kinds, ",") != want {
		t.Fatalf("blocks = %s, want %s", strings.Join(kinds, ","), want)
	}

	// An empty document still decodes to no blocks, though the writer gives
	// its section one empty paragraph.
	out, err = (Codec{}).Encode(&docir.Document{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err = (Codec{}).Decode(out); err != nil {
		t.Fatal(err)
	}
	if n := len(got.Sections[0].Blocks); n != 0 {
		t.Fatalf("empty document decoded to %d blocks", n)
	}
}

// TestPAE_HWPX_MultiParagraphCells_Spec keeps each paragraph of a table cell
// (#117). The decoder joined every <hp:t> of a cell with line breaks, so a
// cell of several paragraphs became one paragraph, empty lines in cells were
// lost, and the runs of one paragraph were split onto separate lines.
func TestPAE_HWPX_MultiParagraphCells_Spec(t *testing.T) {
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{{Table: &docir.Table{
		Rows: 1, Cols: 3,
		Cells: []docir.Cell{
			{Col: 0, RowSpan: 1, ColSpan: 1, Paragraphs: []docir.Paragraph{{Text: "첫 줄"}, {Blank: true}, {Text: "셋째 줄"}}},
			{Col: 1, RowSpan: 1, ColSpan: 1, Text: "한 줄"},
			{Col: 2, RowSpan: 1, ColSpan: 1},
		},
	}}}}}}).Normalize()
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
	cells := doc.Sections[0].Blocks[0].Table.Cells
	if cells[0].Text != "첫 줄\n\n셋째 줄" || len(cells[0].Paragraphs) != 3 {
		t.Fatalf("normalized cell = %q with %d paragraphs", cells[0].Text, len(cells[0].Paragraphs))
	}

	src := withSection(t, `<hp:p><hp:run><hp:tbl rowCnt="1" colCnt="1"><hp:tr><hp:tc><hp:subList>`+
		`<hp:p><hp:run><hp:t>앞</hp:t></hp:run><hp:run><hp:t>뒤</hp:t></hp:run></hp:p>`+
		`</hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc></hp:tr></hp:tbl></hp:run></hp:p>`)
	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Sections[0].Blocks[0].Table.Cells[0]
	if c.Text != "앞뒤" || len(c.Paragraphs) != 0 {
		t.Fatalf("runs of one paragraph decoded as %q with %d paragraphs, want %q", c.Text, len(c.Paragraphs), "앞뒤")
	}
}

func readEntry(t *testing.T, pkg []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	t.Fatalf("%s not in package", name)
	return ""
}
