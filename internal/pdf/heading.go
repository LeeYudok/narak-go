package pdf

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// pageHints 는 글자 모양만으로 알 수 없는, 쪽의 제목 판정에 쓸 단서다.
type pageHints struct {
	// bookmarks 는 이 쪽을 여는 북마크를 차례로 둔 것이다.
	bookmarks []bookmark
	// used 는 북마크마다 이미 제목을 찾았는지다. 북마크 하나는 제목 하나다.
	used []bool
	// running 은 여러 쪽의 같은 자리에 되풀이되는 줄이다.
	running []runningTop
}

// bookmark 은 북마크의 글을 견주기 좋게 줄인 것이다.
type bookmark struct {
	key   string // 글자와 숫자만 남긴 글
	bare  string // 앞의 절 번호까지 뺀 글
	level int
	exact bool // 쪽에 절 번호까지 같은 줄이 있다
}

type runningTop struct {
	key string
	y   float64
}

const (
	maxTaggedLines = 8
	// headerBand 는 쪽 맨 위와 맨 아래에서 머리말·꼬리말을 찾는 높이다.
	headerBand = 40.0
	// largeHeading 보다 큰 글은 되풀이돼도 머리말이 아니라 제목이다.
	largeHeading = 1.3
)

// addHints 는 문서 전체를 보아야 아는 단서를 쪽마다 붙인다.
func (d *Document) addHints(pages []pageText) {
	clearUntrustedTags(pages)
	addRunningTops(pages)
	from := 0 // 쪽을 모르는 북마크는 앞 북마크의 쪽부터 찾는다.
	for _, item := range d.Outlines() {
		mark := newBookmark(item)
		page := item.Page - 1
		if page < 0 {
			page = findBookmarkPage(pages, from, mark)
		}
		if page < 0 || page >= len(pages) || mark.key == "" {
			continue
		}
		from = page
		mark.exact = hasExactLine(pages[page], mark)
		pages[page].hints.bookmarks = append(pages[page].hints.bookmarks, mark)
	}
}

func newBookmark(item OutlineItem) bookmark {
	return bookmark{key: headingKey(item.Title), bare: headingKey(trimSectionNumber(item.Title)), level: min(item.Depth+1, 6)}
}

// findBookmarkPage 는 북마크와 글이 같은 줄이 있는 첫 쪽이다. 없으면 -1 이다.
func findBookmarkPage(pages []pageText, from int, mark bookmark) int {
	for i := from; i < len(pages); i++ {
		lines := buildLines(pages[i].runs)
		rows := make([]lineCells, len(lines))
		for k, ln := range lines {
			rows[k] = splitCells(ln)
		}
		for k := range rows {
			if mark.lines(rows[k:]) > 0 {
				return i
			}
		}
	}
	return -1
}

// hasExactLine 은 쪽에 북마크의 글과 똑같거나 그 앞부분인 줄이 있는지 본다.
func hasExactLine(p pageText, mark bookmark) bool {
	for _, ln := range buildLines(p.runs) {
		key := headingKey(splitCells(ln).text())
		if strings.HasPrefix(mark.key, key) && len(key)*2 >= len(mark.key) {
			return true
		}
	}
	return false
}

// matches 는 글이 북마크와 같은지 본다. 절 번호는 한쪽에만 있어도 되지만, 번호까지 같은
// 줄이 있는 쪽에서는 그 줄만 맞다.
func (b bookmark) matches(text string) bool {
	key := headingKey(text)
	if key == "" {
		return false
	}
	if key == b.key || b.exact {
		return key == b.key
	}
	bare := headingKey(trimSectionNumber(text))
	return bare == b.key || key == b.bare
}

