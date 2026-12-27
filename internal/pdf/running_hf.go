package pdf

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// stripRunningHeadersFooters removes the first and last line of a page when
// that line is running chrome in a PDF of at least 3 pages. Only two kinds of
// line count as chrome: text that is identical on at least half of the pages,
// and page numbers that advance with the page order. Lines that merely differ
// in their digits ("제1조", "합계 1,200원") are body text and stay.
// The second result has one warning per kind of removed line.
func stripRunningHeadersFooters(pageMDs []string) ([]string, []string) {
	n := len(pageMDs)
	if n < 3 {
		return pageMDs, nil
	}
	threshold := max(3, (n+1)/2)
	headers := newRunningLines("header", n, threshold)
	footers := newRunningLines("footer", n, threshold)

	pages := make([][]string, n)
	for i, md := range pageMDs {
		pages[i] = strings.Split(md, "\n")
		if first := firstNonEmptyLine(pages[i]); first >= 0 {
			headers.count(pages[i][first], i)
		}
		if last := lastNonEmptyLine(pages[i]); last >= 0 {
			footers.count(pages[i][last], i)
		}
	}

	out := make([]string, n)
	for i, lines := range pages {
		if firstNonEmptyLine(lines) < 0 {
			out[i] = pageMDs[i]
			continue
		}
		if first := firstNonEmptyLine(lines); headers.remove(lines[first], i) {
			lines = lines[first+1:]
		}
		if last := lastNonEmptyLine(lines); last >= 0 && footers.remove(lines[last], i) {
			lines = lines[:last]
		}
		trimmed := strings.TrimSpace(strings.Join(lines, "\n"))
		if trimmed != "" {
			trimmed += "\n"
		}
		out[i] = trimmed
	}
	return out, append(headers.warnings(), footers.warnings()...)
}

// runningLines counts the lines found at one place of each page and records
// the ones removed from there.
type runningLines struct {
	place     string
	total     int // pages in the document
	threshold int
	counts    map[string]int
	removed   []removedLine
}

// removedLine is one kind of removed line: how many pages had it and what it
// looked like on the first of them.
type removedLine struct {
	key    runningKey
	sample string
	pages  int
}

// runningKey identifies lines that count as the same running line.
type runningKey struct {
	id         string
	pageNumber bool
}

func newRunningLines(place string, total, threshold int) *runningLines {
	return &runningLines{place: place, total: total, threshold: threshold, counts: make(map[string]int)}
}

func (r *runningLines) count(line string, page int) {
	for _, key := range runningKeys(line, page, r.total) {
		r.counts[key.id]++
	}
}

// remove reports whether line is running chrome on the given page and records it.
func (r *runningLines) remove(line string, page int) bool {
	for _, key := range runningKeys(line, page, r.total) {
		if r.counts[key.id] < r.threshold {
			continue
		}
		for i := range r.removed {
			if r.removed[i].key == key {
				r.removed[i].pages++
				return true
			}
		}
		r.removed = append(r.removed, removedLine{key: key, sample: strings.TrimSpace(line), pages: 1})
		return true
	}
	return false
}

func (r *runningLines) warnings() []string {
	var out []string
	for _, l := range r.removed {
		if l.key.pageNumber {
			out = append(out, fmt.Sprintf("pdf: removed page number %s on %d pages, first: %q", r.place, l.pages, l.sample))
			continue
		}
		out = append(out, fmt.Sprintf("pdf: removed repeated %s on %d pages: %q", r.place, l.pages, l.sample))
	}
	return out
}

// runningKeys returns the keys line is counted under: its exact text, and for
// a page number also its shape with the distance between number and page.
// Pages numbered in order share that distance whatever the digit width.
func runningKeys(line string, page, total int) []runningKey {
	text := normalizeRunningLine(line)
	if text == "" {
		return []runningKey{}
	}
	keys := []runningKey{{id: "text:" + text}}
	if shape, num, ok := pageNumber(text, total); ok {
		keys = append(keys, runningKey{id: fmt.Sprintf("page:%d:%s", num-page, shape), pageNumber: true})
	}
	return keys
}

func firstNonEmptyLine(lines []string) int {
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			return i
		}
	}
	return -1
}

func lastNonEmptyLine(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}
	return -1
}

// normalizeRunningLine lowercases line and collapses its spaces. It returns ""
// for lines that are never running chrome: long lines, Markdown headings,
// tables and image links.
func normalizeRunningLine(line string) string {
	s := strings.TrimSpace(line)
	if utf8.RuneCountInString(s) > 120 ||
		strings.HasPrefix(s, "#") || strings.HasPrefix(s, "|") || strings.HasPrefix(s, "![") {
		return ""
	}
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// digitRun is a run of ASCII digits at s[start:end].
type digitRun struct{ start, end int }

func digitRuns(s string) []digitRun {
	var runs []digitRun
	for i := 0; i < len(s); i++ {
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i > start {
			runs = append(runs, digitRun{start, i})
		}
	}
	return runs
}

// pageNumber finds the page number in a normalized line of a document with
// total pages. The number must carry a page word ("page 3 of 12", "3쪽"),
// stand alone in the line ("- 3 -", "3 / 12"), or come with the real page
// total ("https://example.com 3/12"). It returns the line with that number
// replaced by '#'.
func pageNumber(text string, total int) (string, int, bool) {
	runs := digitRuns(text)
	for i, r := range runs {
		if !hasPageWord(text[:r.start], text[r.end:]) && !isPageOfTotal(text, runs[i:], total) &&
			(i > 0 || !isBareNumber(text, runs)) {
			continue
		}
		num, err := strconv.Atoi(text[r.start:r.end])
		if err != nil {
			return "", 0, false
		}
		return text[:r.start] + "#" + text[r.end:], num, true
	}
	return "", 0, false
}

// hasPageWord reports whether the text around a number marks it as a page.
func hasPageWord(before, after string) bool {
	after = strings.TrimLeft(after, " ")
	if strings.HasPrefix(after, "쪽") || strings.HasPrefix(after, "페이지") {
		return true
	}
	before = strings.TrimRight(before, " .")
	if strings.HasSuffix(before, "페이지") {
		return true
	}
	for _, word := range []string{"page", "pg", "p"} {
		rest, ok := strings.CutSuffix(before, word)
		if !ok {
			continue
		}
		if prev, _ := utf8.DecodeLastRuneInString(rest); rest == "" || !unicode.IsLetter(prev) {
			return true
		}
	}
	return false
}

// isPageOfTotal reports whether runs starts with "number/total" set off by
// spaces, where total is the page count of the document.
func isPageOfTotal(text string, runs []digitRun, total int) bool {
	if len(runs) < 2 || !isSlashBetween(text, runs) || text[runs[1].start:runs[1].end] != strconv.Itoa(total) {
		return false
	}
	before, after := text[:runs[0].start], text[runs[1].end:]
	return (before == "" || strings.HasSuffix(before, " ")) && (after == "" || strings.HasPrefix(after, " "))
}

// isSlashBetween reports whether only a slash separates the first two runs.
func isSlashBetween(text string, runs []digitRun) bool {
	return strings.TrimSpace(text[runs[0].end:runs[1].start]) == "/"
}

// isBareNumber reports whether text is only a number, or "number / total",
// with separators around it.
func isBareNumber(text string, runs []digitRun) bool {
	if len(runs) > 2 || strings.Trim(text, "0123456789 -–—−~·•|/[]<>") != "" {
		return false
	}
	return len(runs) == 1 || isSlashBetween(text, runs)
}
