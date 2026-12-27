package pdf

import (
	"math"
	"strconv"
	"strings"
)

const (
	// maxHeaderRows 는 표 머리글로 떼어 볼 줄 수의 상한이다.
	maxHeaderRows = 3
	// headerWordGap 은 머리글에서 다른 열의 글로 볼 최소 여백(글자 크기 기준)이다.
	headerWordGap = 0.55
	// valueGap 은 이웃한 두 값을 다른 열로 볼 최소 여백(글자 크기 기준)이다.
	valueGap = 0.45
	// spaceGap 보다 좁은 여백은 띄어쓰기다. 열의 자리에 맞아도 나누지 않는다.
	spaceGap = 0.35
)

// tableFit 은 줄 묶음의 열과, 그 열에 칸 단위로 맞출 머리글의 줄 수다.
type tableFit struct {
	cols   []float64
	header int
	spans  []span // 본문 칸이 열마다 차지하는 폭
	// crossed 는 본문에 여러 열에 걸친 줄이 많은지다.
	crossed bool
}

type span struct{ from, to float64 }

// recut 은 줄을 gap 보다 넓은 여백에서 다시 나눈다. 숫자끼리는 더 좁아도 나눈다.
func (row lineCells) recut(gap func(size float64) float64) lineCells {
	var out lineCells
	for _, c := range row {
		for _, w := range c.words {
			limit := gap(c.size)
			if len(out) > 0 && isValue(w.text) && isValue(out[len(out)-1].lastWord()) {
				limit = math.Min(limit, c.size*valueGap)
			}
			if len(out) == 0 || w.x-out[len(out)-1].x1 > limit {
				out = append(out, tableCell{x0: w.x, y: c.y, size: c.size})
			}
			last := &out[len(out)-1]
			last.words = append(last.words, w)
			last.x1 = w.end
		}
	}
	return out
}

func (c tableCell) lastWord() string { return c.words[len(c.words)-1].text }

// isValue 는 낱말이 숫자이거나 값이 없다는 줄표인지 본다.
func isValue(word string) bool {
	_, ok := tickValue(word)
	return ok || word == "-" || word == "–" || word == "—"
}

func narrowGap(size float64) float64 { return math.Max(4, size*0.8) }

// fitTable 은 rows 의 열을 구한다. 여러 열에 걸친 머리글이 있으면 열이 합쳐지므로 위쪽
// 줄을 하나씩 떼어 보고, 나머지 줄에서 열이 더 나올 때만 뗀다.
func fitTable(rows []lineCells) tableFit {
	fit := tableFit{cols: tableColumns(rows)}
	fine := make([]lineCells, len(rows))
	for i, row := range rows {
		fine[i] = row.recut(narrowGap)
	}
	for h := 0; h <= maxHeaderRows && h+2 <= len(rows); h++ {
		if h > 0 && (hasLongCell(fine[h-1]) || mostlyValues(fine[h-1])) {
			break // 문장과 값은 머리글이 아니다.
		}
		body := fine[h:]
		if countTableRows(body) < 3 {
			body = rows[h:] // 두 줄만으로는 좁은 여백이 열인지 알 수 없다.
		}
		if len(fit.cols) < 2 && (h == 0 || countTableRows(fine[h:]) < 3) {
			continue // 좁은 여백만으로 표가 되지는 않는다.
		}
		if cols := tableColumns(body); len(cols) > len(fit.cols) && fillsColumns(body, cols) && !crossedOften(body, cols) {
			fit.cols, fit.header = cols, h
		}
	}
	if len(fit.cols) < 2 {
		return fit
	}
	for h := fit.header; h < min(maxHeaderRows, len(rows)-1); h++ {
		if hasLongCell(fine[h]) || mostlyValues(fine[h]) || countTableRows(fine[h+1:]) < 2 {
			break // 머리글이 아니거나, 남는 줄이 표가 아니다.
		}
		if crossesColumns(fine[h], fit.cols) {
			fit.header = h + 1
		}
	}
	fit.spans = columnSpans(fine[fit.header:], fit.cols)
	fit.crossed = crossedOften(fine[fit.header:], fit.cols)
	return fit
}

