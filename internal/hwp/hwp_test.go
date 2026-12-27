package hwp

import (
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// mergedCell builds a Cell with the given address and spans plus one
// paragraph whose text is the given lines joined by newline.
func mergedCell(row, col, rowSpan, colSpan uint16, text ...string) *Cell {
	return &Cell{
		Col:     col,
		Row:     row,
		ColSpan: colSpan,
		RowSpan: rowSpan,
		Paragraphs: []*Paragraph{
			{Text: strings.Join(text, "\n")},
		},
	}
}

// TestTableToGridMergeRanges verifies that cells carrying rowSpan/colSpan
// yield exactly those merge ranges, and that the spanning region of the grid
// stays empty while the top-left origin keeps its text. This mirrors the HWP
// 5.0 layout seen in the field (e.g. 직군 1x4, 11x4 …).
func TestTableToGridMergeRanges(t *testing.T) {
	// This mirrors the HWP 5.0 layout seen in the field (e.g. 직군 1x4, 11x4 …).
	// A merged cell has a record only at its top-left origin; the spanning
	// region carries no cell record, so the grid cells there stay empty.
	tab := &Table{
		Rows: 2,
		Cols: 3,
		Cells: []*Cell{
			mergedCell(0, 0, 1, 2, "a"), // 0,0 span 1x2
			mergedCell(0, 2, 2, 1, "b"), // 0,2 span 2x1
			mergedCell(1, 0, 1, 1, "c"), // 1,0 plain (under 1x2 span)
			// No cell at (1,1) nor (1,2): both lie inside the spans above.
		},
	}
	grid, merges := tableToGrid(tab, paraMarks{})

	if len(grid) != 2 || len(grid[0]) != 3 {
		t.Fatalf("grid = %dx%d, want 2x3", len(grid), len(grid[0]))
	}
	// Origin text is kept; the spanning region is empty.
	if got := grid[0][0]; got != "a" {
		t.Errorf("grid[0][0] = %q, want a", got)
	}
	if got := grid[0][1]; got != "" {
		t.Errorf("grid[0][1] (merged col) = %q, want empty", got)
	}
	if got := grid[0][2]; got != "b" {
		t.Errorf("grid[0][2] = %q, want b", got)
	}
	if got := grid[1][0]; got != "c" {
		t.Errorf("grid[1][0] = %q, want c", got)
	}
	if got := grid[1][2]; got != "" {
		t.Errorf("grid[1][2] (merged row) = %q, want empty", got)
	}

	if len(merges) != 2 {
		t.Fatalf("merge ranges = %d, want 2", len(merges))
	}
	// Expect 1x2 at (0,0)->(0,1) and 2x1 at (0,2)->(1,2).
	want := map[[2]int]bool{
		{0, 0}: false,
		{0, 2}: false,
	}
	for _, m := range merges {
		if m.R0 == 0 && m.C0 == 0 && m.R1 == 0 && m.C1 == 1 {
			want[[2]int{0, 0}] = true
		}
		if m.R0 == 0 && m.C0 == 2 && m.R1 == 1 && m.C1 == 2 {
			want[[2]int{0, 2}] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing merge range origin %v", k)
		}
	}
}

// TestSheetFromGridCarriesMerges verifies the merge ranges reach the Sheet
// that the shared renderer consumes, so merged cells are not rendered as
// empty pipes.
func TestSheetFromGridCarriesMerges(t *testing.T) {
	tab := &Table{
		Rows: 2,
		Cols: 3,
		Cells: []*Cell{
			mergedCell(0, 0, 1, 2, "직군"),
			mergedCell(0, 2, 2, 1, "성명"),
			mergedCell(1, 0, 1, 1, "영업"),
		},
	}
	grid, merges := tableToGrid(tab, paraMarks{})
	sh := sheetFromGrid("t1", grid, merges)

	if len(sh.Merges) != 2 {
		t.Fatalf("sheet.Merges = %d, want 2", len(sh.Merges))
	}
	ok0, ok1 := false, false
	for _, m := range sh.Merges {
		if m == (model.MergeRange{R0: 0, C0: 0, R1: 0, C1: 1}) {
			ok0 = true
		}
		if m == (model.MergeRange{R0: 0, C0: 2, R1: 1, C1: 2}) {
			ok1 = true
		}
	}
	if !ok0 || !ok1 {
		t.Errorf("sheet.Merges = %+v, want (0,0)-(0,1) and (0,2)-(1,2)", sh.Merges)
	}
}

// 병합 범위는 원래 행 번호를 쓰므로 빈 행도 자리를 지켜야 한다.
func TestPAE_HWP_BlankRowKeepsMergePosition_Spec(t *testing.T) {
	grid, merges := tableToGrid(&Table{Rows: 3, Cols: 2, Cells: []*Cell{
		mergedCell(0, 0, 1, 1, "구분"),
		mergedCell(1, 0, 1, 2),
		mergedCell(2, 0, 1, 2, "합계"),
	}}, paraMarks{})
	sh := sheetFromGrid("t1", grid, merges)
	if len(sh.Rows) != 3 || len(sh.Rows[1]) != 0 || len(sh.Rows[2]) != 1 || sh.Rows[2][0].Text != "합계" {
		t.Errorf("rows = %v", sh.Rows)
	}
}
