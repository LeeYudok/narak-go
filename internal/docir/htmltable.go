package docir

import (
	"fmt"
	"io"
	"strings"

	"narak/internal/xlsx/model"
)

var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#39;",
)

// HasMergedCells reports whether any merge range spans more than one row or
// column within a grid of the given dimensions.
func HasMergedCells(rows, cols int, merges []model.MergeRange) bool {
	for _, m := range merges {
		if m.R0 < 0 || m.C0 < 0 || m.R0 >= rows || m.C0 >= cols {
			continue
		}
		r1 := min(m.R1, rows-1)
		c1 := min(m.C1, cols-1)
		if r1 > m.R0 || c1 > m.C0 {
			return true
		}
	}
	return false
}

// WriteHTMLTable renders a grid with rowspan/colspan merge ranges as an HTML
// <table> so merged cell structure is preserved in Markdown output.
func WriteHTMLTable(w io.Writer, grid [][]string, merges []model.MergeRange) {
	rows := len(grid)
	cols := 0
	for _, row := range grid {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if rows == 0 || cols == 0 {
		return
	}
	type spanInfo struct {
		rowSpan int
		colSpan int
	}
	spans := make(map[[2]int]spanInfo, len(merges))
	covered := make(map[[2]int]bool)
	for _, m := range merges {
		if m.R0 < 0 || m.C0 < 0 || m.R0 >= rows || m.C0 >= cols {
			continue
		}
		r1 := min(m.R1, rows-1)
		c1 := min(m.C1, cols-1)
		if r1 <= m.R0 && c1 <= m.C0 {
			continue
		}
		spans[[2]int{m.R0, m.C0}] = spanInfo{rowSpan: r1 - m.R0 + 1, colSpan: c1 - m.C0 + 1}
		for r := m.R0; r <= r1; r++ {
			for c := m.C0; c <= c1; c++ {
				if r != m.R0 || c != m.C0 {
					covered[[2]int{r, c}] = true
				}
			}
		}
	}

	fmt.Fprintln(w, "<table>")
	for r := range rows {
		tag := "td"
		if r == 0 {
			tag = "th"
		}
		fmt.Fprintln(w, "  <tr>")
		for c := range cols {
			pos := [2]int{r, c}
			if covered[pos] {
				continue
			}
			var attrs strings.Builder
			if sp, ok := spans[pos]; ok {
				if sp.rowSpan > 1 {
					fmt.Fprintf(&attrs, ` rowspan="%d"`, sp.rowSpan)
				}
				if sp.colSpan > 1 {
					fmt.Fprintf(&attrs, ` colspan="%d"`, sp.colSpan)
				}
			}
			val := ""
			if c < len(grid[r]) {
				val = strings.TrimSpace(grid[r][c])
			}
			escaped := htmlEscaper.Replace(val)
			escaped = strings.ReplaceAll(escaped, "\r\n", "<br>")
			escaped = strings.ReplaceAll(escaped, "\n", "<br>")
			escaped = strings.ReplaceAll(escaped, "\r", "<br>")
			fmt.Fprintf(w, "    <%s%s>%s</%s>\n", tag, attrs.String(), escaped, tag)
		}
		fmt.Fprintln(w, "  </tr>")
	}
	fmt.Fprint(w, "</table>")
}
