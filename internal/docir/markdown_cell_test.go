package docir

import (
	"strings"
	"testing"
)

// TestPAE_Markdown_TableCellNewline_Spec pins GFM table output for cells
// holding line breaks or pipes. ToMarkdown wrote them raw, so a multi-line
// cell (common in HWP/HWPX tables) split the row and broke the table, and
// FromMarkdown split cells on escaped pipes. A cell must stay one row and
// come back unchanged.
func TestPAE_Markdown_TableCellNewline_Spec(t *testing.T) {
	texts := []string{"첫 줄\n둘째 줄", "a | b", `back\slash`, "끝\\", "x\r\ny", ""}
	tbl := &Table{Rows: 2, Cols: 3}
	for i, txt := range texts {
		tbl.Cells = append(tbl.Cells, Cell{Row: i / 3, Col: i % 3, RowSpan: 1, ColSpan: 1, Text: txt})
	}
	doc := (&Document{Sections: []Section{{Blocks: []Block{{Table: tbl}}}}}).Normalize()

	md := ToMarkdown(doc)
	if n := strings.Count(strings.TrimRight(md, "\n"), "\n") + 1; n != 3 {
		t.Fatalf("table rendered as %d lines, want 3 (header, separator, row):\n%s", n, md)
	}
	if !strings.Contains(md, "첫 줄<br>둘째 줄") || !strings.Contains(md, `a \| b`) {
		t.Fatalf("cells not escaped:\n%s", md)
	}

	back := FromMarkdown(md)
	got := back.Sections[0].Blocks[0].Table
	if got == nil || got.Rows != 2 || got.Cols != 3 {
		t.Fatalf("FromMarkdown table = %+v", got)
	}
	want := []string{"첫 줄\n둘째 줄", "a | b", `back\slash`, "끝\\", "x\ny", ""}
	for i, c := range got.Cells {
		if c.Text != want[i] {
			t.Errorf("cell %d = %q, want %q", i, c.Text, want[i])
		}
	}
	if again := ToMarkdown(back); again != md {
		t.Fatalf("not a fixed point:\n%s\nvs\n%s", md, again)
	}
}
