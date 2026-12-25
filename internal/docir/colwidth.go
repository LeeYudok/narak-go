package docir

import (
	"strings"
	"unicode"
)

// Column sizing for tables whose cells carry no width (tables from Markdown,
// CSV, sheets). Hancom keeps the widths we write, so equal columns leave a
// "1" column as wide as a column of sentences.
const (
	halfCharWidth = 500  // HWPUNIT of a half-width character at the 10pt body size
	cellPadding   = 1020 // cellMargin left + right
	cellSlack     = 400  // keeps the longest line from wrapping on rounding
	minColWidth   = 3000 // a two-letter Hangul header plus margins
)

// DisplayWidth counts s in half-width units: Hangul, CJK and full-width
// characters take two, the rest one. A multi-line string counts its
// longest line.
func DisplayWidth(s string) int {
	longest := 0
	for line := range strings.SplitSeq(s, "\n") {
		n := 0
		for _, r := range line {
			if IsWideRune(r) {
				n += 2
			} else {
				n++
			}
		}
		if n > longest {
			longest = n
		}
	}
	return longest
}

// IsWideRune reports whether r occupies two half-width units.
func IsWideRune(r rune) bool {
	return unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
		(r >= 0xFF01 && r <= 0xFF60) || (r >= 0x3000 && r <= 0x303F)
}

func cellText(c Cell) string {
	if len(c.Paragraphs) == 0 {
		return c.Text
	}
	texts := make([]string, len(c.Paragraphs))
	for i, p := range c.Paragraphs {
		texts[i] = p.Text
	}
	return strings.Join(texts, "\n")
}

// AutoColumnWidths splits total among t's columns by content. Each column
// wants the width of its longest single-column cell. Columns that want no
// more than an even share of what is left get what they want; the rest
// share the remainder in proportion to what they want. When everything
// fits, all columns grow in proportion. The widths sum to total.
func AutoColumnWidths(t *Table, total int) []int {
	n := t.Cols
	if n <= 0 {
		return nil
	}
	want := make([]int, n)
	for i := range want {
		want[i] = minColWidth
	}
	for _, c := range t.Cells {
		if c.Col < 0 || c.Col >= n || c.ColSpan > 1 {
			continue
		}
		if w := DisplayWidth(cellText(c))*halfCharWidth + cellPadding + cellSlack; w > want[c.Col] {
			want[c.Col] = w
		}
	}

	widths := make([]int, n)
	sum := 0
	for _, w := range want {
		sum += w
	}
	if sum <= total {
		for i, w := range want {
			widths[i] = w * total / sum
		}
		return fixSum(widths, total)
	}

	fixed := make([]bool, n)
	left, open := total, n
	for changed := true; changed && open > 0; {
		changed = false
		share := left / open
		for i, w := range want {
			if !fixed[i] && w <= share {
				widths[i], fixed[i] = w, true
				left -= w
				open--
				changed = true
			}
		}
	}
	openSum := 0
	for i, w := range want {
		if !fixed[i] {
			openSum += w
		}
	}
	for i, w := range want {
		if !fixed[i] && openSum > 0 {
			widths[i] = w * left / openSum
		}
	}
	return fixSum(widths, total)
}

func fixSum(widths []int, total int) []int {
	sum, widest := 0, 0
	for i, w := range widths {
		sum += w
		if w > widths[widest] {
			widest = i
		}
	}
	widths[widest] += total - sum
	return widths
}