// mostlyValues 는 줄의 낱말 태반이 숫자인지 본다.
func mostlyValues(row lineCells) bool {
	values, words := 0, 0
	for _, c := range row {
		for _, w := range c.words {
			if words++; isValue(w.text) {
				values++
			}
		}
	}
	return values*2 > words
}

func countTableRows(rows []lineCells) int {
	n := 0
	for _, row := range rows {
		if len(row) >= 2 {
			n++
		}
	}
	return n
}

// fillsColumns 는 열마다 글이 있는 줄이 넉넉한지 본다. 어쩌다 맞은 여백은 열이 아니다.
func fillsColumns(rows []lineCells, cols []float64) bool {
	filled := make([]int, len(cols))
	for _, row := range rows {
		seen := -1
		for _, c := range row {
			if k := columnOf(cols, c.words[0]); k != seen {
				filled[k]++
				seen = k
			}
		}
	}
	for _, n := range filled {
		if n < 2 || n*10 < 3*countTableRows(rows) {
			return false
		}
	}
	return true
}

// crossesColumns 는 줄에 여러 열에 걸친 칸이 있는지 본다.
func crossesColumns(row lineCells, cols []float64) bool {
	for _, c := range row {
		if columnOf(cols, c.words[0]) != columnOf(cols, c.words[len(c.words)-1]) {
			return true
		}
	}
	return false
}

// crossedOften 은 여러 열에 걸친 줄이 다섯에 하나보다 많은지 본다. 잘못 나눈 열이다.
func crossedOften(rows []lineCells, cols []float64) bool {
	n := 0
	for _, row := range rows {
		if crossesColumns(row, cols) {
			n++
		}
	}
	return n*5 > len(rows)
}

func columnSpans(rows []lineCells, cols []float64) []span {
	spans := make([]span, len(cols))
	for k, x := range cols {
		spans[k] = span{x, x}
	}
	for _, row := range rows {
		for _, c := range row {
			first, last := columnOf(cols, c.words[0]), columnOf(cols, c.words[len(c.words)-1])
			if first == last {
				spans[first] = span{math.Min(spans[first].from, c.x0), math.Max(spans[first].to, c.x1)}
			}
		}
	}
	return spans
}

// covered 는 칸이 걸친 첫 열과 마지막 열이다. 긴 이름 열의 끝에 살짝 닿은 것은 걸친 것이
// 아니다. 어느 열에도 제대로 걸치지 않았으면 닿은 첫 열, 닿은 열도 없으면 가까운 열이다.
func (f tableFit) covered(c tableCell) (int, int) {
	first, last, touched, near := -1, -1, -1, 0
	distance := math.Inf(1)
	for k, s := range f.spans {
		shared := math.Min(c.x1, s.to) - math.Max(c.x0, s.from)
		if shared > 0 && touched < 0 {
			touched = k
		}
		if shared > 0 && shared >= 0.5*math.Min(c.x1-c.x0, s.to-s.from) {
			if first < 0 {
				first = k
			}
			last = k
		}
		if -shared < distance {
			near, distance = k, -shared
		}
	}
	switch {
	case first >= 0:
		return first, last
	case touched >= 0:
		return touched, touched
	}
	return near, near
}

