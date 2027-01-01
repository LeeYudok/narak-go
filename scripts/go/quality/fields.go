package main

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode"
)

// fieldsSuffix names the file that lists where the values of a form belong.
const fieldsSuffix = ".fields.tsv"

// field is one value of a form and the headings of its cell.
type field struct {
	value string
	row   string // heading to the left, or above in a form without columns
	col   string // heading above
}

// placement tells where a value turned up.
type placement int

const (
	placeMissing placement = iota // nowhere
	placeWrong                    // only under other headings
	placeRight                    // under its headings
	placeCount
)

// fieldCounts counts the fields of a document by placement. Fields without a
// heading only show that the value is there, so they are counted apart.
type fieldCounts struct {
	headed [placeCount]int
	bare   [placeCount]int
}

func (c *fieldCounts) add(o fieldCounts) {
	for p := range c.headed {
		c.headed[p] += o.headed[p]
		c.bare[p] += o.bare[p]
	}
}

func sum(n [placeCount]int) int {
	return n[placeMissing] + n[placeWrong] + n[placeRight]
}

// parseFields reads lines of value, row heading and column heading separated
// by tabs. Empty lines and lines starting with # are skipped.
func parseFields(s string) ([]field, error) {
	var out []field
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) > 3 {
			return nil, fmt.Errorf("line %d: %d columns, want at most 3", i+1, len(parts))
		}
		parts = append(parts, "", "")
		f := field{parts[0], parts[1], parts[2]}
		if squash(f.value) == "" {
			return nil, fmt.Errorf("line %d: no value", i+1)
		}
		out = append(out, f)
	}
	return out, nil
}

// placeFields looks every field up in the Markdown.
func placeFields(md string, fields []field) (fieldCounts, []string) {
	var n fieldCounts
	var notes []string
	gs := grids(md)
	rows, cols := headings(fields)
	for _, f := range fields {
		p := place(gs, f, rows, cols)
		if f.row == "" && f.col == "" {
			n.bare[p]++
		} else {
			n.headed[p]++
		}
		if p != placeRight {
			what := "없음"
			if p == placeWrong {
				what = "다른 칸"
			}
			notes = append(notes, fmt.Sprintf("%s: %s (%s / %s)", what, f.value, f.row, f.col))
		}
	}
	return n, notes
}

// headings lists the row and column headings of a document. They show when a
// value is closer to another heading than to its own.
func headings(fields []field) (rows, cols []string) {
	for _, f := range fields {
		if f.row != "" {
			rows = append(rows, f.row)
		}
		if f.col != "" {
			cols = append(cols, f.col)
		}
	}
	return rows, cols
}

func place(gs []grid, f field, rows, cols []string) placement {
	best := placeMissing
	for _, g := range gs {
		for y, row := range g {
			for x, text := range row {
				if !holds(text, f.value) {
					continue
				}
				if headed(g, y, x, f, rows, cols) {
					return placeRight
				}
				best = placeWrong
			}
		}
	}
	return best
}

func headed(g grid, y, x int, f field, rows, cols []string) bool {
	if f.col != "" && above(g, y, x, f.col, cols, true) != headingOwn {
		return false
	}
	if f.row == "" {
		return true
	}
	h := inCell(g.at(y, x), f.value, f.row, rows)
	if h == headingNone {
		h = leftOf(g, y, x, f.row, rows)
	}
	if h == headingNone && f.col == "" {
		h = above(g, y, x, f.row, rows, false)
	}
	return h == headingOwn
}

// heading is what a search for the nearest heading finds.
type heading int

const (
	headingNone heading = iota
	headingOwn
	headingOther
)

// nearest looks in text for the last of the known headings. A heading that is
// part of a longer one at the same place gives way to it.
func nearest(text []rune, own string, known []string) heading {
	end, size, found := -1, 0, headingNone
	try := func(h string, kind heading) {
		for _, m := range matches(text, h) {
			if m[1] > end || (m[1] == end && m[1]-m[0] > size) {
				end, size, found = m[1], m[1]-m[0], kind
			}
		}
	}
	try(own, headingOwn)
	for _, h := range known {
		if squash(h) != squash(own) {
			try(h, headingOther)
		}
	}
	return found
}

// inCell looks for the heading before the value in the value's own cell.
func inCell(text, value, own string, known []string) heading {
	rs, best := []rune(text), headingNone
	for _, m := range matches(rs, value) {
		switch nearest(rs[:m[0]], own, known) {
		case headingOwn:
			return headingOwn
		case headingOther:
			best = headingOther
		}
	}
	return best
}

