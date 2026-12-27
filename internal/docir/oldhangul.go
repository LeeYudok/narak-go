package docir

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"narak/internal/xlsx/model"
)

// hanyangJamo holds the conjoining jamo of the old Hangul syllables that
// Hancom fonts keep at U+E0BC to U+F8F7 (한양 PUA): one line per code point
// with three UTF-16 units in hex, 0000 where there is none. It is the table of
// the KTUG HanyangPuaTableProject, which its authors placed in the public
// domain; testdata/hypua2jamocomposed.txt is the original.
//
//go:embed hanyang_pua.txt
var hanyangJamo string

const (
	hanyangFirst = 0xE0BC
	hanyangLast  = 0xF8F7
	hanyangUnit  = 4                 // hex digits of a UTF-16 unit
	hanyangEntry = 3*hanyangUnit + 1 // units of a line and its line feed
)

// oldHangul returns the conjoining jamo for a 한양 PUA code point, or "" when
// r is not one.
func oldHangul(r rune) string {
	at := int(r-hanyangFirst) * hanyangEntry
	if r < hanyangFirst || r > hanyangLast || at+hanyangEntry > len(hanyangJamo) {
		return ""
	}
	var jamo []rune
	for i := at; i < at+hanyangEntry-1; i += hanyangUnit {
		unit, err := strconv.ParseUint(hanyangJamo[i:i+hanyangUnit], 16, 16)
		if err == nil && unit != 0 {
			jamo = append(jamo, rune(unit))
		}
	}
	return string(jamo)
}

// ReadableText replaces the private-use characters of Korean documents by the
// Unicode text they draw: symbols by the matching character and old Hangul
// syllables by conjoining jamo. Private-use characters it does not know draw
// nothing without the original font, so they are left out; the second result
// counts them.
func ReadableText(s string) (string, int) {
	if strings.IndexFunc(s, IsPrivateUse) < 0 {
		return s, 0
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	dropped := 0
	for _, r := range s {
		if !IsPrivateUse(r) {
			b.WriteRune(r)
		} else if symbol, ok := SymbolRune(r); ok {
			b.WriteRune(symbol)
		} else if jamo := oldHangul(r); jamo != "" {
			b.WriteString(jamo)
		} else {
			dropped++
		}
	}
	return b.String(), dropped
}

// ReadableSheet applies ReadableText to every cell of sh and returns how many
// characters it left out.
func ReadableSheet(sh *model.Sheet) int {
	dropped := 0
	for _, row := range sh.Rows {
		for i := range row {
			text, n := ReadableText(row[i].Text)
			row[i].Text = text
			dropped += n
		}
	}
	return dropped
}

// UnreadableWarning is the warning for n characters of a format that
// ReadableText left out, or "" when there is none.
func UnreadableWarning(format string, n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%s: left out %d private-use characters that have no Unicode equivalent", format, n)
}