// rowValues 는 본문 줄을 열에 나눈다. 띄어쓰기만큼만 떨어진 낱말은 열의 자리를 넘어도
// 이어진 글이라, 다음 열의 첫 자리에서 시작하거나 숫자끼리일 때만 나눈다.
func (f tableFit) rowValues(row lineCells) []string {
	values := make([]string, len(f.cols))
	space := spaceGap
	if mostlyValues(row) {
		space = 0 // 값이 늘어선 줄에는 문장이 없다.
	}
	for _, c := range row.recut(wordsApart) {
		k := columnOf(f.cols, c.words[0])
		for i, w := range c.words {
			if to := columnOf(f.cols, w); i > 0 && to > k &&
				(math.Abs(w.x-f.spans[to].from) <= 1.5 && w.x-c.words[i-1].end >= space*c.size || isValue(w.text) && isValue(c.words[i-1].text)) {
				k = to
			}
			values[k] = strings.TrimSpace(values[k] + " " + w.text)
		}
	}
	return values
}

func wordsApart(size float64) float64 { return size * headerWordGap }

// headerValues 는 머리글 줄을 칸 단위로 열에 나눈다. 여러 열에 걸친 칸은 첫 열에만 쓴다.
// 낱말마다 나누어 모든 열이 차면 낱말 사이가 띄어쓰기만큼 좁아도 나눈다.
func (f tableFit) headerValues(row lineCells) []string {
	values, full := f.placeHeader(f.namedCells(row, 0))
	if !full {
		values, _ = f.placeHeader(f.namedCells(row, spaceGap))
	}
	return values
}

// placeHeader 는 머리글의 칸을 열에 놓고, 빈 열이 없는지를 함께 돌려준다.
func (f tableFit) placeHeader(cells lineCells) ([]string, bool) {
	values := make([]string, len(f.cols))
	next := 0 // 앞 칸이 쓴 열의 다음 열
	for _, c := range cells {
		first, last := f.covered(c)
		k := max(first, min(next, last))
		values[k] = strings.TrimSpace(values[k] + " " + c.text())
		next = k + 1
	}
	for _, text := range values {
		if text == "" {
			return values, false
		}
	}
	return values, true
}

// namedCells 는 머리글 줄의 칸이다. 셋 이상의 열에 걸친 칸은, 낱말이 저마다 한 열에 놓이고
// 빠진 열이 없고 나눌 자리의 여백이 space(글자 크기 기준) 이상이면 열마다 나눈다.
func (f tableFit) namedCells(row lineCells, space float64) lineCells {
	var out lineCells
	for _, c := range row.recut(wordsApart) {
		first, last := f.covered(c)
		each, prev := last-first >= 2, first-1
		var parts lineCells
		for i, w := range c.words {
			word := tableCell{x0: w.x, x1: w.end, y: c.y, size: c.size, words: []cell{w}}
			from, to := f.covered(word)
			switch {
			case from != to || from < max(prev, first) || from > prev+1:
				each = false
			case from == prev:
				part := &parts[len(parts)-1]
				part.words, part.x1 = append(part.words, w), w.end
			case i > 0 && w.x-c.words[i-1].end < space*c.size:
				each = false
			default:
				parts = append(parts, word)
			}
			if !each {
				break
			}
			prev = from
		}
		if each && prev == last {
			out = append(out, parts...)
		} else {
			out = append(out, c)
		}
	}
	return out
}

// headerAbove 는 rows 첫머리에, 낱말 사이가 좁아 칸이 나뉘지 않은 머리글 줄이 있고 그
// 아래로 열이 셋 이상인 표가 이어지면 머리글의 줄 수와 표의 줄 수를 돌려준다.
func headerAbove(rows []lineCells) (int, int) {
	for h := 1; h < maxHeaderRows && h+1 < len(rows); h++ {
		if len(rows[h-1]) == 0 || len(rows[h]) == 0 || rows[h-1][0].y-rows[h][0].y > 2.2*rows[h][0].size {
			return 0, 0
		}
		n := alignedRows(rows[h:])
		if n < 2 {
			continue
		}
		fit := fitTable(rows[h : h+n])
		if len(fit.cols) < 3 || countTableRows(rows[h:h+n]) < 3 || !fit.isHeader(rows[:h]) {
			return 0, 0
		}
		return h, h + n
	}
	return 0, 0
}

