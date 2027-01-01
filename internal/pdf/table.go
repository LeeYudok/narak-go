package pdf

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// textLine 은 같은 기준선 위에 있는 텍스트 런 묶음이다.
type textLine struct {
	y      float64
	size   float64
	chunks []TextRun
}

// cell 은 한 줄 안에서 공백/열 경계로 분리된 한 조각이다.
type cell struct {
	x, end float64
	text   string
}

// colGap 은 열 경계로 볼 수 있는 낱말 사이 최소 여백이다.
const colGap = 12.0
const colTolerance = 5.0

// lineCells 는 한 줄을 큰 여백에서 나눈 칸들이다.
type lineCells []tableCell

type tableCell struct {
	x0, x1, y, size float64
	words           []cell
}

func (c tableCell) text() string { return joinCells(c.words) }

func (row lineCells) text() string {
	parts := make([]string, 0, len(row))
	for _, c := range row {
		parts = append(parts, c.text())
	}
	return strings.Join(parts, " ")
}

// splitCells 는 줄을 칸으로 나눈다. 괘선 표를 뜻하는 런이 있는 줄은 나누지 않는다.
func splitCells(ln textLine) lineCells {
	return splitCellsAt(ln, func(size float64) float64 { return math.Max(colGap, size*1.2) })
}

// splitCellsAt 은 여백이 gap(글자 크기)보다 넓은 곳에서 줄을 나눈다.
func splitCellsAt(ln textLine, gap func(size float64) float64) lineCells {
	var out lineCells
	for _, r := range ln.chunks {
		if r.table != "" {
			return lineCells{}
		}
	}
	for _, c := range splitLine(ln) {
		if len(out) == 0 || c.x-out[len(out)-1].x1 > gap(ln.size) {
			out = append(out, tableCell{x0: c.x, y: ln.y, size: ln.size})
		}
		last := &out[len(out)-1]
		last.words = append(last.words, c)
		last.x1 = c.end
	}
	return out
}

// writeAlignedTable 은 rows 첫머리에서 열이 맞는 줄 묶음을 찾아 표로 쓰고 쓴 줄 수를
// 돌려준다. 열은 맞지만 표가 아닌 묶음이면 쓰지 않고 줄 수와 false 를 돌려준다.
func writeAlignedTable(sb *strings.Builder, rows []lineCells) (int, bool) {
	n, header := alignedRows(rows), 0
	if n < 2 {
		if header, n = headerAbove(rows); n == 0 {
			return 0, false
		}
	}
	rows = rows[:n]
	fit := fitTable(rows[header:])
	fit.header += header
	if len(fit.cols) < 2 || isProseTable(rows, fit.cols) || isContents(rows) || isShortProse(rows) {
		return n, false
	}
	writeTable(sb, alignCells(rows, fit))
	return n, true
}

// isShortProse 는 줄이 셋 이하이고 칸의 글이 긴지 본다. 나란히 놓인 짧은 글 상자다.
func isShortProse(rows []lineCells) bool {
	long, cells := 0, 0
	for _, row := range rows {
		for _, c := range row {
			if textUnits(c.text()) > 16 {
				long++
			}
			cells++
		}
	}
	return len(rows) <= 3 && long*2 > cells
}

