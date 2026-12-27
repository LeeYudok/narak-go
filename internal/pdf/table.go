package pdf

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// textLine 은 같은 기준선 위에 있는 텍스트 런 묶음이다.
type textLine struct {
	y      float64
	size   float64
	chunks []TextRun
}

// cell 은 한 줄 안에서 공백/열 경계로 분리된 한 조각이다.
type cell struct {
	x          float64
	text       string
	tableBreak bool
}

// colGap 은 글자 폭을 뺀 뒤에도 열 경계로 볼 수 있는 최소 여백이다.
const colGap = 12.0
const colTolerance = 5.0

// pageMarkdown 은 이웃한 줄에서 반복되는 열 경계를 찾아 표를 출력한다.
func pageMarkdown(runs []TextRun) string {
	lines := reorderTwoColumnLines(buildLines(runs))
	rows := make([][]cell, len(lines))
	starts := make([][]float64, len(lines))
	headings := make([]bool, len(lines))
	for i, line := range lines {
		rows[i] = splitLine(line)
		headings[i] = isHeading(joinCells(rows[i]))
		if headings[i] {
			continue
		}
		for _, c := range rows[i] {
			if c.tableBreak {
				starts[i] = append(starts[i], c.x)
			}
		}
	}

	var sb strings.Builder
	for i := 0; i < len(rows); {
		end := i + 1
		for end < len(rows) {
			if shareTableBoundary(starts[end-1], starts[end]) {
				end++
				continue
			}
			if end+1 >= len(rows) || headings[end] || !shareTableBoundary(starts[end-1], starts[end+1]) ||
				!fitsInteriorColumns(rows[end], starts[end-1]) || !fitsInteriorColumns(rows[end], starts[end+1]) {
				break
			}
			end += 2
		}
		if end-i >= 2 {
			cols := tableCols(rows[i:end], starts[i:end])
			renderTable(&sb, rows[i:end], cols)
		} else {
			sb.WriteString(joinCells(rows[i]) + "\n")
		}
		i = end
	}
	return sb.String()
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

// fitsInteriorColumns 은 왼쪽 열이 비어 있는 줄이 이웃 행의 내부 열에 정렬되는지 본다.
func fitsInteriorColumns(row []cell, starts []float64) bool {
	if len(row) == 0 {
		return false
	}
	column := 0
	for _, c := range row {
		for column < len(starts) && starts[column] < c.x-colTolerance {
			column++
		}
		if column == len(starts) || starts[column] > c.x+colTolerance {
			return false
		}
		column++
	}
	return true
}

// shareTableBoundary 는 두 줄에서 모두 큰 여백 뒤에 시작하는 열이 있는지 본다.
func shareTableBoundary(a, b []float64) bool {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		delta := a[i] - b[j]
		if math.Abs(delta) <= colTolerance {
			return true
		}
		if delta < 0 {
			i++
		} else {
			j++
		}
	}
	return false
}

// tableCols 는 표의 첫 열과 여러 행에서 반복되는 내부 경계를 모은다.
func tableCols(rows [][]cell, starts [][]float64) []float64 {
	left := rows[0][0].x
	var xs []float64
	for i, row := range rows {
		left = math.Min(left, row[0].x)
		xs = append(xs, starts[i]...)
	}
	sort.Float64s(xs)
	cols := []float64{left}
	for i := 0; i < len(xs); {
		end := i + 1
		for end < len(xs) && xs[end]-xs[i] <= colTolerance {
			end++
		}
		// 한 행 안의 후보는 colGap 이상 떨어져 있으므로 이 묶음은 서로 다른 행을 센다.
		if end-i >= 2 {
			cols = append(cols, xs[i])
		}
		i = end
	}
	return cols
}

func renderTable(sb *strings.Builder, rows [][]cell, cols []float64) {
	for i, row := range rows {
		values := make([]strings.Builder, len(cols))
		column := 0
		for j, c := range row {
			// 단어 여백은 유지하고, 셀 시작 위치에서만 열을 바꾼다.
			if j == 0 || c.tableBreak {
				for column+1 < len(cols) && c.x >= cols[column+1]-colTolerance {
					column++
				}
			} else if column+1 < len(cols) && math.Abs(c.x-cols[column+1]) <= colTolerance {
				column++
			}
			if values[column].Len() != 0 {
				values[column].WriteByte(' ')
			}
			values[column].WriteString(c.text)
		}
		for j := range values {
			sb.WriteByte('|')
			sb.WriteString(strings.ReplaceAll(values[j].String(), "|", `\|`))
		}
		sb.WriteString("|\n")
		if i == 0 {
			sb.WriteString("|" + strings.Repeat("---|", len(cols)) + "\n")
		}
	}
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
	var lines []textLine
	for _, r := range sorted {
		placed := false
		for i := range lines {
			if math.Abs(lines[i].y-r.Y) <= lineTol(lines[i].size) {
				lines[i].chunks = append(lines[i].chunks, r)
				placed = true
				break
			}
		}
		if !placed {
			lines = append(lines, textLine{y: r.Y, size: r.Size, chunks: []TextRun{r}})
		}
	}
	for i := range lines {
		sort.SliceStable(lines[i].chunks, func(a, b int) bool {
			return lines[i].chunks[a].X < lines[i].chunks[b].X
		})
	}
	return lines
}

