package docir

import (
	"fmt"
	"io"
	"strings"

	"narak/internal/xlsx/model"
)

// WriteTable renders one table of a document: a Markdown table, or an HTML table
// when cells are merged. The first grid row is the header.
func WriteTable(w io.Writer, grid [][]string, merges []model.MergeRange) {
	cols := 0
	for _, row := range grid {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		cols = 1
	}
	if len(grid) == 0 {
		fmt.Fprintf(w, "|%s|\n", mdCells(make([]string, cols)))
		fmt.Fprintf(w, "|%s\n", separator(cols))
		fmt.Fprintln(w)
		return
	}
	if HasMergedCells(len(grid), cols, merges) {
		WriteHTMLTable(w, grid, merges)
		fmt.Fprint(w, "\n\n")
		return
	}
	// The first grid row is the table header.
	fmt.Fprintf(w, "|%s|\n", mdCells(rowCells(grid[0], cols)))
	fmt.Fprintf(w, "|%s\n", separator(cols))
	// Track continuation rows of populated cells that span multiple rows.
	spanChanges := make([]int, len(grid)+1)
	for _, merge := range merges {
		if merge.R0 < 0 || merge.C0 < 0 || merge.R0 >= len(grid) || merge.C0 >= len(grid[merge.R0]) {
			continue
		}
		last := min(merge.R1, len(grid)-1)
		if last > merge.R0 && strings.TrimSpace(grid[merge.R0][merge.C0]) != "" {
			spanChanges[merge.R0+1]++
			spanChanges[last+1]--
		}
	}
	activeSpans := 0
	for row := 1; row < len(grid); row++ {
		activeSpans += spanChanges[row]
		if activeSpans > 0 && emptyRow(grid[row]) {
			continue
		}
		fmt.Fprintf(w, "|%s|\n", mdCells(rowCells(grid[row], cols)))
	}
	fmt.Fprintln(w)
}

func rowCells(row []string, cols int) []string {
	out := make([]string, cols)
	for i := 0; i < cols && i < len(row); i++ {
		out[i] = row[i]
	}
	return out
}

func separator(cols int) string { return strings.Repeat("---|", cols) }

func emptyRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func mdCells(cells []string) string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = mdCell(c)
	}
	return strings.Join(out, "|")
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}
