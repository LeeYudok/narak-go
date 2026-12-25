package hwp3

import "narak/internal/textenc"

// HWP 3.0 stores text as 16-bit "hchar" codes. Codes below 0x80 are ASCII,
// codes with the top bit set are 상용조합형 (Johab) Hangul, jamo, symbols and
// hanja, and the 0x0080..0x7FFF range holds Hancom's own symbol and hanja
// codes. The Johab symbol and hanja area and the Hancom KS rows map onto KS X
// 1001 by arithmetic, so the only table needed is the EUC-KR one textenc
// already carries.

// Johab index tables: a 5-bit field value to its position in the Unicode
// Hangul syllable formula, or -1 for fill and unused values.
var (
	johabCho = [32]int8{
		-1, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13,
		14, 15, 16, 17, 18, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	}
	johabJung = [32]int8{
		-1, -1, -1, 0, 1, 2, 3, 4, -1, -1, 5, 6, 7, 8, 9, 10,
		-1, -1, 11, 12, 13, 14, 15, 16, -1, -1, 17, 18, 19, 20, -1, -1,
	}
	johabJong = [32]int8{
		-1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14,
		15, 16, -1, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, -1, -1,
	}
	// compatCho is the Hangul Compatibility Jamo for each initial consonant.
	compatCho = [19]rune{
		'ㄱ', 'ㄲ', 'ㄴ', 'ㄷ', 'ㄸ', 'ㄹ', 'ㅁ', 'ㅂ', 'ㅃ', 'ㅅ',
		'ㅆ', 'ㅇ', 'ㅈ', 'ㅉ', 'ㅊ', 'ㅋ', 'ㅌ', 'ㅍ', 'ㅎ',
	}
	// compatJong is the Hangul Compatibility Jamo for each final consonant
	// (index 0 is "no final").
	compatJong = [28]rune{
		0, 'ㄱ', 'ㄲ', 'ㄳ', 'ㄴ', 'ㄵ', 'ㄶ', 'ㄷ', 'ㄹ', 'ㄺ',
		'ㄻ', 'ㄼ', 'ㄽ', 'ㄾ', 'ㄿ', 'ㅀ', 'ㅁ', 'ㅂ', 'ㅄ', 'ㅅ',
		'ㅆ', 'ㅇ', 'ㅈ', 'ㅊ', 'ㅋ', 'ㅌ', 'ㅍ', 'ㅎ',
	}
)

const (
	johabFillCho  = 1  // 초성 채움
	johabFillJung = 2  // 중성 채움
	johabFillJong = 1  // 종성 채움
	johabAraea    = 30 // 중성 field value of 아래아 (ㆍ), outside modern Hangul
)

// appendHChar appends the text of one hchar code to out. Codes with no known
// mapping are dropped, as Hancom's own viewers do not show them either.
func appendHChar(out []rune, ch uint16) []rune {
	if lead, ok := araeaJamo(ch); ok {
		return append(out, lead...)
	}
	if r, ok := decodeHChar(ch); ok {
		return append(out, r)
	}
	return out
}

// araeaJamo decodes an old-Hangul syllable with the vowel 아래아 into its
// conjoining jamo sequence (initial, U+119E, final), which Unicode has no
// precomposed syllable for.
func araeaJamo(ch uint16) ([]rune, bool) {
	if ch < 0x8000 || (ch>>5)&0x1F != johabAraea {
		return nil, false
	}
	choField := (ch >> 10) & 0x1F
	cho := johabCho[choField]
	jong := johabJong[ch&0x1F]
	if jong < 0 || (cho < 0 && choField != johabFillCho) {
		return nil, false
	}
	out := make([]rune, 0, 3)
	if cho >= 0 {
		out = append(out, 0x1100+rune(cho))
	}
	out = append(out, 0x119E)
	if jong > 0 {
		out = append(out, 0x11A7+rune(jong))
	}
	return out, true
}

// decodeHChar maps one hchar code to a rune.
func decodeHChar(ch uint16) (rune, bool) {
	switch {
	case ch < 0x80:
		return rune(ch), true
	case ch >= 0x8000:
		return decodeJohab(ch)
	default:
		return decodeHancomCode(ch)
	}
}

