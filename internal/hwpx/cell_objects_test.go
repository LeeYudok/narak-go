package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// pngBytes is a 1x1 PNG, enough for a BinData item.
var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

// TestPAE_HWPX_CellObjects_Spec keeps the pictures and nested tables of a
// table cell, in their order among the cell's paragraphs (#121). A report kept
// its body in one large cell: the decoder ignored the picture, so a 1x1 table
// holding only that picture vanished, and the </tc> of a nested table ended
// the outer cell, so nested cells mixed into the outer table and later text
// fell out into the body.
func TestPAE_HWPX_CellObjects_Spec(t *testing.T) {
	inner := &docir.Table{Rows: 1, Cols: 2, Cells: []docir.Cell{
		{Col: 0, RowSpan: 1, ColSpan: 1, Text: "안 왼쪽"},
		{Col: 1, RowSpan: 1, ColSpan: 1, Text: "안 오른쪽"},
	}}
	img := &docir.Image{Format: "png", Data: pngBytes, Width: 5000, Height: 3000}
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{RowSpan: 1, ColSpan: 1, Images: []*docir.Image{img}}}}},
		{Table: &docir.Table{Rows: 2, Cols: 1, Cells: []docir.Cell{
			{Row: 0, RowSpan: 1, ColSpan: 1,
				Paragraphs: []docir.Paragraph{{Text: "그림 앞"}, {Blank: true}, {Text: "표 뒤"}},
				Tables:     []*docir.Table{inner},
				Images:     []*docir.Image{img},
				Order:      []docir.CellPart{docir.CellImage, docir.CellParagraph, docir.CellParagraph, docir.CellTable, docir.CellParagraph}},
			{Row: 1, RowSpan: 1, ColSpan: 1, Text: "다음 행"},
		}}},
	}}}}).Normalize()
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	sec := readEntry(t, out, "Contents/section0.xml")
	if n := strings.Count(sec, "<hp:pic "); n != 2 {
		t.Fatalf("wrote %d pictures, want 2", n)
	}
	if strings.Contains(sec, `merged="0"><hp:pic`) {
		t.Fatal("a cell picture was written outside an hp:run")
	}

	got, err := (Codec{}).Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	blocks := got.Sections[0].Blocks
	if len(blocks) != 2 {
		t.Fatalf("decoded %d blocks, want 2 tables", len(blocks))
	}
	if c := blocks[0].Table.Cells[0]; len(c.Images) != 1 || c.Text != "" || len(c.Paragraphs) != 0 {
		t.Fatalf("picture-only cell = %+v", c)
	}
	outer := blocks[1].Table
	if len(outer.Cells) != 2 || outer.Cells[1].Text != "다음 행" {
		t.Fatalf("outer table has %d cells: %+v", len(outer.Cells), outer.Cells)
	}
	if c := outer.Cells[0]; len(c.Tables) != 1 || len(c.Tables[0].Cells) != 2 || c.Tables[0].Cells[1].Text != "안 오른쪽" {
		t.Fatalf("nested table lost: %+v", c.Tables)
	}

	// The default order needs no Order, and a lone paragraph stays Text.
	plain := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{
		{RowSpan: 1, ColSpan: 1, Text: "글", Tables: []*docir.Table{inner}},
	}}}}}}}).Normalize()
	if err := docir.VerifyRoundTrip(Codec{}, plain); err != nil {
		t.Fatalf("PAE round-trip of default order failed: %v", err)
	}
	if got, err = (Codec{}).Decode(mustEncode(t, plain)); err != nil {
		t.Fatal(err)
	}
	if c := got.Sections[0].Blocks[0].Table.Cells[0]; c.Order != nil || c.Text != "글" || len(c.Paragraphs) != 0 {
		t.Fatalf("default-order cell = %+v", c)
	}
}

func mustEncode(t *testing.T, doc *docir.Document) []byte {
	t.Helper()
	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
