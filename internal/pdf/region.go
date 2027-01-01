package pdf

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// bodyStyle 은 문서 본문의 글자 크기와 굵기다. 제목은 이 값과 견주어 정한다.
type bodyStyle struct {
	size float64
	bold bool
}

// documentStyle 은 글자가 가장 많이 쓰인 크기를 본문으로 본다.
func documentStyle(pages []pageText) bodyStyle {
	counts := map[float64]int{}
	bold, total := 0, 0
	for _, p := range pages {
		for _, r := range p.runs {
			n := utf8.RuneCountInString(r.Text)
			counts[math.Round(r.Size*2)/2] += n
			total += n
			if r.Bold {
				bold += n
			}
		}
	}
	style := bodyStyle{bold: bold*2 > total}
	best := 0
	for size, n := range counts {
		if n > best || n == best && size < style.size {
			style.size, best = size, n
		}
	}
	return style
}

// markdown 은 쪽의 글을 읽는 순서로 늘어놓고 표와 제목을 표시한다.
func (t pageText) markdown(style bodyStyle) string {
	w := pageWriter{style: style, hints: t.hints}
	w.hints.used = make([]bool, len(t.hints.bookmarks))
	upright, turned := splitTurned(placeTables(t.runs, t.rules))
	w.region(upright, 0)
	for _, ln := range buildLines(turned) {
		w.sb.WriteString(joinCells(splitLine(ln)) + "\n")
	}
	return w.sb.String()
}

// splitTurned 는 표 밖에서 쪽의 글과 다르게 누운 글을 떼어 바로 세운다. 여백에 세로로
// 쓴 글이 본문 줄에 섞이지 않는다.
func splitTurned(runs []TextRun) (upright, turned []TextRun) {
	for _, r := range runs {
		if r.turn == 0 {
			upright = append(upright, r)
			continue
		}
		start := mulMatrix([6]float64{1, 0, 0, 1, r.X, r.Y}, quarterTurns[r.turn])
		end := mulMatrix([6]float64{1, 0, 0, 1, r.End, r.endY}, quarterTurns[r.turn])
		r.X, r.Y, r.End, r.turn = start[4], start[5], end[4], 0
		turned = append(turned, r)
	}
	return upright, turned
}

// pageMarkdown 은 괘선 정보가 없는 런만으로 쪽의 마크다운을 만든다.
func pageMarkdown(runs []TextRun) string {
	t := pageText{runs: runs}
	return t.markdown(documentStyle([]pageText{t}))
}

const maxRegionDepth = 16

// pageWriter 는 쪽 하나의 마크다운을 쓴다.
type pageWriter struct {
	sb    strings.Builder
	style bodyStyle
	hints pageHints
}

// region 은 단으로 나뉜 구역을 위, 왼쪽, 오른쪽, 아래 순서로 쓴다.
func (w *pageWriter) region(runs []TextRun, depth int) {
	lines := buildLines(runs)
	g, ok := findGutter(lines)
	if !ok || depth >= maxRegionDepth {
		w.lines(lines)
		return
	}
	var parts [4][]TextRun
	for i, ln := range lines {
		for _, r := range ln.chunks {
			part := 0
			switch {
			case i > g.last:
				part = 3
			case i >= g.first && r.X >= g.x:
				part = 2
			case i >= g.first:
				part = 1
			}
			parts[part] = append(parts[part], r)
		}
	}
	for _, part := range parts {
		if len(part) > 0 {
			w.region(part, depth+1)
		}
	}
}

// gutter 는 first..last 줄을 왼쪽 단과 오른쪽 단으로 가르는 자리다.
type gutter struct {
	x           float64
	first, last int
}

const (
	minGutter      = 6.0  // 단 사이 여백의 최소 폭
	minColumnLines = 4    // 단으로 볼 최소 줄 수
	minColumnFill  = 0.55 // 산문 단에서 줄이 단 폭을 채우는 비율의 중앙값
	minColumnChars = 10   // 산문 단에서 한 줄 글자 수의 중앙값
	alignTolerance = 2.5
)