// isContents 는 줄마다 끝에 쪽 번호가 있는 차례인지 본다.
func isContents(rows []lineCells) bool {
	prev, entries := 0, 0
	for _, row := range rows {
		if len(row) == 1 {
			continue // 두 줄에 걸친 제목
		}
		if len(row) != 2 || !hasWord(row[0].text()) {
			return false
		}
		entries++
		text := row[1].text()
		if strings.Trim(text, "ivxlc") == "" {
			continue
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < prev {
			return false
		}
		prev = n
	}
	return entries >= 3
}

// alignCells 는 줄의 칸을 열마다 모아 표의 행으로 만든다.
func alignCells(rows []lineCells, fit tableFit) [][]string {
	var out [][]string
	for i, row := range rows {
		var values []string
		if i < fit.header {
			values = fit.headerValues(row)
		} else {
			values = fit.rowValues(row)
		}
		if i > 0 && continuesRow(rows[i-1], row, values) {
			prev := out[len(out)-1]
			for k, v := range values {
				prev[k] = strings.TrimSpace(prev[k] + " " + v)
			}
			continue
		}
		out = append(out, values)
	}
	return mergeSplitColumns(out)
}

// mergeSplitColumns 는 어느 행에서도 함께 차지 않는 이웃한 두 열을 하나로 합친다.
// 머리글과 값의 자리가 달라 한 열이 둘로 갈라진 것이다. 다른 열도 거의 빈 기록 양식에서는
// 값이 없어 함께 차지 않은 것이라 합치지 않는다.
func mergeSplitColumns(rows [][]string) [][]string {
	for k := 0; len(rows) >= 3 && k+1 < len(rows[0]) && len(rows[0]) > 2; {
		split := true
		pair, others := 0, 0
		for r, row := range rows {
			split = split && (row[k] == "" || row[k+1] == "")
			for i, text := range row {
				switch {
				case text == "":
				case i == k || i == k+1:
					pair++
				case r > 0:
					others++
				}
			}
		}
		if !split || pair < len(rows)-1 || others*2 < (len(rows)-1)*(len(rows[0])-2) {
			k++
			continue
		}
		for r, row := range rows {
			merged := append(append([]string(nil), row[:k]...), row[k]+row[k+1])
			rows[r] = append(merged, row[k+2:]...)
		}
	}
	return rows
}

// continuesRow 는 줄이 바로 위 행의 칸에서 이어진 둘째 줄인지 본다. 첫 열이 비어 있고
// 줄 간격이 글줄처럼 좁다.
func continuesRow(prev, row lineCells, values []string) bool {
	return values[0] == "" && prev[0].y-row[0].y <= 1.35*row[0].size
}

// alignedRows 는 첫 줄부터 열이 이어지는 줄 수다.
func alignedRows(rows []lineCells) int {
	if !isTableRow(rows[0]) {
		return 0
	}
	last, n := 0, 1 // last 는 칸이 둘 이상인 마지막 줄, n 은 표에 넣을 줄 수다.
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if len(row) == 0 || rows[i-1][0].y-row[0].y > 4*math.Max(row[0].size, rows[i-1][0].size) {
			break
		}
		if isTableRow(row) && sharesGap(rows[last], row) {
			last, n = i, i+1
			continue
		}
		if isTableRow(row) || !fitsColumns(rows[last], row) {
			break
		}
		if rows[i-1][0].y-row[0].y <= 1.35*row[0].size {
			n = i + 1
		}
	}
	if last == 0 {
		return 0
	}
	return max(n, last+1)
}

// isTableRow 는 칸이 둘 이상인 줄인지 본다. 번호나 글머리표로 시작하는 두 칸은 목록이다.
func isTableRow(row lineCells) bool {
	return len(row) >= 2 && (len(row) > 2 || !isListMarker(row[0].text()))
}

// isListMarker 는 칸의 글이 목록 번호나 글머리표뿐인지 본다.
func isListMarker(text string) bool {
	return isHeading(text) && !strings.Contains(text, " ")
}

// sharesGap 은 두 줄에 함께 비어 있는 세로 띠가 있고 그 양쪽에 글이 있는지 본다.
func sharesGap(a, b lineCells) bool {
	for i := 1; i < len(a); i++ {
		for j := 1; j < len(b); j++ {
			if math.Min(a[i].x0, b[j].x0)-math.Max(a[i-1].x1, b[j-1].x1) >= colTolerance {
				return true
			}
		}
	}
	// 첫 칸이 빈 줄은 위 줄의 둘째 칸부터 맞는지 본다.
	return fitsColumns(a, b) || fitsColumns(b, a)
}

