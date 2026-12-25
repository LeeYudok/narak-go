package main

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"narak/cmd/internal/rewrite"
)

// Item is one scored criterion: the points it got out of Max.
type Item struct {
	Name   string  `json:"name"`
	Max    float64 `json:"max"`
	Points float64 `json:"points"`
	Raw    string  `json:"raw"`
}

// Axis groups the items of one of the three axes; Total is out of 100.
type Axis struct {
	Name  string  `json:"name"`
	Total float64 `json:"total"`
	Items []Item  `json:"items"`
}

// Score is the result for one rewritten report.
type Score struct {
	Name  string  `json:"name"`
	Rank  int     `json:"rank"`
	Total float64 `json:"total"` // mean of the three axes
	Axes  []Axis  `json:"axes"`
}

// Checker counts writing-rule errors in a Markdown file; ok is false when no
// checker is configured.
type Checker func(path string) (errors int, ok bool, err error)

// source holds what the scorer needs from the original document.
type source struct {
	md        string
	sentences []string
	tableRows int
}

func newSource(md string) source {
	return source{md: md, sentences: sourceSentences(md), tableRows: countTableRows(strings.Split(md, "\n"))}
}

// scoreReport scores out against the source on layout, quality and
// readability. checkErrs is the writing checker's error count, or -1 when
// no checker ran; then that item gets full points.
func scoreReport(name string, src source, out string, checkErrs int) Score {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	var body []string
	for _, l := range lines {
		if !strings.HasPrefix(l, "|") {
			body = append(body, l)
		}
	}
	items := bullets(body)

	h2 := headingsOf(lines, 2)
	empty := emptyHeadings(lines)
	overview := overviewItems(lines)
	trows := countTableRows(lines)
	layout := Axis{Name: "레이아웃", Items: []Item{
		boolItem("제목과 개요로 시작", 20, len(lines) > 0 && strings.HasPrefix(lines[0], "# ") && len(h2) > 0 && strings.Contains(h2[0], "개요"), ""),
		boolItem("장 번호 연속", 20, numberedInOrder(h2), itoa(len(h2))+"장"),
		boolItem("빈 소제목 없음", 20, empty == 0, itoa(empty)),
		ratioItem("원문 표 행 유지", 20, float64(trows), float64(src.tableRows), itoa(trows)+"/"+itoa(src.tableRows)),
		boolItem("개요 3개 이내", 20, overview <= 3, itoa(overview)),
	}}

	keep := keptSentences(src.sentences, body)
	missing := len(rewrite.MissingFacts(src.md, out))
	dup := duplicates(items)
	writing := Item{Name: "글쓰기 검사 오류 없음", Max: 20, Points: 20, Raw: "-"}
	if checkErrs >= 0 {
		writing.Points = clamp(20-2*float64(checkErrs), 0, 20)
		writing.Raw = itoa(checkErrs)
	}
	quality := Axis{Name: "품질", Items: []Item{
		ratioItem("원문 문장 보존", 40, float64(keep), float64(len(src.sentences)), itoa(keep)+"/"+itoa(len(src.sentences))),
		{Name: "숫자·코드 누락 없음", Max: 20, Points: clamp(20-5*float64(missing), 0, 20), Raw: itoa(missing)},
		boolItem("중복 항목 없음", 20, dup == 0, itoa(dup)),
		writing,
	}}

	avg, chained, long := itemStats(items)
	backticks := 0
	for _, l := range body {
		if strings.Contains(l, "`") {
			backticks++
		}
	}
	read := Axis{Name: "보기 편함", Items: []Item{
		{Name: "평균 항목 길이", Max: 40, Points: 40 * clamp((90-avg)/45, 0, 1), Raw: itoa(int(avg+0.5)) + "자"},
		ratioItem("쉼표로 이어 쓴 항목 없음", 30, float64(len(items)-chained), float64(len(items)), itoa(chained)),
		{Name: "백틱 없음", Max: 15, Points: clamp(15-5*float64(backticks), 0, 15), Raw: itoa(backticks)},
		{Name: "90자 넘는 항목 없음", Max: 15, Points: clamp(15-5*float64(long), 0, 15), Raw: itoa(long)},
	}}

	s := Score{Name: name, Axes: []Axis{layout, quality, read}}
	for i := range s.Axes {
		for _, it := range s.Axes[i].Items {
			s.Axes[i].Total += it.Points
		}
		s.Axes[i].Total = round1(s.Axes[i].Total)
		s.Total += s.Axes[i].Total
	}
	s.Total = round1(s.Total / float64(len(s.Axes)))
	return s
}

// rank sorts scores by total, highest first, and numbers them.
func rank(scores []Score) {
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Total > scores[j].Total })
	for i := range scores {
		scores[i].Rank = i + 1
	}
}

func boolItem(name string, max float64, ok bool, raw string) Item {
	it := Item{Name: name, Max: max, Raw: raw}
	if ok {
		it.Points = max
	}
	return it
}

