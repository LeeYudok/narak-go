// Package verify compares narak's Markdown extraction against the original
// Hangul (HWP) document text obtained via the Hangeul COM clipboard workaround.
//
// The Hangul COM clipboard text (DRMON 우회) lists table cell values and body
// text as whitespace-separated tokens. narak's Markdown output carries the
// same values inside table cells (with `|` separators) and body paragraphs.
// Compare normalizes both sides and asserts that every non-trivial token of
// the Hangul original appears in the narak Markdown.
package verify

import (
	"fmt"
	"strings"
)

// Result holds the outcome of a coverage comparison.
type Result struct {
	OK      bool
	Missing []string
	Err     string
}

// Compare checks that every meaningful token of the Hangul original text
// appears within narak's Markdown output. md is the set of Markdown lines;
// hangle is the Hangul clipboard original.
func Compare(md []string, hangle string) Result {
	mdCompact := compact(strings.Join(md, "\n"))

	var missing []string
	for _, tok := range tokens(hangle) {
		// Skip short/trivially-splittable tokens that carry no signal.
		if len(tok) < 2 {
			continue
		}
		if !strings.Contains(mdCompact, tok) {
			missing = append(missing, tok)
		}
	}

	res := Result{
		OK:      len(missing) == 0,
		Missing: missing,
	}
	if len(missing) > 0 {
		res.Err = fmt.Sprintf("누락 토큰 %d개: %s", len(missing), strings.Join(missing, ", "))
	}
	return res
}

// isNoise reports whether r is invisible padding noise Hangul uses for
// cell-width alignment: BMP private-use (U+E000–U+F8FF) and the multi-plane
// private-use / tag blocks (plane 14/15/16). These chars appear in the
// clipboard text but never in narak Markdown, so they must not cause a
// false missing token.
func isNoise(r rune) bool {
	switch {
	case r >= 0xE000 && r <= 0xF8FF: // BMP private use
		return true
	case r >= 0xE0000 && r <= 0xEFFFF: // plane-14 tag block
		return true
	case r >= 0xF0000 && r <= 0xFFFFF: // plane-15 private use
		return true
	case r >= 0x100000 && r <= 0x10FFFF: // plane-16 private use
		return true
	}
	return false
}

// compact removes whitespace and invisible padding noise (BOM, tab, private
// use / tag chars) from s.
func compact(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\uFEFF':
			continue
		case isNoise(r):
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// tokens splits s on whitespace. Invisible padding noise (BOM, private use / tag)
// is replaced with a space first so those chars separate tokens instead of
// gluing real words together.
func tokens(s string) []string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r', '\uFEFF', '\u2028', '\u2029':
			b.WriteByte(' ')
		default:
			if isNoise(r) {
				b.WriteByte(' ')
			} else {
				b.WriteRune(r)
			}
		}
	}
	return strings.Fields(b.String())
}