// findGutter 는 여러 줄에 걸쳐 글이 지나지 않는 세로 여백 가운데 두 산문 단을 가르는
// 가장 긴 것을 찾는다. 표의 열 사이도 비어 있지만 칸의 글이 짧아 산문이 아니다.
func findGutter(lines []textLine) (gutter, bool) {
	words := make([][]TextRun, len(lines))
	starts := map[int]int{}
	for i, ln := range lines {
		words[i] = lineWords(ln)
		for k, w := range words[i] {
			// 단의 왼쪽 끝은 앞 낱말과 떨어져 시작하는 자리다.
			if k == 0 || w.X-textRunEnd(words[i][k-1]) >= minGutter {
				starts[int(math.Round(w.X))]++
			}
		}
	}
	var xs []int
	for x, n := range starts {
		if n+starts[x-1]+starts[x+1] >= minColumnLines {
			xs = append(xs, x)
		}
	}
	sort.Ints(xs)
	var best gutter
	bestHeight := 0.0
	for _, x := range xs {
		at := float64(x) - alignTolerance
		for i := 0; i < len(lines); {
			end := i
			for end < len(lines) && clearAt(words[end], at) &&
				(end == i || lines[end-1].y-lines[end].y <= 5*math.Max(lines[end].size, lines[end-1].size)) {
				end++
			}
			if end == i {
				i++
				continue
			}
			if h := columnHeight(lines[i:end], words[i:end], at); h > bestHeight {
				best, bestHeight = gutter{x: at, first: i, last: end - 1}, h
			}
			i = end
		}
	}
	return best, bestHeight > 0
}

// clearAt 은 줄의 낱말이 x 와 그 왼쪽 여백을 지나지 않는지 본다.
func clearAt(words []TextRun, x float64) bool {
	for _, w := range words {
		if w.X < x && textRunEnd(w) > x-minGutter+alignTolerance {
			return false
		}
	}
	return true
}

// columnHeight 는 x 의 양쪽이 모두 산문 단이면 두 단이 나란한 높이를, 아니면 0 을 준다.
func columnHeight(lines []textLine, words [][]TextRun, x float64) float64 {
	var left, right columnShape
	for i, ln := range lines {
		split := 0
		for split < len(words[i]) && words[i][split].X < x {
			split++
		}
		left.add(ln.y, words[i][:split])
		right.add(ln.y, words[i][split:])
	}
	if !left.isProse() || !right.isProse() {
		return 0
	}
	return math.Min(left.top, right.top) - math.Max(left.bottom, right.bottom)
}

// columnShape 는 단 하나의 줄 폭과 글자 수를 모은다.
type columnShape struct {
	top, bottom, x0, x1 float64
	widths, chars       []float64
}

func (c *columnShape) add(y float64, words []TextRun) {
	if len(words) == 0 {
		return
	}
	x0, x1 := words[0].X, textRunEnd(words[len(words)-1])
	if len(c.widths) == 0 {
		c.top, c.x0, c.x1 = y, x0, x1
	}
	c.bottom, c.x0, c.x1 = y, math.Min(c.x0, x0), math.Max(c.x1, x1)
	n := 0
	for _, w := range words {
		n += textUnits(w.Text)
	}
	c.widths = append(c.widths, x1-x0)
	c.chars = append(c.chars, float64(n))
}

// textUnits 는 글의 길이다. 한중일 글자는 라틴 글자 둘로 센다.
func textUnits(text string) int {
	n := 0
	for _, r := range text {
		if isWide(r) {
			n++
		}
		n++
	}
	return n
}

func isWide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana)
}

func (c *columnShape) isProse() bool {
	return len(c.widths) >= minColumnLines && medianFloat(c.chars) >= minColumnChars &&
		medianFloat(c.widths) >= minColumnFill*(c.x1-c.x0)
}

