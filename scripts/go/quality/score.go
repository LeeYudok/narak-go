package main

import (
	"html"
	"path/filepath"
	"strings"
	"unicode"
)

// criterion is one scored property of a converted document.
type criterion int

const (
	critText   criterion = iota // text kept
	critOrder                   // neighbouring characters kept together
	critClean                   // no broken characters
	critTable                   // tables are valid GFM
	critLink                    // image links parse and resolve
	critStable                  // finishes without crash or timeout
	critCount
)

var critNames = [critCount]string{"글 보존", "글 순서", "깨진 글자 없음", "표 문법", "그림 링크", "안정성"}

// critPoints adds up to 100. Criteria that do not apply to a document are left
// out and the rest is scaled back to 100.
var critPoints = [critCount]float64{35, 20, 10, 15, 10, 10}

// minRefRunes is the least reference text worth comparing.
const minRefRunes = 10

// scorecard holds the achieved share (0 to 1) of each criterion that applies.
type scorecard struct {
	share   [critCount]float64
	applies [critCount]bool
	// precision is the share of the output found in the reference. It is shown
	// but not scored: sheet names, comments and chart text are wanted output
	// that a plain text reference lacks.
	precision float64
}

func (s *scorecard) set(c criterion, share float64) {
	s.share[c], s.applies[c] = share, true
}

func (s scorecard) total() float64 {
	var got, max float64
	for c := range critPoints {
		if s.applies[c] {
			got += critPoints[c] * s.share[c]
			max += critPoints[c]
		}
	}
	if max == 0 {
		return 0
	}
	return 100 * got / max
}

// scoreText compares Markdown with independently extracted text. For
// spreadsheets only letters count: a number is stored unformatted, so the
// reference cannot tell how the cell reads.
func scoreText(s *scorecard, md, ref string, lettersOnly bool) {
	want := comparable(ref, lettersOnly)
	if len(want) < minRefRunes {
		return
	}
	got := comparable(visibleText(md), lettersOnly)
	same := overlap(counts(want), counts(got))
	s.set(critText, float64(same)/float64(len(want)))
	pairs := overlap(pairCounts(want), pairCounts(got))
	s.set(critOrder, float64(pairs)/float64(len(want)-1))
	if len(got) > 0 {
		s.precision = float64(same) / float64(len(got))
	}
}

// brokenWeight makes one broken character in a hundred cost the whole criterion.
const brokenWeight = 100

// scoreClean looks for characters no document shows: the replacement
// character, control codes and private-use codes.
func scoreClean(s *scorecard, md string) {
	all, broken := 0, 0
	for _, r := range md {
		all++
		if r == unicode.ReplacementChar || unicode.Is(unicode.Co, r) ||
			(unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r') {
			broken++
		}
	}
	if all > 0 {
		s.set(critClean, max(0, 1-brokenWeight*float64(broken)/float64(all)))
	}
}

func counts(rs []rune) map[[2]rune]int {
	m := make(map[[2]rune]int)
	for _, r := range rs {
		m[[2]rune{r}]++
	}
	return m
}

func pairCounts(rs []rune) map[[2]rune]int {
	m := make(map[[2]rune]int)
	for i := 1; i < len(rs); i++ {
		m[[2]rune{rs[i-1], rs[i]}]++
	}
	return m
}

func overlap(a, b map[[2]rune]int) int {
	n := 0
	for k, v := range a {
		n += min(v, b[k])
	}
	return n
}

// comparable drops spacing, punctuation and letter case, which converters are
// free to change.
func comparable(s string, lettersOnly bool) []rune {
	var out []rune
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E { // full-width ASCII
			r -= 0xFEE0
		}
		if unicode.IsLetter(r) || (!lettersOnly && unicode.IsDigit(r)) {
			out = append(out, unicode.ToLower(r))
		}
	}
	return out
}

// visibleText removes the Markdown that a reader does not see.
func visibleText(md string) string {
	md = cutBetween(md, "<!--", "-->")
	var b strings.Builder
	for i := 0; i < len(md); {
		if strings.HasPrefix(md[i:], "![") || md[i] == '[' {
			if l, ok := parseLink(md[i:]); ok {
				if !l.image {
					b.WriteString(visibleText(l.label))
				}
				i += l.size
				continue
			}
		}
		b.WriteByte(md[i])
		i++
	}
	text := b.String()
	for _, tag := range []string{"<br>", "<br/>", "<u>", "</u>", "<sup>", "</sup>", "<sub>", "</sub>"} {
		text = strings.ReplaceAll(text, tag, " ")
	}
	return html.UnescapeString(text)
}

func cutBetween(s, open, end string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, open)
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			break
		}
		b.WriteString(s[:i])
		s = s[i+j+len(end):]
	}
	b.WriteString(s)
	return b.String()
}

