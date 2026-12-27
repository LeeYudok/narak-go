package docir

import (
	"strconv"
	"strings"
)

// numberGlyphs holds the numbering formats that count through a fixed list of
// characters. A number past the end of its list is written in digits.
var numberGlyphs = map[string]string{
	"circled_digit":           "①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯⑰⑱⑲⑳",
	"latin_capital":           "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	"latin_small":             "abcdefghijklmnopqrstuvwxyz",
	"circled_latin_capital":   "ⒶⒷⒸⒹⒺⒻⒼⒽⒾⒿⓀⓁⓂⓃⓄⓅⓆⓇⓈⓉⓊⓋⓌⓍⓎⓏ",
	"circled_latin_small":     "ⓐⓑⓒⓓⓔⓕⓖⓗⓘⓙⓚⓛⓜⓝⓞⓟⓠⓡⓢⓣⓤⓥⓦⓧⓨⓩ",
	"hangul_syllable":         "가나다라마바사아자차카타파하",
	"circled_hangul_syllable": "㉮㉯㉰㉱㉲㉳㉴㉵㉶㉷㉸㉹㉺㉻",
	"hangul_jamo":             "ㄱㄴㄷㄹㅁㅂㅅㅇㅈㅊㅋㅌㅍㅎ",
	"circled_hangul_jamo":     "㉠㉡㉢㉣㉤㉥㉦㉧㉨㉩㉪㉫㉬㉭",
	"circled_ideograph":       "㊀㊁㊂㊃㊄㊅㊆㊇㊈㊉",
	"decagon_circle":          "갑을병정무기경신임계",
	"decagon_circle_hanja":    "甲乙丙丁戊己庚辛壬癸",
}

// FormatNumber writes n in a numbering format such as "digit" or
// "hangul_syllable", the names NumberingLevel.NumFormat uses. An unknown
// format, or a number the format cannot express, is written in digits.
func FormatNumber(format string, n int) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	switch format {
	case "roman_capital":
		return romanNumber(n)
	case "roman_small":
		return strings.ToLower(romanNumber(n))
	case "hangul_phonetic":
		return positionalNumber(n, "일이삼사오육칠팔구", "십백천")
	case "ideograph":
		return positionalNumber(n, "一二三四五六七八九", "十百千")
	case "hangul_syllable":
		// 하 다음은 거, 너, 더 … 로 모음을 바꿔 이어진다.
		if n > 14 && n <= 14*len(syllableVowels) {
			first := []rune(numberGlyphs[format])[(n-1)%14]
			return string(first + rune(syllableVowels[(n-1)/14]*28))
		}
	}
	if glyphs := []rune(numberGlyphs[format]); n <= len(glyphs) {
		return string(glyphs[n-1])
	}
	return strconv.Itoa(n)
}

// syllableVowels are the Unicode vowel offsets from ㅏ of 가, 거, 고, 구, 그, 기.
var syllableVowels = [...]int{0, 4, 8, 13, 18, 20}

func romanNumber(n int) string {
	if n >= 4000 {
		return strconv.Itoa(n)
	}
	values := [...]int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	names := [...]string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range values {
		for ; n >= v; n -= v {
			b.WriteString(names[i])
		}
	}
	return b.String()
}

// positionalNumber writes n below 10000 the way Korean reads it: 21 is 이십일.
func positionalNumber(n int, digits, units string) string {
	if n >= 10000 {
		return strconv.Itoa(n)
	}
	d, u := []rune(digits), []rune(units)
	var b strings.Builder
	for place, unit := 1000, 2; place >= 1; place, unit = place/10, unit-1 {
		k := n / place % 10
		if k == 0 {
			continue
		}
		if k > 1 || unit < 0 {
			b.WriteRune(d[k-1])
		}
		if unit >= 0 {
			b.WriteRune(u[unit])
		}
	}
	return b.String()
}

const maxNumberingLevels = 10

// ListCounter works out the marker a word processor draws in front of a
// numbered, outline or bulleted paragraph. Call Marker once for every
// paragraph in document order.
type ListCounter struct {
	numberings []NumberingDef
	bullets    []BulletDef
	current    int
	counts     [maxNumberingLevels]int
	saved      map[int][maxNumberingLevels]int
}

// NewListCounter returns a counter over a document's 1-based definitions.
func NewListCounter(numberings []NumberingDef, bullets []BulletDef) *ListCounter {
	return &ListCounter{numberings: numberings, bullets: bullets, saved: map[int][maxNumberingLevels]int{}}
}