// lines 는 한 단 안의 줄을 차례로 쓰면서 괘선 없는 표와 제목을 찾는다.
func (w *pageWriter) lines(lines []textLine) {
	rows := make([]lineCells, len(lines))
	for i, ln := range lines {
		rows[i] = splitCells(ln)
	}
	marked := w.hints.markedHeadings(lines, rows, w.style)
	chart := chartRows(rows)
	plain := 0 // 이 줄까지는 제목이 아닌 것으로 이미 정했다.
	loose := 0 // 이 줄까지는 표가 아닌 것으로 이미 정했다.
	for i := 0; i < len(lines); {
		level, n := marked[i].level, marked[i].lines
		if level == 0 && i >= loose && !chart[i] {
			end := i + 1 // 문서가 밝힌 제목과 그래프의 글은 표에 넣지 않는다.
			for end < len(lines) && marked[end].level == 0 && !chart[end] {
				end++
			}
			size, ok := writeAlignedTable(&w.sb, rows[i:end])
			if ok {
				i += size
				continue
			}
			loose = i + size
		}
		if level == 0 && i >= plain {
			level, n = w.headingAt(lines, rows, i)
			plain = i + n
		}
		if level > 0 {
			w.sb.WriteString(strings.Repeat("#", level) + " " + joinRows(rows[i:i+n]) + "\n")
			i += n
			continue
		}
		var tables []string
		var words []TextRun
		for _, r := range lines[i].chunks {
			if r.table != "" {
				tables = append(tables, r.table)
			} else {
				words = append(words, r)
			}
		}
		if len(words) > 0 {
			w.sb.WriteString(joinCells(splitLine(textLine{size: lines[i].size, chunks: words})) + "\n")
		}
		for _, table := range tables {
			endTable(&w.sb)
			w.sb.WriteString(table)
		}
		i++
	}
}

const (
	maxHeadingLines = 4
	maxHeadingUnits = 200
)

// headingAt 은 at 번째 줄부터 모양이 같은 줄 묶음을 찾아, 제목이면 그 단계와 줄 수를,
// 제목이 아니면 0 과 줄 수를 돌려준다.
// 본문보다 큰 글자이거나, 본문이 굵지 않은 문서에서 줄 전체가 굵으면 제목이다.
// 본문과 모양이 같아도 장의 이름이 홀로 서 있으면 제목이다.
func (w *pageWriter) headingAt(lines []textLine, rows []lineCells, at int) (int, int) {
	size, bold, ok := lineStyle(lines[at])
	if !ok || w.style.size <= 0 || w.notHeading(lines[at], rows[at]) {
		return 0, 1
	}
	ratio := size / w.style.size
	big := ratio >= 1.15
	if !big && (!bold || w.style.bold || ratio < 0.95) {
		if ratio >= 0.95 && len(rows[at]) <= 2 && standsAlone(lines, rows, at) {
			return chapterLevel(rows[at].text()), 1
		}
		return 0, 1
	}
	n, units := 1, textUnits(rows[at].text())
	for at+n < len(lines) {
		s, b, ok := lineStyle(lines[at+n])
		if !ok || math.Abs(s-size) > 0.5 || b != bold || lines[at+n-1].y-lines[at+n].y > headingGap(rows[at+n])*size {
			break
		}
		units += textUnits(rows[at+n].text())
		n++
	}
	if n > maxHeadingLines || units > maxHeadingUnits {
		return 0, n
	}
	n = w.headingLines(lines[at:at+n], rows[at:at+n])
	for _, row := range rows[at : at+n] {
		if len(row) >= 3 {
			return 0, n // 여러 칸으로 나뉜 줄은 표나 나란한 글이다.
		}
	}
	text := rows[at].text()
	if !hasWord(text) || isCaption(text) || isListItem(text) {
		return 0, n
	}
	if ratio < 1.3 && (startsLower(text) || strings.HasSuffix(rows[at+n-1].text(), ".") && chapterLevel(text) == 0) {
		return 0, n
	}
	switch {
	case ratio >= 1.6:
		return 1, n
	case ratio >= 1.3:
		return 2, n
	}
	return 3, n
}