type link struct {
	image  bool
	label  string
	target string
	size   int // bytes of Markdown
}

// parseLink reads an inline link at the start of s by the CommonMark rules: a
// bare target holds no space and only balanced parentheses, and one in angle
// brackets holds no line break.
func parseLink(s string) (link, bool) {
	var l link
	i := 0
	if strings.HasPrefix(s, "!") {
		l.image, i = true, 1
	}
	if i >= len(s) || s[i] != '[' {
		return l, false
	}
	depth, start := 0, i+1
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
		case '\n':
			if strings.HasPrefix(s[i:], "\n\n") {
				return l, false
			}
		}
		if depth == 0 {
			break
		}
	}
	if i+1 >= len(s) || s[i+1] != '(' {
		return l, false
	}
	l.label = s[start:i]
	i += 2
	if i < len(s) && s[i] == '<' {
		end := strings.IndexAny(s[i:], ">\n")
		if end < 0 || s[i+end] != '>' {
			return l, false
		}
		l.target, i = s[i+1:i+end], i+end+1
	} else {
		begin, parens := i, 0
		for ; i < len(s) && s[i] > ' '; i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if s[i] == '(' {
				parens++
			}
			if s[i] == ')' {
				if parens == 0 {
					break
				}
				parens--
			}
		}
		if parens != 0 {
			return l, false
		}
		l.target = s[begin:i]
	}
	// An optional title may follow the target.
	rest := strings.TrimLeft(s[i:], " ")
	if strings.HasPrefix(rest, `"`) {
		end := strings.Index(rest[1:], `"`)
		if end < 0 {
			return l, false
		}
		rest = rest[end+2:]
	}
	if !strings.HasPrefix(rest, ")") {
		return l, false
	}
	l.size = len(s) - len(rest) + 1
	return l, true
}

// scoreLinks checks that every image link parses and, for a local target, that
// exists reports the file.
func scoreLinks(s *scorecard, md string, exists func(string) bool) {
	all, good := 0, 0
	for i := 0; i < len(md); i++ {
		if !strings.HasPrefix(md[i:], "![") || (i > 0 && md[i-1] == '\\') {
			continue
		}
		l, ok := parseLink(md[i:])
		if !ok && !strings.Contains(firstLine(md[i:]), "](") {
			continue // text that only looks like an image
		}
		all++
		if ok && (remote(l.target) || exists(unescapeTarget(l.target))) {
			good++
		}
	}
	if all > 0 {
		s.set(critLink, float64(good)/float64(all))
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func remote(target string) bool {
	return strings.Contains(target, "://") || strings.HasPrefix(target, "data:") || strings.HasPrefix(target, "cid:")
}

func unescapeTarget(t string) string {
	var b strings.Builder
	for i := 0; i < len(t); i++ {
		if t[i] == '\\' && i+1 < len(t) && strings.IndexByte(`\()<>[]`, t[i+1]) >= 0 {
			i++
		} else if t[i] == '%' && i+2 < len(t) {
			hi, lo := strings.IndexByte(hexDigits, lower(t[i+1])), strings.IndexByte(hexDigits, lower(t[i+2]))
			if hi >= 0 && lo >= 0 {
				b.WriteByte(byte(hi<<4 | lo))
				i += 2
				continue
			}
		}
		b.WriteByte(t[i])
	}
	return filepath.FromSlash(b.String())
}

const hexDigits = "0123456789abcdef"

func lower(c byte) byte {
	if c >= 'A' && c <= 'F' {
		return c + 'a' - 'A'
	}
	return c
}

// scoreTables gives the share of GFM tables whose rows all have as many cells
// as the delimiter row. A renderer drops the cells beyond it.
func scoreTables(s *scorecard, md string) {
	lines := strings.Split(md, "\n")
	all, good := 0, 0
	fence := false
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			fence = !fence
		}
		if fence || i == 0 || !isDelimiter(lines[i]) || !strings.HasPrefix(strings.TrimSpace(lines[i-1]), "|") {
			continue
		}
		cols, ok := cells(lines[i]), true
		if cells(lines[i-1]) != cols {
			ok = false
		}
		for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "|") {
			i++
			if cells(lines[i]) != cols {
				ok = false
			}
		}
		all++
		if ok {
			good++
		}
	}
	if all > 0 {
		s.set(critTable, float64(good)/float64(all))
	}
}

func isDelimiter(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "|") && strings.Contains(line, "-") && strings.Trim(line, "|-: ") == ""
}

func cells(line string) int {
	line = strings.TrimSpace(line)
	n := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' {
			i++
		} else if line[i] == '|' {
			n++
		}
	}
	if !strings.HasSuffix(line, "|") || strings.HasSuffix(line, `\|`) {
		n++
	}
	return n - 1
}