// Marker returns the marker of a paragraph, or "" when it has none. headType,
// headID and level are the ParaStyle fields; outlineID is the numbering the
// section uses for outline paragraphs that name none.
func (c *ListCounter) Marker(headType string, headID, level, outlineID int) string {
	switch headType {
	case "bullet":
		if headID < 1 || headID > len(c.bullets) {
			return ""
		}
		return bulletMarker(c.bullets[headID-1].Char)
	case "outline":
		if headID == 0 {
			headID = outlineID
		}
	case "number":
	default:
		return ""
	}
	if headID < 1 || headID > len(c.numberings) || level < 0 {
		return ""
	}
	def := c.numberings[headID-1]
	if level >= len(def.Levels) || level >= maxNumberingLevels {
		return ""
	}
	c.advance(headID, level)
	return c.expand(def, level)
}

// advance counts one paragraph at level of numbering id.
func (c *ListCounter) advance(id, level int) {
	if c.current != id {
		c.saved[c.current] = c.counts
		if counts, ok := c.saved[id]; ok {
			c.counts = counts
		} else {
			// A numbering seen for the first time keeps the levels above it.
			clear(c.counts[level:])
		}
		c.current = id
	}
	c.counts[level]++
	clear(c.counts[level+1:])
}

// expand fills a template such as "^1.^2)": ^1 to ^9 and ^: stand for the
// number of that level, ^n and ^N for the path down to this level.
func (c *ListCounter) expand(def NumberingDef, level int) string {
	number := func(i int) string {
		if i >= len(def.Levels) || i >= maxNumberingLevels {
			return ""
		}
		return FormatNumber(def.Levels[i].NumFormat, max(1, def.Levels[i].Start)+max(0, c.counts[i]-1))
	}
	var b strings.Builder
	coded := false
	for _, r := range def.Levels[level].Format {
		switch {
		case !coded && r == '^':
			coded = true
			continue
		case coded && r >= '1' && r <= ':':
			b.WriteString(number(int(r - '1')))
		case coded && (r == 'n' || r == 'N'):
			for i := range level + 1 {
				if i > 0 {
					b.WriteByte('.')
				}
				b.WriteString(number(i))
			}
			if r == 'N' {
				b.WriteByte('.')
			}
		default:
			b.WriteRune(r)
		}
		coded = false
	}
	return strings.TrimSpace(b.String())
}

// bulletMarker replaces symbol-font characters, which are private-use code
// points without the font, by the Unicode character they look like.
func bulletMarker(char string) string {
	var b strings.Builder
	for _, r := range char {
		if s, ok := SymbolRune(r); ok {
			r = s
		} else if IsPrivateUse(r) {
			r = '•'
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// IsPrivateUse reports whether r is a private-use code point.
func IsPrivateUse(r rune) bool {
	return r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 && r <= 0x10FFFD
}

// wingdings maps the low byte of a Wingdings private-use character.
var wingdings = map[rune]rune{
	0x6C: '●', 0x6E: '■', 0x6F: '□', 0x70: '□', 0x71: '□', 0x72: '□', 0x74: '◆', 0x75: '◆',
	0x76: '❖', 0x77: '◆', 0x9E: '·', 0x9F: '•', 0xA0: '·', 0xA1: '○', 0xA2: '○', 0xA3: '○',
	0xA4: '◉', 0xA5: '◎', 0xA7: '▪', 0xA8: '□', 0xD8: '➢', 0xE0: '→', 0xE8: '➔', 0xF0: '⇨',
	0xFC: '✓', 0xFE: '☑', 0xB7: '•',
}

// SymbolRune returns the Unicode character for a symbol that Hancom fonts and
// Wingdings keep in the private-use area. ok is false for any other rune.
func SymbolRune(r rune) (rune, bool) {
	switch {
	case r >= 0xF081 && r <= 0xF08A: // circled 1 to 10
		return '①' + r - 0xF081, true
	case r >= 0xF08C && r <= 0xF095: // negative circled 1 to 10
		return '❶' + r - 0xF08C, true
	case r >= 0xF020 && r <= 0xF0FF:
		s, ok := wingdings[r-0xF000]
		return s, ok
	case r >= 0xF02B1 && r <= 0xF02C4: // boxed 1 to 20
		return '①' + r - 0xF02B1, true
	}
	s, ok := hancomSymbols[r]
	return s, ok
}

// hancomSymbols maps glyphs Hancom fonts keep in the supplementary private-use
// planes to the characters they draw.
var hancomSymbols = map[rune]rune{
	0xF02EC: '◇', 0xF02EF: '·', 0xF02FB: '▸', 0xF02FC: '►', 0xF031C: '■', 0xF03C5: '□', 0xF03DA: '□',
	0xF0806: '┌', 0xF0807: '┬', 0xF0808: '┐', 0xF080C: '└', 0xF080E: '┘', 0xF080F: '─', 0xF0810: '│', 0xF081A: '─',
	0xF0854: '『', 0xF0855: '』',
}

// ReadableSymbols replaces the private-use glyphs SymbolRune knows and keeps
// every other character.
func ReadableSymbols(s string) string {
	return strings.Map(func(r rune) rune {
		if known, ok := SymbolRune(r); ok {
			return known
		}
		return r
	}, s)
}
