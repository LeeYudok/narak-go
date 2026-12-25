package hwpx

import (
	"testing"

	"narak/internal/xlsx/model"
)

// TestToSheetMerges verifies that cells carrying a rowSpan/colSpan collapse
// into model.MergeRange entries so the markdown renderer can expand them.
func TestToSheetMerges(t *testing.T) {
	cells := []cell{
		{row: 0, col: 0, rowSpan: 2, colSpan: 2, text: "1"},
		{row: 0, col: 2, rowSpan: 1, colSpan: 1, text: "2"},
		{row: 1, col: 2, rowSpan: 1, colSpan: 1, text: "3"},
		{row: 2, col: 0, rowSpan: 1, colSpan: 1, text: "5"},
		{row: 2, col: 1, rowSpan: 1, colSpan: 2, text: "4"},
	}
	sh := toSheet("t", cells)
	if len(sh.Merges) != 2 {
		t.Fatalf("Merges = %d, want 2", len(sh.Merges))
	}
	want := [][4]int{{0, 0, 1, 1}, {2, 1, 2, 2}}
	for i, w := range want {
		m := sh.Merges[i]
		if m.R0 != w[0] || m.C0 != w[1] || m.R1 != w[2] || m.C1 != w[3] {
			t.Errorf("Merges[%d] = %d,%d-%d,%d, want %d,%d-%d,%d",
				i, m.R0, m.C0, m.R1, m.C1, w[0], w[1], w[2], w[3])
		}
	}
	if !cellHas(sh, 0, "1") || !cellHas(sh, 1, "4") {
		t.Errorf("anchor text missing (1@col0 or 4@col1)")
	}
}

func cellHas(sh model.Sheet, col int, text string) bool {
	for _, r := range sh.Rows {
		for _, c := range r {
			if c.Col == col && c.Text == text {
				return true
			}
		}
	}
	return false
}