// headingKey 는 글자와 숫자만 소문자로 남긴다. 띄어쓰기와 문장 부호는 북마크와 본문이 다르다.
func headingKey(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r >= 'ﬀ' && r <= 'ﬄ':
			b.WriteString([...]string{"ff", "fi", "fl", "ffi", "ffl"}[r-'ﬀ'])
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// trimSectionNumber 는 글 앞의 절 번호("3.1", "2)", "A.2")를 뗀다.
func trimSectionNumber(text string) string {
	first, rest, ok := strings.Cut(strings.TrimSpace(text), " ")
	if !ok || !isSectionNumber(first) {
		return text
	}
	return rest
}

// isSectionNumber 는 낱말이 "3.1", "2)", "A.2" 같은 절 번호인지 본다.
func isSectionNumber(word string) bool {
	body := strings.TrimRight(word, ".)")
	if len(body) > 0 && body[0] >= 'A' && body[0] <= 'Z' && (len(body) == 1 && body != word || len(body) > 2 && body[1] == '.') {
		body = strings.TrimPrefix(body[1:], ".")
	}
	return word != "" && word[0] != '.' && strings.Trim(body, "0123456789.") == "" && len(word) <= 12
}

// addRunningTops 는 두 쪽 넘게 같은 자리에 되풀이되는 맨 위와 맨 아래 줄을 찾는다.
func addRunningTops(pages []pageText) {
	if len(pages) < 3 {
		return
	}
	edges := make([][]runningTop, len(pages))
	places := map[string][]float64{} // 줄의 글마다 나온 높이
	for i, p := range pages {
		edges[i] = edgeLines(p.runs)
		for _, e := range edges[i] {
			places[e.key] = append(places[e.key], e.y)
		}
	}
	for i := range pages {
		for _, e := range edges[i] {
			same := 0
			for _, y := range places[e.key] {
				if math.Abs(y-e.y) <= ruleSnap {
					same++
				}
			}
			if same >= 2 {
				pages[i].hints.running = append(pages[i].hints.running, e)
			}
		}
	}
}

// edgeLines 는 쪽의 맨 위와 맨 아래 띠에 있는 줄이다.
func edgeLines(runs []TextRun) []runningTop {
	top, bottom := math.Inf(-1), math.Inf(1)
	for _, r := range runs {
		if r.turn == 0 {
			top, bottom = math.Max(top, r.Y), math.Min(bottom, r.Y)
		}
	}
	var edge []TextRun
	for _, r := range runs {
		if r.turn == 0 && (r.Y >= top-headerBand || r.Y <= bottom+headerBand) {
			edge = append(edge, r)
		}
	}
	var out []runningTop
	for _, ln := range buildLines(edge) {
		if key := runningTopKey(splitCells(ln)); key != "" {
			out = append(out, runningTop{key: key, y: ln.y})
		}
	}
	return out
}

// runningTopKey 는 쪽마다 바뀌는 숫자를 뺀 글이다.
func runningTopKey(row lineCells) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return r
	}, headingKey(row.text()))
}

// isRunning 은 줄이 쪽마다 작게 되풀이되는 머리말이나 꼬리말인지 본다.
func (h pageHints) isRunning(ln textLine, row lineCells, style bodyStyle) bool {
	if len(h.running) == 0 || ln.size >= largeHeading*style.size {
		return false
	}
	key := runningTopKey(row)
	for _, r := range h.running {
		if r.key == key && math.Abs(r.y-ln.y) <= ruleSnap {
			return true
		}
	}
	return false
}

// heading 은 문서가 밝힌 제목이다. 첫 줄에서 n 줄이 한 제목이다.
type heading struct{ level, lines int }

// markedHeadings 는 구조 태그와 북마크가 가리키는 제목을 줄마다 돌려준다.
// 구조 태그가 먼저다.
func (h pageHints) markedHeadings(lines []textLine, rows []lineCells, style bodyStyle) []heading {
	out := make([]heading, len(lines))
	for i := 0; i < len(lines); {
		role, tagged := lineRole(lines[i])
		if tagged && role.level > 0 {
			n := 1
			for i+n < len(lines) && n < maxTaggedLines {
				next, ok := lineRole(lines[i+n])
				if !ok || next != role {
					break
				}
				n++
			}
			for n > 1 && !hasLetter(rows[i].text()) && startsSection(rows[i+1].text()) {
				i, n = i+1, n-1 // 태그가 앞줄의 부스러기까지 감쌌다.
			}
			next := ""
			if i+n < len(rows) && lines[i+n-1].y-lines[i+n].y <= 1.8*lines[i].size {
				next = rows[i+n].text()
			}
			if isTaggedHeading(lines[i], joinRows(rows[i:i+n]), next, style) {
				out[i] = heading{role.level, n}
				h.bookmarkAt(rows[i:]) // 태그로 찾은 제목의 북마크는 다시 쓰지 않는다.
				i += n
				continue
			}
		}
		if !h.isRunning(lines[i], rows[i], style) {
			if mark, ok := h.bookmarkAt(rows[i:]); ok {
				out[i] = mark
				i += mark.lines
				continue
			}
		}
		i++
	}
	return out
}

// isTaggedHeading 은 제목 태그가 붙은 글을 제목으로 쓸지 본다. 자동으로 단 태그는 본문
// 문장에도 붙어 있어, 본문과 모양이 같은 글은 문장이 아니어야 하고 바로 아랫줄 next 로
// 이어지지 않아야 한다.
func isTaggedHeading(ln textLine, text, next string, style bodyStyle) bool {
	if !hasLetter(text) || textUnits(text) > maxHeadingUnits || isCaption(text) {
		return false
	}
	size, bold, _ := lineStyle(ln)
	if size >= 1.15*style.size || bold && !style.bold {
		return true
	}
	return !startsLower(text) && !startsLower(next) && (!strings.HasSuffix(text, ".") || chapterLevel(text) > 0)
}

// bookmarkAt 은 rows 첫머리의 줄을 이은 글과 같은, 아직 쓰지 않은 북마크를 찾는다.
func (h pageHints) bookmarkAt(rows []lineCells) (heading, bool) {
	for i, b := range h.bookmarks {
		if h.used[i] {
			continue
		}
		if n := b.lines(rows); n > 0 {
			h.used[i] = true
			return heading{b.level, n}, true
		}
	}
	return heading{}, false
}