// decodeJohab maps a Johab code (top bit set) to a syllable, a compatibility
// jamo, or a KS X 1001 symbol or hanja.
func decodeJohab(ch uint16) (rune, bool) {
	choField, jungField, jongField := (ch>>10)&0x1F, (ch>>5)&0x1F, ch&0x1F
	cho, jung, jong := johabCho[choField], johabJung[jungField], johabJong[jongField]
	if cho >= 0 && jung >= 0 && jong >= 0 {
		return 0xAC00 + rune(cho)*21*28 + rune(jung)*28 + rune(jong), true
	}
	if lead := ch >> 8; lead >= 0xD8 {
		return johabKSX1001(byte(lead), byte(ch))
	}
	// A lone jamo: every other field holds its fill value.
	switch {
	case choField == johabFillCho && jungField == johabFillJung && jongField == johabFillJong:
		return '　', true
	case choField == johabFillCho && jungField == johabFillJung && jong > 0:
		return compatJong[jong], true
	case choField == johabFillCho && jongField == johabFillJong && jung >= 0:
		return 0x314F + rune(jung), true
	case jungField == johabFillJung && jongField == johabFillJong && cho >= 0:
		return compatCho[cho], true
	default:
		return 0, false
	}
}

// ksJamoRow is the KS X 1001 row of Hangul compatibility jamo; its first
// ksModernJamo cells are the modern jamo.
const (
	ksJamoRow    = 0x24
	ksModernJamo = 51
)

// johabKSX1001 maps the Johab symbol (lead 0xD9..0xDE) and hanja (lead
// 0xE0..0xF9) area onto KS X 1001: each lead byte covers two KS rows of 94
// cells, with trail bytes 0x31..0x7E and 0x91..0xFE.
func johabKSX1001(lead, trail byte) (rune, bool) {
	var row int
	switch {
	case lead >= 0xD9 && lead <= 0xDE:
		row = 0x21 + 2*int(lead-0xD9)
	case lead >= 0xE0 && lead <= 0xF9:
		row = 0x4A + 2*int(lead-0xE0)
	default:
		return 0, false
	}
	var idx int
	switch {
	case trail >= 0x31 && trail <= 0x7E:
		idx = int(trail) - 0x31
	case trail >= 0x91 && trail <= 0xFE:
		idx = int(trail) - 0x91 + 78
	default:
		return 0, false
	}
	if idx >= 94 {
		row++
		idx -= 94
	}
	if row == ksJamoRow && idx < ksModernJamo {
		return 0, false // Johab encodes these jamo in the Hangul area instead
	}
	return textenc.DecodeEUCKRPair(byte(row|0x80), byte((0x21+idx)|0x80))
}

// ksc5601 decodes a KS X 1001 row and cell given as EUC-KR bytes, with the
// two glyph substitutions Hancom applies.
func ksc5601(row, cell int) (rune, bool) {
	if row < 0xA1 || row > 0xFE || cell < 0xA1 || cell > 0xFE {
		return 0, false
	}
	r, ok := textenc.DecodeEUCKRPair(byte(row), byte(cell))
	if !ok {
		return 0, false
	}
	switch r {
	case '∼':
		return '～', true
	case '⊙':
		return '◉', true
	default:
		return r, true
	}
}

// decodeHancomCode maps the Hancom-private 0x0080..0x7FFF range: individual
// codes measured against Hancom's own conversions, the 괘선 (box drawing)
// block, and the KS symbol and hanja rows laid out at 0x3401 and 0x4000.
func decodeHancomCode(ch uint16) (rune, bool) {
	switch {
	case ch >= 0x00A0 && ch <= 0x00FF:
		return rune(ch), true
	case ch >= 0x3590 && ch <= 0x3599:
		return 0x2160 + rune(ch-0x3590), true
	case ch >= 0x36E7 && ch <= 0x36F0:
		return 0x2460 + rune(ch-0x36E7), true
	case ch >= 0x37C0 && ch <= 0x37C5:
		return 0xF03EF + rune(ch-0x37C0), true
	}
	if r, ok := hancomSymbol(ch); ok {
		return r, true
	}
	if ch >= 0x3013 && ch <= 0x305F {
		return lineChar(int(ch - 0x3013)), true
	}
	if ch >= 0x3401 && ch < 0x4000 {
		idx := int(ch - 0x3401)
		row := 0xA1 + idx/96
		if row > 0xAC {
			return 0, false
		}
		return ksc5601(row, 0xA1+idx%96)
	}
	if ch >= 0x4000 {
		idx := int(ch - 0x4000)
		row := 0xCA + idx/94
		if row > 0xFD {
			return 0, false
		}
		return ksc5601(row, 0xA1+idx%94)
	}
	return 0, false
}

