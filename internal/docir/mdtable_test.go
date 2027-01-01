package docir

import (
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// A merge range that leaves the grid must not stop the conversion.
func TestPAE_WriteTable_MergeOutsideGrid_Spec(t *testing.T) {
	const want = "|a|b|\n|---|---|\n|c|d|\n\n"
	for name, m := range map[string]model.MergeRange{
		"starts below":      {R0: 5, C0: 0, R1: 6, C1: 0},
		"starts right":      {R0: 0, C0: 7, R1: 1, C1: 7},
		"starts before":     {R0: -1, C0: 0, R1: 1, C1: 0},
		"ends below":        {R0: 1, C0: 0, R1: 4, C1: 0},
		"ends before start": {R0: 1, C0: 0, R1: -3, C1: 0},
	} {
		t.Run(name, func(t *testing.T) {
			var b strings.Builder
			WriteTable(&b, [][]string{{"a", "b"}, {"c", "d"}}, []model.MergeRange{m})
			if b.String() != want {
				t.Errorf("got %q, want %q", b.String(), want)
			}
		})
	}
	var b strings.Builder
	WriteTable(&b, [][]string{{"a", "b"}, {"c"}}, []model.MergeRange{{R0: 1, C0: 1, R1: 9, C1: 1}})
	if got := b.String(); got != "|a|b|\n|---|---|\n|c||\n\n" {
		t.Errorf("short row: %q", got)
	}
}