// fitsColumns 는 첫 칸이 빈 줄 row 의 칸이 above 의 안쪽 칸과 맞는지 본다.
func fitsColumns(above, row lineCells) bool {
	if row[0].x0 < above[0].x1 {
		return false
	}
	for _, c := range row {
		// 좁은 여백으로 붙은 칸은 낱말마다 맞춰 본다.
		for _, w := range c.words {
			hits := 0
			for _, a := range above[1:] {
				if w.x < a.x1+colTolerance && w.end > a.x0-colTolerance {
					hits++
				}
			}
			if hits != 1 {
				return false
			}
		}
	}
	return true
}

// tableColumns 는 거의 모든 줄이 비워 둔 세로 띠를 경계로 열의 시작 자리를 정한다.
func tableColumns(rows []lineCells) []float64 {
	type edge struct {
		x     float64
		delta int
	}
	var edges []edge
	n := 0
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		n++
		for _, c := range row {
			edges = append(edges, edge{c.x0, 1}, edge{c.x1, -1})
		}
	}
	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].x != edges[j].x {
			return edges[i].x < edges[j].x
		}
		return edges[i].delta < edges[j].delta
	})
	allowed := n / 7 // 여러 열에 걸친 제목 줄은 일곱에 하나까지 넘어간다.
	var cols []float64
	depth, blankFrom := 0, math.Inf(-1)
	for _, e := range edges {
		before := depth
		depth += e.delta
		if before > allowed && depth <= allowed {
			blankFrom = e.x
		}
		if before <= allowed && depth > allowed && e.x-blankFrom >= colTolerance {
			cols = append(cols, e.x)
		}
	}
	return cols
}

// columnOf 는 낱말의 가운데가 속한 열이다.
func columnOf(cols []float64, w cell) int {
	k := 0
	for k+1 < len(cols) && cols[k+1]-colTolerance <= math.Max(w.x, math.Min((w.x+w.end)/2, w.x+colTolerance)) {
		k++
	}
	return k
}

// isProseTable 은 열마다 긴 글이 줄지어 있어 표가 아니라 나란한 산문인지 본다.
func isProseTable(rows []lineCells, cols []float64) bool {
	if len(cols) != 2 {
		return false
	}
	long, notes, side := 0, 0, 0
	for _, row := range rows {
		first, second := row[0].text(), row[len(row)-1].text()
		switch {
		case len(row) == 1 && columnOf(cols, row[0].words[0]) == 1:
			side++ // 왼쪽이 빈 줄. 여백에 제목을 둔 본문이거나 각주의 이어지는 줄이다.
		case len(row) == 2 && textUnits(second) >= 30 && strings.Trim(first, "0123456789*†‡") == "":
			notes++
		}
		if len(row) == 2 && textUnits(row[0].text()) >= 30 && textUnits(row[1].text()) >= 30 {
			long++
		}
	}
	return long*2 > len(rows) || notes > 0 && notes+side == len(rows) || len(rows) >= 4 && side*2 > len(rows)
}

func isHeading(text string) bool {
	if isHeadingPrefix(text) {
		return true
	}
	marker, _, _ := strings.Cut(text, " ")
	if len(marker) < 2 {
		return false
	}
	last := marker[len(marker)-1]
	if last == ')' && strings.Trim(marker[:len(marker)-1], "0123456789") == "" {
		return true
	}
	// 한 글자 번호(a., b), ...)가 있는 목록도 표 경계로 사용하지 않는다.
	letter := marker[0]
	return len(marker) == 2 && (last == '.' || last == ')') &&
		((letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z'))
}

func joinCells(cs []cell) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, c.text)
	}
	return strings.Join(parts, " ")
}