// lineChar maps the 77 HWP 3.0 괘선 codes (0x3013..0x305F) to the Hancom
// private-use characters Hancom's own HWP 3.0 converter writes for them.
func lineChar(idx int) rune {
	switch {
	case idx < 22:
		return 0xF0806 + rune(idx)
	case idx < 31:
		return 0xF0308 + rune(idx-22)
	default:
		return 0xF081C + rune(idx-31)
	}
}

// hancomSymbol holds the individually mapped Hancom codes. They take
// precedence over the 괘선 block and the KS row rules.
func hancomSymbol(ch uint16) (rune, bool) {
	switch ch {
	case 0x0081:
		return '“', true
	case 0x0082:
		return '”', true
	case 0x0083:
		return '‘', true
	case 0x0084:
		return '’', true
	case 0x0480:
		return 'ː', true
	case 0x048A:
		return '˚', true
	case 0x1F2E:
		return 'の', true
	case 0x2010, 0x2013, 0x2014, 0x2015, 0x2022, 0x203B, 0x2103, 0x2113,
		0x2190, 0x2191, 0x2192, 0x2193, 0x21B3, 0x2219, 0x2223, 0x223C, 0x22C5:
		return rune(ch), true
	case 0x2024:
		return '・', true
	case 0x2051:
		return '±', true
	case 0x2053:
		return '×', true
	case 0x2058:
		return '△', true
	case 0x205A:
		return '○', true
	case 0x25F5:
		return '\U000F0099', true
	case 0x2BCE:
		return '\U000F012B', true
	case 0x2C21, 0x2C22, 0x2C23, 0x2C24, 0x2C25, 0x2C26:
		return 0x24D0 + rune(ch-0x2C21), true
	case 0x2C40, 0x2C41, 0x2C42:
		return 0x3260 + rune(ch-0x2C40), true
	case 0x2E00:
		return '\U000F0288', true
	case 0x2E01, 0x2E02, 0x2E03, 0x2E04, 0x2E05, 0x2E06, 0x2E07:
		return 0x2460 + rune(ch-0x2E01), true
	case 0x2E0A, 0x2E0B:
		return 0xF0289 + rune(ch-0x2E0A), true
	case 0x2E0D, 0x2E0E, 0x2E0F, 0x2E10, 0x2E11, 0x2E12:
		return 0xF028C + rune(ch-0x2E0D), true
	case 0x2F00:
		return '□', true
	case 0x2F06:
		return '■', true
	case 0x2F08:
		return '▪', true
	case 0x2F11, 0x2F14:
		return '◦', true
	case 0x2F17:
		return '•', true
	case 0x2F66:
		return '▶', true
	case 0x2F67:
		return '▸', true
	case 0x301B:
		return '\U000F080E', true
	case 0x301C:
		return '\U000F080F', true
	case 0x301D:
		return '\U000F0810', true
	case 0x301E:
		return '\U000F0811', true
	case 0x3013, 0x3014, 0x3015:
		return 0xF0806 + rune(ch-0x3013), true
	case 0x3019:
		return '\U000F080C', true
	case 0x3024:
		return '\U000F0817', true
	case 0x3027:
		return '\U000F081A', true
	case 0x303D:
		return '\U000F0827', true
	case 0x3048:
		return '\U000F0832', true
	case 0x3062:
		return '“', true
	case 0x3063:
		return '”', true
	case 0x3066, 0x3151, 0x3157:
		return '‧', true
	case 0x3067:
		return '‘', true
	case 0x3068:
		return '’', true
	case 0x309B:
		return '｢', true
	case 0x309D:
		return '｣', true
	case 0x30BB:
		return '\U000F0854', true
	case 0x30BD:
		return '\U000F0855', true
	case 0x32B0:
		return 'ｰ', true
	case 0x3366:
		return '\U000F03C5', true
	case 0x3404:
		return '․', true
	case 0x3441:
		return '■', true
	case 0x3446:
		return '→', true
	case 0x3479:
		return '▷', true
	case 0x347A:
		return '▶', true
	case 0x35E1:
		return '─', true
	case 0x37ED:
		return '═', true
	default:
		return 0, false
	}
}
