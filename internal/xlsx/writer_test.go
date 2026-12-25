package xlsx

import (
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_XLSX(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "값"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상태"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "정상"},
							},
						},
					},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

// TestPAE_XLSX_MultiSheetMerge_Spec pins #10: each section is its own sheet
// and merged cells survive Encode → Decode. Before the fix every section was
// written into sheet1 and merges were dropped, so real workbooks failed the
// round trip with "section count" and "cell count" mismatches.
func TestPAE_XLSX_MultiSheetMerge_Spec(t *testing.T) {
	merged := &docir.Table{
		Rows: 3,
		Cols: 3,
		Cells: []docir.Cell{
			{Row: 0, Col: 0, RowSpan: 1, ColSpan: 3, Text: "제목"},
			{Row: 1, Col: 0, RowSpan: 2, ColSpan: 1, Text: "구분"},
			{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "a"},
			{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1, Text: "b"},
			{Row: 2, Col: 1, RowSpan: 1, ColSpan: 1, Text: "c"},
			{Row: 2, Col: 2, RowSpan: 1, ColSpan: 1, Text: "d"},
		},
	}
	plain := &docir.Table{
		Rows: 1,
		Cols: 2,
		Cells: []docir.Cell{
			{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "둘째"},
			{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "시트"},
		},
	}
	doc := &docir.Document{
		Sections: []docir.Section{
			{Name: "section0", Blocks: []docir.Block{{Table: merged}}},
			{Name: "section1", Blocks: []docir.Block{{Table: plain}}},
			{Name: "section2"},
		},
	}
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}
