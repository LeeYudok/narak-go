package docir

import (
	"bytes"
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

func TestHasMergedCellsAndWriteHTMLTable(t *testing.T) {
	if HasMergedCells(2, 2, nil) {
		t.Fatal("nil merges must return false")
	}
	if HasMergedCells(2, 2, []model.MergeRange{{R0: 0, C0: 0, R1: 0, C1: 0}}) {
		t.Fatal("1x1 merge must return false")
	}
	if HasMergedCells(2, 2, []model.MergeRange{{R0: 5, C0: 0, R1: 6, C1: 1}}) {
		t.Fatal("out-of-bounds merge must return false")
	}

	grid := [][]string{
		{"헤더", "", "단위"},
		{"A", "1<2", "kg"},
		{"", "3\n4", "g"},
	}
	merges := []model.MergeRange{
		{R0: 0, C0: 0, R1: 0, C1: 1}, // colspan 2
		{R0: 1, C0: 0, R1: 2, C1: 0}, // rowspan 2
	}
	if !HasMergedCells(len(grid), 3, merges) {
		t.Fatal("expected merged cells to be detected")
	}

	var buf bytes.Buffer
	WriteHTMLTable(&buf, grid, merges)
	out := buf.String()
	for _, want := range []string{
		"<table>",
		`<th colspan="2">헤더</th>`,
		`<th>단위</th>`,
		`<td rowspan="2">A</td>`,
		`<td>1&lt;2</td>`,
		`<td>3<br>4</td>`,
		"</table>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in HTML table:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<td></td>") {
		t.Errorf("covered cell should not be emitted:\n%s", out)
	}
}
