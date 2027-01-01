package textenc

import (
	"strings"
	"unicode/utf8"
)

// symbolTable gives the Unicode characters for the codes 0x20 to 0x7E and 0xA0
// to 0xFE of the Symbol font. A space marks codes that are left out.
var symbolTable = [2][]rune{
	[]rune(" !∀#∃%&∋()∗+,−./0123456789:;<=>?≅ΑΒΧΔΕΦΓΗΙϑΚΛΜΝΟΠΘΡΣΤΥςΩΞΨΖ[∴]⊥_ αβχδεφγηιϕκλμνοπθρστυϖωξψζ{|}∼"),
	[]rune("€ϒ′≤⁄∞ƒ♣♦♥♠↔←↑→↓°±″≥×∝∂•÷≠≡≈… —↵ℵℑℜ℘⊗⊕∅∩∪⊃⊇⊄⊂⊆∈∉∠∇®©™∏√⋅¬∧∨⇔⇐⇑⇒⇓◊〈®©™∑⎛⎜⎝⎡⎢⎣⎧⎨⎩⎪ 〉∫⌠⎮⌡⎞⎟⎠⎤⎥⎦⎫⎬⎭"),
}

// SymbolRune turns the private-use code that Office writes for a character of
// the Symbol or Wingdings font (U+F020 to U+F0FF) into a real character. The
// two fonts share the codes, so the bullets that lists take from Wingdings
// win over rarer Symbol characters. Private-use codes without a known
// character give U+FFFD, so that the loss shows. Other characters come back unchanged.
func SymbolRune(r rune) rune {
	if r < 0xE000 || r > 0xF8FF {
		return r
	}
	switch r {
	case 0xF06C + 0x33, 0xF0A8: // Wingdings 0x9F and 0xA8
		return '•'
	case 0xF0A7:
		return '▪'
	case 0xF0D8:
		return '➢'
	case 0xF0FC:
		return '✓'
	case 0xF020:
		return ' '
	}
	code := r - 0xF000
	var c rune
	switch {
	case code >= 0x20 && int(code-0x20) < len(symbolTable[0]):
		c = symbolTable[0][code-0x20]
	case code >= 0xA0 && int(code-0xA0) < len(symbolTable[1]):
		c = symbolTable[1][code-0xA0]
	}
	if c == ' ' || c == 0 {
		return utf8.RuneError
	}
	return c
}

// ReplaceSymbols applies SymbolRune to a string.
func ReplaceSymbols(s string) string { return strings.Map(SymbolRune, s) }