// leftOf finds the nearest heading to the left. A merged heading leaves the
// cells below it empty, so if the row itself has none, an empty cell takes the
// one above.
func leftOf(g grid, y, x int, own string, known []string) heading {
	for _, climb := range []bool{false, true} {
		for k := x - 1; k >= 0; k-- {
			q := y
			for climb && q > 0 && squash(g.at(q, k)) == "" {
				q--
			}
			if h := nearest([]rune(g.at(q, k)), own, known); h != headingNone {
				return h
			}
		}
	}
	return headingNone
}

// above finds the nearest heading higher up in the column. A merged heading
// leaves the cells to its right empty, so if the column itself does not have
// it, an empty cell takes the one to the left.
func above(g grid, y, x int, own string, known []string, levels bool) heading {
	h := headingNone
	for _, slide := range []bool{false, true} {
		h = scanUp(g, y, x, own, known, levels, slide)
		if h == headingOwn || (h == headingOther && !levels) {
			return h
		}
	}
	return h
}

// scanUp is one pass of above. With levels, headings stacked without a value
// between them all count.
func scanUp(g grid, y, x int, own string, known []string, levels, slide bool) heading {
	best := headingNone
	for q := y - 1; q >= 0; q-- {
		k := x
		for slide && k > 0 && squash(g.at(q, k)) == "" {
			k--
		}
		h := nearest([]rune(g.at(q, k)), own, known)
		if h == headingOwn || (h == headingOther && !levels) {
			return h
		}
		if h == headingOther {
			best = h
		} else if best == headingOther && squash(g.at(q, k)) != "" {
			return best
		}
	}
	return best
}

// skipped tells the characters converters are free to change inside a value.
func skipped(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",:|\\·・ㆍ", r)
}

func fold(r rune) rune {
	if r >= 0xFF01 && r <= 0xFF5E { // full-width ASCII
		r -= 0xFEE0
	}
	return unicode.ToLower(r)
}

func squash(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r = fold(r); !skipped(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func holds(text, value string) bool {
	return len(matches([]rune(text), value)) > 0
}

// matches finds value in text as start and end offsets. A value that starts or
// ends with a digit does not match inside a longer number: 234 is not in 1,234.
func matches(rs []rune, value string) [][2]int {
	want := []rune(squash(value))
	if len(want) == 0 {
		return nil
	}
	var out [][2]int
	for i := range rs {
		if skipped(fold(rs[i])) {
			continue
		}
		j, n := i, 0
		for j < len(rs) && n < len(want) {
			if r := fold(rs[j]); !skipped(r) {
				if r != want[n] {
					break
				}
				n++
			}
			j++
		}
		if n == len(want) && !(unicode.IsDigit(want[0]) && digitBefore(rs[:i])) &&
			!(unicode.IsDigit(want[n-1]) && digitAfter(rs[j:])) {
			out = append(out, [2]int{i, j})
		}
	}
	return out
}

func digitBefore(rs []rune) bool {
	n := len(rs)
	if n > 1 && rs[n-1] == ',' {
		n--
	}
	return n > 0 && unicode.IsDigit(rs[n-1])
}

func digitAfter(rs []rune) bool {
	if len(rs) > 1 && rs[0] == ',' {
		rs = rs[1:]
	}
	return len(rs) > 0 && unicode.IsDigit(rs[0])
}

// grid is a table as rows of cell text. Text outside tables is a grid of one
// cell per line.
type grid [][]string

func (g grid) at(y, x int) string {
	if y < 0 || y >= len(g) || x < 0 || x >= len(g[y]) {
		return ""
	}
	return g[y][x]
}

func grids(md string) []grid {
	out, rest := htmlGrids(cutBetween(md, "<!--", "-->"))
	var table grid
	for _, line := range append(strings.Split(rest, "\n"), "") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "|") {
			if !isDelimiter(line) {
				table = append(table, splitRow(line))
			}
			continue
		}
		if table != nil {
			out, table = append(out, table), nil
		}
		if line != "" {
			out = append(out, grid{{plain(line)}})
		}
	}
	return out
}

func splitRow(line string) []string {
	line = strings.TrimPrefix(line, "|")
	var row []string
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' {
			i++
		} else if line[i] == '|' {
			row = append(row, plain(line[start:i]))
			start = i + 1
		}
	}
	if strings.TrimSpace(line[start:]) != "" {
		row = append(row, plain(line[start:]))
	}
	return row
}