// buildLines 는 런들을 기준선(y)별로 묶어 읽기 순서(위->아래, 좌->우)로 정렬한다.
func buildLines(runs []TextRun) []textLine {
	sorted := append([]TextRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].Y-sorted[j].Y) > 0.01 {
			return sorted[i].Y > sorted[j].Y
		}
		return sorted[i].X < sorted[j].X
	})
	lines := make([]textLine, 0, len(sorted))
	// 같은 줄의 글자가 연속하면 정렬한 배열을 공유한다.
	// 첨자를 덧붙일 때 다음 줄을 덮지 않도록 용량도 줄 끝에 맞춘다.
	start := -1
	for j, r := range sorted {
		// 위에서 아래로 정렬했으므로 가까운 줄은 뒤쪽에 있다.
		placed := false
		for i := len(lines) - 1; i >= 0 && lines[i].y-r.Y <= 6; i-- {
			if math.Abs(lines[i].y-r.Y) <= lineTol(lines[i].size) {
				if start >= 0 && i == len(lines)-1 && start+len(lines[i].chunks) == j {
					lines[i].chunks = sorted[start : j+1 : j+1]
				} else {
					lines[i].chunks = append(lines[i].chunks, r)
					start = -1
				}
				lines[i].size = math.Max(lines[i].size, r.Size)
				placed = true
				break
			}
		}
		if !placed {
			lines = append(lines, textLine{y: r.Y, size: r.Size, chunks: sorted[j : j+1 : j+1]})
			start = j
		}
	}
	lines = attachScripts(lines)
	for i := range lines {
		chunks := lines[i].chunks
		sort.SliceStable(chunks, func(a, b int) bool { return chunks[a].X < chunks[b].X })
	}
	return lines
}

// attachScripts 는 작은 글자로만 된 줄(위 첨자, 아래 첨자)을 바로 옆 글자가 있는 줄에 붙인다.
func attachScripts(lines []textLine) []textLine {
	out := lines[:0:0]
	for i, ln := range lines {
		var rest []TextRun
		// 첨자를 옮기는 줄만 남은 구간을 복사한다.
		keepFrom := 0
		for j, r := range ln.chunks {
			host := -1
			for _, k := range []int{i - 1, i + 1} {
				if k >= 0 && k < len(lines) && isScriptOf(r, lines[k]) {
					host = k
				}
			}
			switch {
			case host == i-1 && host >= 0 && len(out) > 0 && out[len(out)-1].y == lines[host].y:
				out[len(out)-1].chunks = append(out[len(out)-1].chunks, r)
			case host == i+1:
				lines[host].chunks = append(lines[host].chunks, r)
			default:
				continue
			}
			rest = append(rest, ln.chunks[keepFrom:j]...)
			keepFrom = j + 1
		}
		if keepFrom > 0 {
			ln.chunks = append(rest, ln.chunks[keepFrom:]...)
		}
		if len(ln.chunks) > 0 {
			out = append(out, ln)
		}
	}
	return out
}

func isScriptOf(r TextRun, ln textLine) bool {
	if r.Size > 0.8*ln.size || math.Abs(r.Y-ln.y) > 0.6*ln.size {
		return false
	}
	for _, c := range ln.chunks {
		near := 0.3 * c.Size
		if c.Size > r.Size && (math.Abs(r.X-textRunEnd(c)) <= near || math.Abs(c.X-textRunEnd(r)) <= near) {
			return true
		}
	}
	return false
}

// wordGap 은 두 런 사이를 띄어쓰기로 볼 최소 여백이다. 폭을 추정한 런은 더 넓게 잡는다.
func wordGap(prev TextRun, size float64) float64 {
	if prev.End > prev.X {
		return size * 0.13
	}
	return math.Max(2, size*0.25)
}

// spacedGap 은 공백 글자가 있는 자리를 띄어쓰기로 볼 최소 여백(글자 크기 기준)이다.
// 자간을 좁힌 글은 띄어 쓴 자리도 wordGap 보다 좁다.
const spacedGap = 0.05

