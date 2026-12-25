package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_CellBordersAndMargins_Spec keeps table cell borderFills
// (background fill, uniform no-border, and per-side style/width/colour) and
// table/cell margins across HWPX round-trip (#120), while writer defaults
// decode back to empty/nil.
func TestPAE_HWPX_CellBordersAndMargins_Spec(t *testing.T) {
	openHeader := &docir.CellBorders{
		Left:   docir.BorderSide{Style: "none"},
		Right:  docir.BorderSide{Style: "none"},
		Top:    docir.BorderSide{Style: "solid", Width: "0.6 mm", Color: "#191919"},
		Bottom: docir.BorderSide{Style: "solid", Width: "0.6 mm", Color: "#191919"},
	}
	mixed := &docir.CellBorders{
		Left:   docir.BorderSide{Style: "solid", Width: "0.7 mm", Color: "#000000"},
		Right:  docir.BorderSide{Style: "dash", Width: "0.1 mm", Color: "#7F7F7F"},
		Top:    docir.BorderSide{Style: "none"},
		Bottom: docir.BorderSide{Style: "solid", Width: "0.4 mm", Color: "#333333"},
	}
	nested := &docir.Table{
		Rows: 1, Cols: 1,
		OutMargin: &docir.BoxMargin{Left: 0, Right: 0, Top: 0, Bottom: 0},
		Cells: []docir.Cell{{
			Row: 0, Col: 0, RowSpan: 1, ColSpan: 1,
			Text:    "안쪽 칸",
			BgColor: "#E8EEF5",
			Borders: openHeader,
			Margin:  &docir.BoxMargin{Left: 141, Right: 141, Top: 141, Bottom: 141},
		}},
	}
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Table: &docir.Table{
			Rows: 2, Cols: 3,
			OutMargin: &docir.BoxMargin{Left: 0, Right: 0, Top: 100, Bottom: 100},
			InMargin:  &docir.BoxMargin{Left: 141, Right: 141, Top: 141, Bottom: 141},
			Cells: []docir.Cell{
				{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "기본 칸"},
				{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "배경 칸", BgColor: "#D9E2F3"},
				{Row: 0, Col: 2, RowSpan: 1, ColSpan: 1, Text: "무테 배경", BgColor: "#FFF2CC", Border: "none"},
				{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상하 굵은선", BgColor: "#F2F2F2", Borders: openHeader,
					Margin: &docir.BoxMargin{Left: 141, Right: 141, Top: 141, Bottom: 141}},
				{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "변별 테두리", Borders: mixed},
				{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1, Tables: []*docir.Table{nested}, Border: "none"},
			},
		}},
	}}}}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like header: faceColor="none" must decode to empty
	// BgColor, and writer-default borderFill/margins must decode to nil/empty.
	extraBF := `<hh:borderFill id="10" threeD="0" shadow="0" centerLine="NONE" breakCellSeparateLine="0">` +
		`<hh:leftBorder type="SOLID" width="0.12 mm" color="#000000"/>` +
		`<hh:rightBorder type="SOLID" width="0.12 mm" color="#000000"/>` +
		`<hh:topBorder type="SOLID" width="0.12 mm" color="#000000"/>` +
		`<hh:bottomBorder type="SOLID" width="0.12 mm" color="#000000"/>` +
		`<hc:fillBrush><hc:winBrush faceColor="none" hatchColor="#000000" alpha="0"/></hc:fillBrush></hh:borderFill>`
	src := withHeaderAndSection(t, func(h string) string {
		return strings.Replace(h, `</hh:borderFills>`, extraBF+`</hh:borderFills>`, 1)
	}, `<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:tbl rowCnt="1" colCnt="1">`+
		`<hp:outMargin left="283" right="283" top="283" bottom="283"/>`+
		`<hp:inMargin left="510" right="510" top="141" bottom="141"/>`+
		`<hp:tr><hp:tc borderFillIDRef="10"><hp:subList>`+para("기본")+`</hp:subList>`+
		`<hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/>`+
		`<hp:cellMargin left="510" right="510" top="141" bottom="141"/></hp:tc></hp:tr>`+
		`</hp:tbl></hp:run></hp:p>`)

	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	tbl := got.Sections[0].Blocks[0].Table
	if tbl.OutMargin != nil || tbl.InMargin != nil {
		t.Fatalf("default table margins decoded as out=%+v in=%+v, want nil", tbl.OutMargin, tbl.InMargin)
	}
	c := tbl.Cells[0]
	if c.BgColor != "" || c.Border != "" || c.Borders != nil || c.Margin != nil {
		t.Fatalf("default cell style decoded as %+v, want empty/nil", c)
	}
}