// plain is the text of a cell without tags.
func plain(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			break
		}
		b.WriteString(s[:i])
		_, size := readTag(s[i:])
		if size == 0 {
			b.WriteByte('<')
			size = 1
		} else {
			b.WriteByte(' ')
		}
		s = s[i+size:]
	}
	b.WriteString(s)
	return html.UnescapeString(b.String())
}

// readTag returns the lower-case name of the tag at the start of s, with its
// slash if it closes, and its length. The length is 0 if s has no tag there.
func readTag(s string) (string, int) {
	end := strings.IndexByte(s, '>')
	if end < 2 {
		return "", 0
	}
	name := strings.ToLower(s[1:end])
	if i := strings.IndexAny(name, " \t\r\n"); i >= 0 {
		name = name[:i]
	}
	if letter := strings.TrimPrefix(name, "/"); letter == "" || letter[0] < 'a' || letter[0] > 'z' {
		return "", 0
	}
	return name, end + 1
}

// maxSpan bounds a colspan or rowspan of a damaged document.
const maxSpan = 1000

func span(tag, name string) int {
	tag = strings.ToLower(tag)
	v, ok := "", false
	for _, space := range []string{" ", "\t", "\r", "\n"} { // not data-rowspan
		if _, v, ok = strings.Cut(tag, space+name+"="); ok {
			break
		}
	}
	if !ok {
		return 1
	}
	v = strings.TrimLeft(v, `"'`)
	end := 0
	for end < len(v) && v[end] >= '0' && v[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(v[:end])
	if err != nil {
		return 1
	}
	return min(max(n, 1), maxSpan)
}

// openTable is an HTML table being read.
type openTable struct {
	g          grid
	taken      map[[2]int]bool
	y, x       int
	rows, cols int // spans of the open cell
	start      int // where the text of the open cell begins, or -1
}

// endCell stores the open cell. Every place a merged cell covers gets its text.
func (t *openTable) endCell(text string) {
	if t.start < 0 {
		return
	}
	t.start = -1
	y := max(t.y, 0)
	for t.taken[[2]int{y, t.x}] {
		t.x++
	}
	for dy := range t.rows {
		for dx := range t.cols {
			t.taken[[2]int{y + dy, t.x + dx}] = true
			t.set(y+dy, t.x+dx, text)
		}
	}
	t.x += t.cols
}

func (t *openTable) set(y, x int, text string) {
	for len(t.g) <= y {
		t.g = append(t.g, nil)
	}
	for len(t.g[y]) <= x {
		t.g[y] = append(t.g[y], "")
	}
	t.g[y][x] = text
}

// htmlGrids reads the HTML tables of md and returns the text outside them. A
// table inside a cell is a grid of its own and also text of that cell.
func htmlGrids(md string) ([]grid, string) {
	var out []grid
	var rest strings.Builder
	var open []*openTable
	for i := 0; i < len(md); {
		name, size := "", 0
		if md[i] == '<' {
			name, size = readTag(md[i:])
		}
		if size == 0 {
			if len(open) == 0 {
				rest.WriteByte(md[i])
			}
			i++
			continue
		}
		if name == "table" {
			open = append(open, &openTable{taken: map[[2]int]bool{}, y: -1, start: -1})
			i += size
			continue
		}
		if len(open) == 0 {
			rest.WriteString(md[i : i+size])
			i += size
			continue
		}
		t := open[len(open)-1]
		switch name {
		case "tr", "/tr", "td", "th", "/td", "/th", "/table":
			if t.start >= 0 {
				t.endCell(plain(md[t.start:i]))
			}
		}
		switch name {
		case "tr":
			t.y, t.x = t.y+1, 0
		case "td", "th":
			tag := md[i : i+size]
			t.rows, t.cols, t.start = span(tag, "rowspan"), span(tag, "colspan"), i+size
		case "/table":
			out = append(out, t.g)
			open = open[:len(open)-1]
			if len(open) == 0 {
				rest.WriteByte('\n')
			}
		}
		i += size
	}
	// A cut-off document may leave tables open. Their text still counts.
	for len(open) > 0 {
		t := open[len(open)-1]
		if t.start >= 0 {
			t.endCell(plain(md[t.start:]))
		}
		out = append(out, t.g)
		open = open[:len(open)-1]
	}
	return out, rest.String()
}
