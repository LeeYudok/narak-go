package hwp3

import "sort"

// HWP 3.0 stores no row/column indices for cells, only their geometry. The
// grid is rebuilt from the distinct cell edges, as rhwp does.

// rawCell is a cell as stored: its rectangle in HWP 3.0 units and its text.
type rawCell struct {
	x0, y0, x1, y1 int
	paras          []Paragraph
}

// edgeSlack tolerates cell edges that stop a little short of the next
// cell's start (10 units = 40 HWPUNIT).
const edgeSlack = 10

// maxGridCells bounds the occupancy grid used to resolve overlapping and
// missing cells. Larger tables keep their cells as computed.
const maxGridCells = 0x4000

// buildTable places cells on the grid formed by the distinct left and top
// edges plus the table's right and bottom edges. A cell spans up to the
// start of its next neighbour in the same row (column) band. Overlapping
// cells are clipped or dropped and grid holes get empty cells, so every grid
// position is covered exactly once.
func buildTable(raw []rawCell) Table {
	xs, ys := edges(raw, true), edges(raw, false)
	t := Table{Rows: max(len(ys)-1, 1), Cols: max(len(xs)-1, 1)}
	for i, c := range raw {
		col := sort.SearchInts(xs, c.x0)
		row := sort.SearchInts(ys, c.y0)
		colEnd, rowEnd := spanEnd(raw, i, xs, true), spanEnd(raw, i, ys, false)
		t.Cells = append(t.Cells, Cell{
			Row: row, Col: col,
			RowSpan: max(rowEnd-row, 1), ColSpan: max(colEnd-col, 1),
			Paragraphs: c.paras,
		})
	}
	sortCells(t.Cells)
	if t.Rows*t.Cols <= maxGridCells {
		t.Cells = resolveGrid(t.Cells, t.Rows, t.Cols)
	}
	return t
}

// edges returns the sorted distinct start coordinates of the cells along
// one axis plus the farthest end coordinate.
func edges(raw []rawCell, horizontal bool) []int {
	far := 0
	out := make([]int, 0, len(raw)+1)
	for _, c := range raw {
		start, end := c.y0, c.y1
		if horizontal {
			start, end = c.x0, c.x1
		}
		out = append(out, start)
		far = max(far, end)
	}
	out = append(out, far)
	sort.Ints(out)
	n := 0
	for i, v := range out {
		if i == 0 || v != out[n-1] {
			out[n] = v
			n++
		}
	}
	return out[:n]
}

// maxNeighbourScan bounds the cell count for the pairwise neighbour search;
// larger tables end a span at the first grid edge past the cell's end.
const maxNeighbourScan = 4096

// spanEnd returns the grid index (in edgeList) where cell i's span ends.
func spanEnd(raw []rawCell, i int, edgeList []int, horizontal bool) int {
	if len(raw) > maxNeighbourScan {
		start, end := raw[i].y0, raw[i].y1
		if horizontal {
			start, end = raw[i].x0, raw[i].x1
		}
		return min(sort.SearchInts(edgeList, max(end-edgeSlack, start+1)), len(edgeList)-1)
	}
	if next, ok := nextStart(raw, i, horizontal); ok {
		return sort.SearchInts(edgeList, next)
	}
	return len(edgeList) - 1
}

// nextStart returns the smallest start coordinate, at or past cell i's end
// (less edgeSlack), of a cell whose band on the other axis overlaps cell
// i's band.
func nextStart(raw []rawCell, i int, horizontal bool) (int, bool) {
	c := raw[i]
	start, end, low, high := c.y0, c.y1, c.x0, c.x1
	if horizontal {
		start, end, low, high = c.x0, c.x1, c.y0, c.y1
	}
	minimum := max(end-edgeSlack, start+1)
	best, found := 0, false
	for j, o := range raw {
		if j == i {
			continue
		}
		oStart, oLow, oHigh := o.y0, o.x0, o.x1
		if horizontal {
			oStart, oLow, oHigh = o.x0, o.y0, o.y1
		}
		if oStart < minimum || oLow >= high || oHigh <= low {
			continue
		}
		if !found || oStart < best {
			best, found = oStart, true
		}
	}
	return best, found
}

// resolveGrid clips spans that run into occupied positions, drops cells
// whose origin is outside the grid or already taken, and fills holes with
// empty cells.
func resolveGrid(cells []Cell, rows, cols int) []Cell {
	occupied := make([]bool, rows*cols)
	out := make([]Cell, 0, len(cells))
	for _, c := range cells {
		if c.Row >= rows || c.Col >= cols || occupied[c.Row*cols+c.Col] {
			continue
		}
		cs := min(c.ColSpan, cols-c.Col)
		for k := 1; k < cs; k++ {
			if occupied[c.Row*cols+c.Col+k] {
				cs = k
				break
			}
		}
		rs := min(c.RowSpan, rows-c.Row)
	rowScan:
		for k := 1; k < rs; k++ {
			for cc := c.Col; cc < c.Col+cs; cc++ {
				if occupied[(c.Row+k)*cols+cc] {
					rs = k
					break rowScan
				}
			}
		}
		for r := c.Row; r < c.Row+rs; r++ {
			for cc := c.Col; cc < c.Col+cs; cc++ {
				occupied[r*cols+cc] = true
			}
		}
		c.RowSpan, c.ColSpan = rs, cs
		out = append(out, c)
	}
	for r := 0; r < rows; r++ {
		for cc := 0; cc < cols; cc++ {
			if !occupied[r*cols+cc] {
				out = append(out, Cell{Row: r, Col: cc, RowSpan: 1, ColSpan: 1})
			}
		}
	}
	sortCells(out)
	return out
}

// sortCells orders cells by row, then column, keeping stored order for ties.
func sortCells(cells []Cell) {
	sort.SliceStable(cells, func(a, b int) bool {
		if cells[a].Row != cells[b].Row {
			return cells[a].Row < cells[b].Row
		}
		return cells[a].Col < cells[b].Col
	})
}
