package markdown

import (
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// A pipe in a worksheet cell is escaped once in a Markdown table and not at all
// in the HTML table a merged range turns into.
func TestWriteSheetPipes(t *testing.T) {
	row := func(a, b string) model.Row {
		return model.Row{{Col: 0, Text: a}, {Col: 1, Text: b}}
	}
	sheet := model.Sheet{Rows: []model.Row{row("a|b", "c"), row("x", "y")}}
	var md strings.Builder
	if err := writeSheet(&md, sheet, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), `|a\|b|c|`) {
		t.Errorf("Markdown table = %s", md.String())
	}
	sheet.Rows = append(sheet.Rows, model.Row{{Col: 0, Text: "m"}})
	sheet.Merges = []model.MergeRange{{R0: 2, C0: 0, R1: 2, C1: 1}}
	var merged strings.Builder
	if err := writeSheet(&merged, sheet, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged.String(), "<th>a|b</th>") {
		t.Errorf("HTML table = %s", merged.String())
	}
}