func ratioItem(name string, max, got, want float64, raw string) Item {
	r := 1.0
	if want > 0 {
		r = clamp(got/want, 0, 1)
	}
	return Item{Name: name, Max: max, Points: round1(max * r), Raw: raw}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func itoa(n int) string { return strconv.Itoa(n) }

// countTableRows counts table lines that are not separator rows.
func countTableRows(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "|") && strings.Trim(strings.TrimSpace(l), "|-: ") != "" {
			n++
		}
	}
	return n
}

// sourceSentences splits the source prose (not headings or tables) into
// sentences ending in "다." and keeps those longer than 8 characters.
func sourceSentences(md string) []string {
	var out []string
	inFence := false
	for _, l := range strings.Split(md, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || t == "" || strings.HasPrefix(t, "|") || strings.HasPrefix(t, "#") {
			continue
		}
		t = strings.TrimSpace(strings.TrimLeft(t, "- "))
		for _, s := range strings.SplitAfter(t, "다. ") {
			if s = strings.TrimSpace(s); utf8.RuneCountInString(s) > 8 {
				out = append(out, s)
			}
		}
	}
	return out
}

// trigrams returns the 3-rune shingles of t's letters and digits.
func trigrams(t string) map[string]bool {
	var rs []rune
	for _, r := range t {
		if (r >= '가' && r <= '힣') || (r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r))) {
			rs = append(rs, r)
		}
	}
	set := map[string]bool{}
	for i := 0; i+3 <= len(rs); i++ {
		set[string(rs[i:i+3])] = true
	}
	return set
}

// keptSentences counts source sentences of which some output line holds at
// least half the trigrams.
func keptSentences(sents, body []string) int {
	var outs []map[string]bool
	for _, l := range body {
		if strings.TrimSpace(l) != "" {
			outs = append(outs, trigrams(l))
		}
	}
	kept := 0
	for _, s := range sents {
		st := trigrams(s)
		if len(st) == 0 {
			continue
		}
		for _, o := range outs {
			hit := 0
			for g := range st {
				if o[g] {
					hit++
				}
			}
			if 2*hit >= len(st) {
				kept++
				break
			}
		}
	}
	return kept
}

// bullets returns the text of list items ("- x", "1. x", "1) x").
func bullets(body []string) []string {
	var out []string
	for _, l := range body {
		if text, ok := listItemText(l); ok {
			out = append(out, text)
		}
	}
	return out
}

func listItemText(l string) (string, bool) {
	t := strings.TrimLeft(l, " \t")
	if strings.HasPrefix(t, "- ") {
		return strings.TrimSpace(t[2:]), true
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(t) && (t[i] == '.' || t[i] == ')') && t[i+1] == ' ' {
		return strings.TrimSpace(t[i+2:]), true
	}
	return "", false
}

func headingLevel(l string) int {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	if n == 0 || n >= len(l) || l[n] != ' ' {
		return 0
	}
	return n
}

func headingsOf(lines []string, level int) []string {
	var out []string
	for _, l := range lines {
		if headingLevel(l) == level {
			out = append(out, l)
		}
	}
	return out
}

// numberedInOrder reports whether every heading reads "## N." with N
// counting up from 1.
func numberedInOrder(h2 []string) bool {
	if len(h2) == 0 {
		return false
	}
	for i, h := range h2 {
		if !strings.HasPrefix(h, "## "+itoa(i+1)+".") {
			return false
		}
	}
	return true
}

// emptyHeadings counts headings followed directly by a heading of the same
// or a higher level.
func emptyHeadings(lines []string) int {
	n := 0
	for i, l := range lines {
		lv := headingLevel(l)
		if lv == 0 {
			continue
		}
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if nl := headingLevel(next); nl > 0 && nl <= lv {
				n++
			}
			break
		}
	}
	return n
}

// overviewItems counts list items under the "개요" chapter.
func overviewItems(lines []string) int {
	n, in := 0, false
	for _, l := range lines {
		if headingLevel(l) == 2 {
			in = strings.Contains(l, "개요")
			continue
		}
		if _, ok := listItemText(l); in && ok {
			n++
		}
	}
	return n
}

// duplicates counts list items whose letters and digits repeat an earlier
// item.
func duplicates(items []string) int {
	seen := map[string]bool{}
	n := 0
	for _, it := range items {
		var b strings.Builder
		for _, r := range it {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
				b.WriteRune(r)
			}
		}
		k := b.String()
		if seen[k] {
			n++
		}
		seen[k] = true
	}
	return n
}

// clauseEnds are endings that close a clause; one followed by a comma means
// the item chains several statements.
var clauseEnds = []string{"다", "함", "임", "음", "됨", "필요", "완료", "제공", "진행", "단계"}

// itemStats returns the mean item length in runes, the items chaining
// clauses with commas, and the items longer than 90 runes.
func itemStats(items []string) (avg float64, chained, long int) {
	total := 0
	for _, it := range items {
		n := utf8.RuneCountInString(it)
		total += n
		if n > 90 {
			long++
		}
		if chainsClauses(it) {
			chained++
		}
	}
	if len(items) > 0 {
		avg = float64(total) / float64(len(items))
	}
	return avg, chained, long
}

func chainsClauses(it string) bool {
	for _, end := range clauseEnds {
		for _, comma := range []string{", ", "， "} {
			if strings.Contains(it, end+comma) {
				return true
			}
		}
	}
	return false
}
