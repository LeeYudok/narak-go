package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_CellInlineObjectsAndRowSpanHeight_Spec pins #130:
//   - table total height does not double-count rowSpan > 1 cells
//   - nested tables and images inside a cell preserve their anchor ParaStyle and CharStyle
//   - multiple inline tables anchored in one cell paragraph stay in a single <hp:p>
//     with their inter-table separator run preserved across HWPX round-trips.
func TestPAE_HWPX_CellInlineObjectsAndRowSpanHeight_Spec(t *testing.T) {
	approvalBox := func(label string, sep string, inlinePrev bool) *docir.Table {
		return &docir.Table{
			Rows:           3,
			Cols:           3,
			ParaStyle:      &docir.ParaStyle{LineSpacing: 150},
			CharStyle:      &docir.CharStyle{SizePt: 13},
			InlineWithPrev: inlinePrev,
			InlineSep:      sep,
			Cells: []docir.Cell{
				{Row: 0, Col: 0, RowSpan: 3, ColSpan: 1, Width: 6798, Height: 4945, Text: label},
				{Row: 0, Col: 1, RowSpan: 3, ColSpan: 1, Width: 1303, Height: 4945},
				{Row: 0, Col: 2, RowSpan: 1, ColSpan: 1, Width: 5950, Height: 1382, Text: "담당자"},
				{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1, Width: 5950, Height: 2481},
				{Row: 2, Col: 2, RowSpan: 1, ColSpan: 1, Width: 5950, Height: 1082, Text: "확인"},
			},
		}
	}

	titleBox := &docir.Table{
		Rows:      1,
		Cols:      1,
		ParaStyle: &docir.ParaStyle{Align: "center", LineSpacing: 150},
		CharStyle: &docir.CharStyle{SizePt: 12},
		Cells: []docir.Cell{
			{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Width: 31764, Height: 5824, Text: "회의 일정 안내"},
		},
	}

	doc := (&docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{{
				Table: &docir.Table{
					Rows: 1,
					Cols: 1,
					Cells: []docir.Cell{{
						Row:     0,
						Col:     0,
						RowSpan: 1,
						ColSpan: 1,
						Width:   47909,
						Height:  69485,
						Tables: []*docir.Table{
							titleBox,
							approvalBox("기안", "", false),
							approvalBox("검토", "        ", true),
							approvalBox("품질관리", "", false),
							approvalBox("내부통제", "  ", true),
							approvalBox("정보보호", "  ", true),
						},
						Paragraphs: []docir.Paragraph{{Blank: true}},
						Order: []docir.CellPart{
							docir.CellTable,
							docir.CellParagraph,
							docir.CellTable,
							docir.CellTable,
							docir.CellParagraph,
							docir.CellTable,
							docir.CellTable,
							docir.CellTable,
						},
					}},
				},
			}},
		}},
	}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	secXML := readZipEntryText(t, out, "Contents/section0.xml")
	if strings.Contains(secXML, `height="8508"`) {
		t.Fatalf("approval table height double-counted rowSpan=3 cell (got 8508, want 4945)")
	}
	if !strings.Contains(secXML, `<hp:sz width="14051" widthRelTo="ABSOLUTE" height="4945" heightRelTo="ABSOLUTE" protect="0"/>`) {
		t.Fatalf("encoded section0.xml missing exact rowSpan-aware table height 4945")
	}
	if !strings.Contains(secXML, `<hp:t>        </hp:t>`) {
		t.Fatalf("encoded section0.xml missing 8-space inline separator between side-by-side tables")
	}
	if !strings.Contains(secXML, `<hp:t>  </hp:t>`) {
		t.Fatalf("encoded section0.xml missing 2-space inline separator between side-by-side tables")
	}
	// Verify centered title box kept a non-zero paraPrIDRef (not hardcoded 0).
	idx := strings.Index(secXML, "회의 일정 안내")
	if idx < 0 {
		t.Fatal("missing title box text")
	}
	before := secXML[:idx]
	tblPos := strings.LastIndex(before, `<hp:tbl `)
	pPos := strings.LastIndex(before[:tblPos], `<hp:p `)
	if strings.Contains(before[pPos:tblPos], `paraPrIDRef="0"`) {
		t.Fatalf("nested title table lost centered paraPrIDRef: %s", before[pPos:tblPos])
	}
}