// lines 는 rows 첫머리에서 북마크의 글과 같은 줄 수다. 없으면 0 이다.
func (b bookmark) lines(rows []lineCells) int {
	if len(rows) == 0 || !hasLetter(rows[0].text()) && !isSectionNumber(rows[0].text()) {
		return 0
	}
	for n := 1; n <= min(maxHeadingLines, len(rows)) && len(rows[n-1]) > 0; n++ {
		if text := joinRows(rows[:n]); hasLetter(text) && b.matches(text) {
			return n
		}
	}
	return 0
}

func joinRows(rows []lineCells) string {
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, row.text())
	}
	return strings.Join(parts, " ")
}

func hasLetter(text string) bool { return strings.IndexFunc(text, unicode.IsLetter) >= 0 }

// lineRole 은 줄의 글이 모두 같은 구실일 때 그 구실이다.
func lineRole(ln textLine) (structRole, bool) {
	if len(ln.chunks) == 0 || ln.chunks[0].table != "" {
		return structRole{}, false
	}
	role := ln.chunks[0].role
	for _, r := range ln.chunks {
		if r.role != role {
			return structRole{}, false
		}
	}
	return role, role != structRole{}
}

// isContentsLine 은 제목과 쪽 번호가 떨어져 있는 차례의 한 줄인지 본다.
func isContentsLine(row lineCells) bool {
	if len(row) < 2 || !hasWord(row[0].text()) && len(row) == 2 {
		return false
	}
	last := row[len(row)-1].text()
	return len(last) <= 4 && (strings.Trim(last, "0123456789") == "" || strings.Trim(last, "ivxlc") == "")
}

// startsSection 은 글이 절 번호나 장 이름으로 시작하는지 본다. 앞줄과 다른 제목이다.
func startsSection(text string) bool {
	first, rest, ok := strings.Cut(text, " ")
	return ok && hasLetter(rest) && isSectionNumber(first) && strings.Trim(first, ".)") != "" || chapterLevel(text) > 0
}

const maxChapterUnits = 80

// chapterLevel 은 "CHAPTER 1.", "Appendix A", "제2장 총칙" 처럼 장이나 절의 이름으로
// 시작하는 제목의 단계다. 아니면 0 이다.
func chapterLevel(text string) int {
	if textUnits(text) > maxChapterUnits {
		return 0
	}
	if rest, ok := strings.CutPrefix(text, "제"); ok {
		rest = strings.TrimLeft(rest, " ")
		unit := strings.TrimLeft(strings.TrimLeft(rest, "0123456789"), " ")
		if len(unit) == len(rest) {
			return 0
		}
		name, size := utf8.DecodeRuneInString(unit)
		if after := unit[size:]; after != "" && after[0] != ' ' && after[0] != '.' {
			return 0 // "제2장에서는" 같은 본문
		}
		switch name {
		case '편', '장', '부':
			return 2
		case '절', '관':
			return 3
		}
		return 0
	}
	words := strings.Fields(text)
	if len(words) < 2 {
		return 0
	}
	level := 0
	switch words[0] {
	case "Chapter", "CHAPTER", "Part", "PART", "Appendix", "APPENDIX":
		level = 2
	case "Section", "SECTION":
		level = 3
	}
	label := strings.TrimRight(words[1], ".:")
	if level == 0 || !isChapterLabel(label) {
		return 0
	}
	if len(words) == 2 {
		return level
	}
	next, _ := utf8.DecodeRuneInString(words[2])
	if strings.HasSuffix(text, ".") || unicode.IsLower(next) || label == words[1] && !unicode.IsUpper(next) && next != '—' && next != '–' && next != '-' {
		return 0 // "Section 3 describes ..." 같은 본문
	}
	return level
}

// isChapterLabel 은 장의 번호(숫자, 로마 숫자, 대문자 하나)인지 본다.
func isChapterLabel(label string) bool {
	if label == "" || len(label) > 6 {
		return false
	}
	return strings.Trim(label, "0123456789") == "" || strings.Trim(label, "IVXLC") == "" ||
		len(label) == 1 && label[0] >= 'A' && label[0] <= 'Z'
}

// standsAlone 은 i 번째 줄의 위아래가 보통 줄 간격보다 넓은지 본다. 아래에 짧은 제목이
// 바로 이어지는 것은 된다.
func standsAlone(lines []textLine, rows []lineCells, i int) bool {
	gap := medianGap(lines)
	if i > 0 && (lines[i-1].y-lines[i].y <= 1.25*gap || chapterLevel(rows[i-1].text()) > 0) {
		return false
	}
	if i+1 == len(lines) {
		return i > 0
	}
	next := rows[i+1].text()
	if chapterLevel(next) > 0 {
		return false // 쪽 번호 없는 차례
	}
	return lines[i].y-lines[i+1].y > 1.25*gap || textUnits(next)*2 < maxChapterUnits && !strings.HasSuffix(next, ".")
}

// medianGap 은 이웃한 줄 사이 거리의 중앙값이다.
func medianGap(lines []textLine) float64 {
	gaps := make([]float64, 0, len(lines))
	for i := 1; i < len(lines); i++ {
		gaps = append(gaps, lines[i-1].y-lines[i].y)
	}
	return medianFloat(gaps)
}
