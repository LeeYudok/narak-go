package hwpx

import (
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_EmptyTrailingColumn_Spec pins the table size through a round
// trip: 1,340 of 2,228 real PDFs failed PDF→HWPX with "dims got 20x95, want
// 20x96" because the decoder went through a Sheet, which drops empty cells,
// and then counted columns from the last non-empty one. An empty last column,
// an empty last row and an empty cell at the end of a merged row must all
// survive.
func TestPAE_HWPX_EmptyTrailingColumn_Spec(t *testing.T) {
	doc := &docir.Document{Sections: []docir.Section{{
		Name: "section0",
		Blocks: []docir.Block{{Table: &docir.Table{
			Rows: 3,
			Cols: 3,
			Cells: []docir.Cell{
				{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Text: "병합 머리"},
				{Row: 0, Col: 2, RowSpan: 1, ColSpan: 1},
				{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "A"},
				{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "B"},
				{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1},
				{Row: 2, Col: 0, RowSpan: 1, ColSpan: 1},
				{Row: 2, Col: 1, RowSpan: 1, ColSpan: 1},
				{Row: 2, Col: 2, RowSpan: 1, ColSpan: 1},
			},
		}}},
	}}}
	if err := docir.VerifyRoundTrip(Codec{}, doc.Normalize()); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

// TestPAE_HWPX_SourceColumnWidths_Spec keeps the column widths of a source
// HWPX (#115). A 5-column table with equal 8504 widths was rewritten with
// content-based widths, which changed row heights and turned 7 pages into 5.
// Widths equal to the automatic ones still decode as 0 so tables written from
// Markdown keep round-tripping.
func TestPAE_HWPX_SourceColumnWidths_Spec(t *testing.T) {
	texts := [][]string{
		{"편", "제목", "한 줄 목표", "선수 편", "다루는 면접 주제"},
		{"1", "설치부터 첫 실행 파일까지", "모듈 하나를 만들어 빌드한다", "없음", "모듈과 패키지, 교차 빌드, 테스트 주기"},
	}
	table := &docir.Table{Rows: 2, Cols: 5}
	for r, row := range texts {
		for c, s := range row {
			table.Cells = append(table.Cells, docir.Cell{Row: r, Col: c, RowSpan: 1, ColSpan: 1, Text: s, Width: 8504})
		}
	}
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{{Table: table}}}}}).Normalize()
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Codec{}).Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got.Sections[0].Blocks[0].Table.Cells {
		if c.Width != 8504 || c.Height != 0 {
			t.Fatalf("cell (%d,%d) size = %dx%d, want 8504x0", c.Row, c.Col, c.Width, c.Height)
		}
	}

	auto := *table
	auto.Cells = append([]docir.Cell(nil), table.Cells...)
	for i := range auto.Cells {
		auto.Cells[i].Width = 0
	}
	out, err = (Codec{}).Encode(&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{{Table: &auto}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err = (Codec{}).Decode(out); err != nil {
		t.Fatal(err)
	}
	for _, c := range got.Sections[0].Blocks[0].Table.Cells {
		if c.Width != 0 {
			t.Fatalf("automatic width of cell (%d,%d) decoded as %d", c.Row, c.Col, c.Width)
		}
	}
}