// splitLine 은 글자 폭을 뺀 여백으로 단어와 열 시작 후보를 구분한다.
func splitLine(ln textLine) []cell {
	chunks := ln.chunks
	if len(chunks) == 0 {
		return nil
	}
	var cells []cell
	var word strings.Builder
	first := cell{x: chunks[0].X}
	word.WriteString(chunks[0].Text)
	for i := 1; i < len(chunks); i++ {
		prev, next := chunks[i-1], chunks[i]
		gap := next.X - textRunEnd(prev)
		size := math.Max(prev.Size, next.Size)
		if gap > math.Max(2, size*0.25) {
			first.text = strings.TrimSpace(word.String())
			cells = append(cells, first)
			word.Reset()
			first = cell{x: next.X, tableBreak: gap > math.Max(colGap, size*1.2)}
		}
		word.WriteString(next.Text)
	}
	first.text = strings.TrimSpace(word.String())
	return append(cells, first)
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
		case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana):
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

// reorderTwoColumnLines detects a clear two-column prose page layout (wide
// left and right prose columns separated by a consistent empty vertical
// gutter) and reorders the two-column region so the left column is read
// top-to-bottom followed by the right column. Narrow tabular layouts are left
// untouched so table detection works normally.
func reorderTwoColumnLines(lines []textLine) []textLine {
	if len(lines) < 6 {
		return lines
	}
	minX := math.Inf(1)
	maxX := math.Inf(-1)
	for _, ln := range lines {
		for _, r := range ln.chunks {
			if r.X < minX {
				minX = r.X
			}
			if end := textRunEnd(r); end > maxX {
				maxX = end
			}
		}
	}
	pageWidth := maxX - minX
	if pageWidth < 280 {
		return lines
	}

	// Candidate split positions near the middle 35%..65% of the page width.
	bestSplit := 0.0
	bestBoth := 0
	const minGutter = 20.0
	const minColSpan = 120.0

	for frac := 0.38; frac <= 0.62; frac += 0.02 {
		split := minX + pageWidth*frac
		both := 0
		crossings := 0
		var leftSpans, rightSpans []float64
		for _, ln := range lines {
			lMin, lMax := math.Inf(1), math.Inf(-1)
			rMin, rMax := math.Inf(1), math.Inf(-1)
			crosses := false
			for _, r := range ln.chunks {
				start := r.X
				end := textRunEnd(r)
				if start < split && end > split {
					crosses = true
					break
				}
				if end <= split {
					if start < lMin {
						lMin = start
					}
					if end > lMax {
						lMax = end
					}
				} else {
					if start < rMin {
						rMin = start
					}
					if end > rMax {
						rMax = end
					}
				}
			}
			if crosses {
				crossings++
				continue
			}
			hasL := lMax > lMin
			hasR := rMax > rMin
			if hasL && hasR {
				if rMin-lMax < minGutter {
					crossings++
					continue
				}
				both++
				leftSpans = append(leftSpans, lMax-lMin)
				rightSpans = append(rightSpans, rMax-rMin)
			}
		}
		if both >= 4 && crossings <= len(lines)/3 && medianFloat(leftSpans) >= minColSpan && medianFloat(rightSpans) >= minColSpan {
			if both > bestBoth {
				bestBoth = both
				bestSplit = split
			}
		}
	}
	if bestBoth < 4 {
		return lines
	}

	var topFull, leftCol, rightCol, botFull []textLine
	startedCols := false
	for _, ln := range lines {
		var lChunks, rChunks []TextRun
		crosses := false
		for _, r := range ln.chunks {
			start := r.X
			end := textRunEnd(r)
			if start < bestSplit && end > bestSplit {
				crosses = true
				break
			}
			if end <= bestSplit {
				lChunks = append(lChunks, r)
			} else {
				rChunks = append(rChunks, r)
			}
		}
		if crosses {
			if !startedCols {
				topFull = append(topFull, ln)
			} else {
				botFull = append(botFull, ln)
			}
			continue
		}
		startedCols = true
		if len(lChunks) > 0 {
			leftCol = append(leftCol, textLine{y: ln.y, size: ln.size, chunks: lChunks})
		}
		if len(rChunks) > 0 {
			rightCol = append(rightCol, textLine{y: ln.y, size: ln.size, chunks: rChunks})
		}
	}
	out := make([]textLine, 0, len(topFull)+len(leftCol)+len(rightCol)+len(botFull))
	out = append(out, topFull...)
	out = append(out, leftCol...)
	out = append(out, rightCol...)
	out = append(out, botFull...)
	return out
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