// startsWord 는 같은 줄에서 prev 다음에 오는 런이 새 낱말인지 본다.
func (r TextRun) startsWord(prev TextRun) bool {
	gap, size := r.X-textRunEnd(prev), math.Max(prev.Size, r.Size)
	return gap > wordGap(prev, size) || r.spaced && prev.End > prev.X && gap > spacedGap*size
}

// splitLine 은 글자 폭을 뺀 여백으로 단어와 열 시작 후보를 구분한다.
func splitLine(ln textLine) []cell {
	cells := make([]cell, 0, len(ln.chunks))
	for _, w := range lineWords(ln) {
		cells = append(cells, cell{x: w.X, end: textRunEnd(w), text: strings.TrimSpace(w.Text)})
	}
	if isSpreadTitle(cells, ln.size) {
		cells = []cell{{x: cells[0].x, end: cells[len(cells)-1].end, text: joinCells(cells)}}
	}
	return cells
}

const (
	minTitleSize     = 14.0 // 이보다 작으면 칸의 제목과 구분할 수 없다.
	minSpreadLetters = 4
	maxSpreadGap     = 0.8 // 글자 크기 기준. 이보다 넓으면 한 글자짜리 열이다.
)

// isSpreadTitle 은 줄 전체가 큰 글자를 한 글자씩 같은 간격으로 벌려 쓴 제목인지 본다. 열이 아니라
// 한 낱말이므로 나누지 않는다.
func isSpreadTitle(cells []cell, size float64) bool {
	if size < minTitleSize || len(cells) < minSpreadLetters {
		return false
	}
	first := cells[1].x - cells[0].end
	for i, c := range cells {
		r, n := utf8.DecodeRuneInString(c.text)
		if n != len(c.text) || !isWide(r) {
			return false
		}
		if i > 0 {
			if gap := c.x - cells[i-1].end; gap > maxSpreadGap*size || math.Abs(gap-first) > 0.1*size {
				return false
			}
		}
	}
	return true
}

// lineWords 는 줄의 런을 붙은 것끼리 이어 낱말로 만든다.
func lineWords(ln textLine) []TextRun {
	var words []TextRun
	for i, r := range ln.chunks {
		if i > 0 {
			prev := ln.chunks[i-1]
			last := &words[len(words)-1]
			if r.table == "" && prev.table == "" && !r.startsWord(prev) {
				last.Text += r.Text
				last.End = math.Max(textRunEnd(prev), textRunEnd(r))
				last.Size = math.Max(last.Size, r.Size)
				continue
			}
		}
		r.End = textRunEnd(r)
		words = append(words, r)
	}
	return words
}

// textRunEnd 는 런의 오른쪽 끝이다. 폭을 모르는 런은 한중일 문자는 1em, 나머지는 0.5em으로 추정한다.
func textRunEnd(run TextRun) float64 {
	if run.End > run.X {
		return run.End
	}
	width := 0.0
	for _, r := range run.Text {
		switch {
		case unicode.Is(unicode.Mn, r):
		case isWide(r):
			width += 1
		default:
			width += 0.5
		}
	}
	return run.X + width*run.Size
}

func lineTol(size float64) float64 {
	t := size * 0.25
	if t < 1.5 {
		return 1.5
	}
	if t > 6 {
		return 6
	}
	return t
}

// isHeadingPrefix matches bullet markers or dotted section numbers (e.g. "1. ",
// "2.1 ", "• ", "- ") without regexp.
func isHeadingPrefix(text string) bool {
	s := strings.TrimLeftFunc(text, unicode.IsSpace)
	if s == "" {
		return false
	}
	for _, r := range s {
		switch r {
		case '\uf0b7', '\u2022', '·', '-', '*':
			return true
		}
		break
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(s) || s[i] != '.' {
		return false
	}
	i++
	for i < len(s) {
		if s[i] >= '0' && s[i] <= '9' {
			i++
			continue
		}
		if s[i] == '.' {
			i++
			continue
		}
		return unicode.IsSpace(rune(s[i]))
	}
	return true
}

func medianFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}