// isHeader 는 줄마다 글이 둘 이상의 열로 갈리고, 모두 합쳐 거의 모든 열을 채우는지 본다.
func (f tableFit) isHeader(rows []lineCells) bool {
	named := make([]bool, len(f.cols))
	for _, row := range rows {
		cells := row.recut(wordsApart)
		sentence := strings.HasSuffix(strings.TrimRight(row.text(), ")”\""), ".")
		if len(cells) < 2 || sentence || hasLongCell(cells) {
			return false
		}
		prev := -1
		for _, c := range cells {
			first, last := f.covered(c)
			if first <= prev || c.x1 < f.spans[first].from || c.x0 > f.spans[last].to {
				return false // 열에 맞지 않는 글은 표 위의 문장이다.
			}
			prev = last
			for k := first; k <= last; k++ {
				named[k] = true
			}
		}
	}
	count := 0
	for _, ok := range named {
		if ok {
			count++
		}
	}
	return count >= len(f.cols)-1
}

// maxTickDistance 는 그래프의 이웃한 세로축 눈금 사이 거리의 상한이다.
const maxTickDistance = 60.0

// chartRows 는 그래프의 축과 그 위의 글이 놓인 줄을 표시한다. 같은 간격으로 놓인 등차
// 숫자가 가로축이고, 그 위 왼쪽에 아래로 줄어드는 숫자가 세로축이다.
func chartRows(rows []lineCells) []bool {
	chart := make([]bool, len(rows))
	for i, row := range rows {
		left, ticks := axisTicks(row)
		if ticks == 0 {
			continue
		}
		top, marks, dense := i, 0, 0
		value := math.Inf(-1)
		for k := i - 1; k >= 0 && len(rows[k]) > 0 && rows[k+1][0].y-rows[k][0].y <= maxTickDistance; k-- {
			if hasLongCell(rows[k]) {
				break
			}
			if len(rows[k]) > ticks/2+1 {
				dense++
			}
			first := rows[k][0].words[0]
			if v, ok := tickValue(first.text); ok && first.end <= left+colGap {
				if v <= value {
					break
				}
				value = v
				marks++
				top = k
			}
		}
		if marks < 2 || dense*2 > i-top {
			continue
		}
		for k := top; k <= i; k++ {
			chart[k] = true
		}
	}
	return chart
}

func hasChart(rows []lineCells) bool {
	for _, chart := range chartRows(rows) {
		if chart {
			return true
		}
	}
	return false
}

func hasLongCell(row lineCells) bool {
	for _, c := range row {
		if textUnits(c.text()) > 40 {
			return true
		}
	}
	return false
}

// axisTicks 는 줄에 같은 간격으로 놓인 등차 숫자가 넷 이상 있으면 첫 숫자의 자리와 숫자의
// 수를 돌려준다.
func axisTicks(row lineCells) (float64, int) {
	var xs, values []float64
	for _, c := range row {
		for _, w := range c.words {
			if v, ok := tickValue(w.text); ok {
				xs = append(xs, (w.x+w.end)/2)
				values = append(values, v)
			}
		}
	}
	for i := 0; i+3 < len(xs); i++ {
		dx, dv := xs[i+1]-xs[i], values[i+1]-values[i]
		n := 2
		for i+n < len(xs) && dv > 0 && math.Abs(xs[i+n]-xs[i+n-1]-dx) <= 0.1*dx && math.Abs(values[i+n]-values[i+n-1]-dv) <= 0.001*dv {
			n++
		}
		if n >= 4 {
			return xs[0], len(xs)
		}
	}
	return 0, 0
}

func tickValue(text string) (float64, bool) {
	text = strings.ReplaceAll(strings.TrimSuffix(text, "%"), ",", "")
	if strings.Trim(text, "0123456789.-") != "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(text, 64)
	return v, err == nil
}
