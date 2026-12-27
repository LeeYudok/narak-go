package hwpml

import (
	"encoding/xml"
	"fmt"
	"strings"

	"narak/internal/xlsx/model"
)

// tableCell is one HWPML <CELL>: its grid address and text.
type tableCell struct {
	row, col, rowSpan, colSpan int
	text                       string
}

// parseTable reads a complete <TABLE> subtree and returns it as a Sheet. The
// decoder is positioned just after the <TABLE> start token; every top-level
// <CELL> is consumed in full by parseCell (which handles nested <TABLE>s
// safely), and we return as soon as the matching closing </TABLE> is seen.
func parseTable(dec *xml.Decoder, sec string, idx int) (model.Sheet, error) {
	name := fmt.Sprintf(`%s#table%d`, sec, idx)
	var cells []tableCell
	tblDepth := 1
	for {
		tok, err := dec.Token()
		if err != nil {
			return model.Sheet{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case `TABLE`:
				tblDepth++
			case `CELL`:
				if tblDepth == 1 {
					c, err := parseCell(dec, t)
					if err != nil {
						return model.Sheet{}, err
					}
					cells = append(cells, c)
				}
			}
		case xml.EndElement:
			if t.Name.Local == `TABLE` {
				tblDepth--
				if tblDepth == 0 {
					return toSheet(name, cells), nil
				}
			}
		}
	}
}

// attrInt reads an integer attribute by its local name, case-insensitively
// (HWPML writes ColAddr/RowAddr, hwpx writes colAddr/rowAddr). ok reports
// whether the attribute was present and parsed.
func attrInt(se xml.StartElement, local string) (int, bool) {
	for _, a := range se.Attr {
		if strings.EqualFold(a.Name.Local, local) {
			n := 0
			if _, err := fmt.Sscanf(a.Value, `%d`, &n); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

// parseCell extracts the address, spans and concatenated text of one <CELL>.
// Nested <CELL> elements (from nested tables) are tracked by cellDepth so the
// outer cell only ends at its matching </CELL>.
func parseCell(dec *xml.Decoder, se xml.StartElement) (tableCell, error) {
	var c tableCell
	c.rowSpan, c.colSpan = 1, 1
	if v, ok := attrInt(se, `ColAddr`); ok {
		c.col = v
	}
	if v, ok := attrInt(se, `RowAddr`); ok {
		c.row = v
	}
	if v, ok := attrInt(se, `ColSpan`); ok {
		c.colSpan = v
	}
	if v, ok := attrInt(se, `RowSpan`); ok {
		c.rowSpan = v
	}
	var paraParts []string
	var pbuf strings.Builder
	inCHAR := false
	cellDepth := 1

	flushPara := func() {
		if s := strings.TrimSpace(pbuf.String()); s != "" {
			paraParts = append(paraParts, s)
		}
		pbuf.Reset()
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			return c, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case `CELL`:
				cellDepth++
			case `CHAR`:
				inCHAR = true
			case `TAB`:
				pbuf.WriteByte(' ')
			case `LINEBREAK`:
				pbuf.WriteByte('\n')
			}
		case xml.CharData:
			if inCHAR {
				pbuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case `CHAR`:
				inCHAR = false
			case `P`:
				flushPara()
			case `CELL`:
				cellDepth--
				if cellDepth == 0 {
					flushPara()
					c.text = strings.Join(paraParts, "\n")
					return c, nil
				}
			}
		}
	}
}

// toSheet places cells into a dense grid and returns a Sheet. Merged cells
// store their text only at the top-left origin; the spanning region stays
// empty so the markdown table still carries the correct column count.
func toSheet(name string, cells []tableCell) model.Sheet {
	var rows, cols int
	for _, c := range cells {
		if c.row+c.rowSpan > rows {
			rows = c.row + c.rowSpan
		}
		if c.col+c.colSpan > cols {
			cols = c.col + c.colSpan
		}
	}
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	grid := make([][]string, rows)
	for r := 0; r < rows; r++ {
		grid[r] = make([]string, cols)
	}
	var merges []model.MergeRange
	for _, c := range cells {
		if c.row < 0 || c.row >= rows || c.col < 0 || c.col >= cols {
			continue
		}
		if grid[c.row][c.col] == `` {
			grid[c.row][c.col] = c.text
		}
		if c.rowSpan > 1 || c.colSpan > 1 {
			r1, c1 := c.row+c.rowSpan-1, c.col+c.colSpan-1
			if r1 >= rows {
				r1 = rows - 1
			}
			if c1 >= cols {
				c1 = cols - 1
			}
			merges = append(merges, model.MergeRange{R0: c.row, C0: c.col, R1: r1, C1: c1})
		}
	}
	return sheetFromGrid(name, grid, merges)
}

func sheetFromGrid(name string, grid [][]string, merges []model.MergeRange) model.Sheet {
	sh := model.Sheet{Name: name, Merges: merges}
	for _, gcol := range grid {
		row := make(model.Row, 0, len(gcol))
		for col, tv := range gcol {
			if tv == `` {
				continue
			}
			row = append(row, model.Cell{Col: col, Text: tv})
		}
		// 병합 범위는 원래 행 번호를 쓴다. 빈 행을 빼면 병합이 다른 행의 글을 덮는다.
		if len(row) > 0 || len(merges) > 0 {
			sh.Rows = append(sh.Rows, row)
		}
	}
	if len(sh.Rows) == 0 {
		sh.Rows = append(sh.Rows, model.Row{})
	}
	return sh
}