// headingGap 은 다음 줄이 같은 제목이려면 넘지 않아야 할 줄 간격(글자 크기 기준)이다.
// 소문자로 시작하는 줄은 앞줄에서 이어진 글이라 조금 더 떨어져도 된다.
func headingGap(next lineCells) float64 {
	if startsLower(next.text()) {
		return 2.4
	}
	return 1.8
}

// headingLines 는 모양이 같은 줄 묶음에서 첫 제목이 차지하는 줄 수다. 절 번호로 시작하는
// 줄과, 앞의 줄 간격보다 눈에 띄게 떨어진 줄은 다른 제목이다.
func (w *pageWriter) headingLines(lines []textLine, rows []lineCells) int {
	for n := 1; n < len(lines); n++ {
		gap := lines[n-1].y - lines[n].y
		if startsSection(rows[n].text()) || w.notHeading(lines[n], rows[n]) || isListItem(rows[n].text()) ||
			n > 1 && gap > 1.3*(lines[0].y-lines[1].y) {
			return n
		}
	}
	return len(lines)
}

// notHeading 은 모양과 관계없이 제목이 아닌 줄인지 본다. 태그가 표나 차례라고 밝힌 글,
// 쪽마다 되풀이되는 머리말, 쪽 번호가 붙은 차례다.
func (w *pageWriter) notHeading(ln textLine, row lineCells) bool {
	if role, ok := lineRole(ln); ok && role.plain {
		return true
	}
	return w.hints.isRunning(ln, row, w.style) || ln.size < largeHeading*w.style.size && isContentsLine(row)
}

// lineStyle 은 줄에서 가장 많이 쓰인 글자 크기와, 줄 전체가 굵은지를 돌려준다.
func lineStyle(ln textLine) (float64, bool, bool) {
	size, most := 0.0, 0
	bold := true
	for _, r := range ln.chunks {
		if r.table != "" {
			return 0, false, false
		}
		if n := utf8.RuneCountInString(r.Text); n > most {
			size, most = r.Size, n
		}
		bold = bold && r.Bold
	}
	return size, bold, most > 0
}

// hasWord 는 글에 이어진 글자가 두 자 이상 있는지 본다. 쪽 번호와 기호는 제목이 아니다.
func hasWord(text string) bool {
	run := 0
	for _, r := range text {
		if !unicode.IsLetter(r) {
			run = 0
			continue
		}
		if run++; run >= 2 {
			return true
		}
	}
	return false
}

// isListItem 은 글머리표로 시작하는 항목이거나 점선으로 쪽 번호를 이은 차례인지 본다.
func isListItem(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	return strings.ContainsRune("-–•·∙*※○●◦□■▪▶►◆◇❍➢⮚", first) || strings.Contains(text, "····") || strings.Contains(text, "....") || strings.Contains(text, "……")
}

// isCaption 은 "Figure 2.1", "표 3" 처럼 그림이나 표의 설명인지 본다.
func isCaption(text string) bool {
	lower := strings.ToLower(strings.TrimLeft(text, "<[( "))
	for _, word := range []string{"figure", "fig.", "table", "chart", "그림", "표", "도표", "사진"} {
		rest, ok := strings.CutPrefix(lower, word)
		if rest = strings.TrimLeft(rest, " "); ok && rest != "" && (rest[0] >= '0' && rest[0] <= '9' || rest[0] == ':') {
			return true
		}
	}
	return false
}

// startsLower 는 글이 라틴 소문자로 시작하는지 본다. 앞줄에서 이어진 글이다.
func startsLower(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	return unicode.IsLower(first)
}
