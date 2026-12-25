package pdf

import (
	"fmt"
	"sort"
	"strings"
)

// 글꼴 자원 이름. F1 은 한글(CID), F2 는 라틴 본문, F3 는 고정폭(코드).
const (
	fontKR   = "F1"
	fontSans = "F2"
	fontMono = "F3"
)

// helveticaWidths 는 표준 Helvetica 의 WinAnsi 0x20..0x7E 글자 폭(1/1000 em)이다.
var helveticaWidths = [95]float64{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

const courierWidth = 600

// winAnsiExtra 는 0x20..0x7E 밖에서 라틴 글꼴(WinAnsi)로 쓰는 글자와 그 코드·Helvetica 폭이다.
// 가운뎃점·따옴표·줄표처럼 한글 글꼴로 쓰면 전각 폭이 되어 틈이 벌어지는 글자다.
var winAnsiExtra = map[rune]struct {
	code  byte
	width float64
}{
	0x00B7: {0xB7, 278}, 0x2018: {0x91, 222}, 0x2019: {0x92, 222}, 0x201C: {0x93, 333},
	0x201D: {0x94, 333}, 0x2013: {0x96, 556}, 0x2014: {0x97, 1000}, 0x2022: {0x95, 350},
	0x2026: {0x85, 1000}, 0x00D7: {0xD7, 584}, 0x00B0: {0xB0, 400}, 0x00A9: {0xA9, 737},
	0x00AE: {0xAE, 737}, 0x20AC: {0x80, 556}, 0x2122: {0x99, 1000},
}

// cidWidth 는 HYGoThic-Medium 에서 ASCII 밖 글자에 주는 폭이다(/DW).
const cidWidth = 1000

// isLatin 은 라틴 글꼴(F2·F3)로 쓸 글자인지 본다.
func isLatin(r rune) bool {
	if r >= 0x20 && r <= 0x7E {
		return true
	}
	_, ok := winAnsiExtra[r]
	return ok
}

// latinCode 는 라틴 글꼴 안의 WinAnsi 코드다(isLatin 인 글자만).
func latinCode(r rune) byte {
	if e, ok := winAnsiExtra[r]; ok {
		return e.code
	}
	return byte(r)
}

func runeWidth(r rune, mono bool) float64 {
	if !isLatin(r) {
		return cidWidth
	}
	if mono {
		return courierWidth
	}
	if e, ok := winAnsiExtra[r]; ok {
		return e.width
	}
	return helveticaWidths[r-0x20]
}

// latinString 은 라틴 덩어리를 WinAnsi 리터럴 문자열 본문으로 쓴다.
func latinString(s string) string {
	var b strings.Builder
	for _, r := range s {
		c := latinCode(r)
		switch {
		case c == '\\' || c == '(' || c == ')':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c >= 0x80:
			fmt.Fprintf(&b, "\\%03o", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// textWidth 는 글자 크기 size 로 s 를 쓸 때의 폭(pt)이다.
func textWidth(s string, size float64, mono bool) float64 {
	var w float64
	for _, r := range s {
		w += runeWidth(r, mono)
	}
	return w * size / 1000
}

// cleanText 는 PDF 에 쓸 수 없는 글자를 정리한다. 탭은 공백 넷, 줄 바꾸지 않는
// 공백은 공백, 제어 문자는 빼고, BMP 밖 글자는 '?' 로 바꾼다.
func cleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case r == '\n':
			b.WriteRune(r)
		case r == 0xA0:
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7F || (r >= 0x80 && r < 0xA0) || r == 0xAD || r == 0xFEFF || r == 0x200B:
		case r > 0xFFFF || (r >= 0xD800 && r <= 0xDFFF) || r == 0xFFFD:
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// utf16Hex 는 s 를 UTF-16BE 16진 문자열로 쓴다(cleanText 를 거친 BMP 글자만 온다).
func utf16Hex(s string) string {
	var b strings.Builder
	for _, r := range s {
		fmt.Fprintf(&b, "%04X", r)
	}
	return b.String()
}

// pdfTextString 은 정보 사전 등에 쓰는 문자열이다. ASCII 면 리터럴, 아니면 BOM 붙은 UTF-16BE.
func pdfTextString(s string) string {
	s = cleanText(strings.ReplaceAll(s, "\n", " "))
	ascii := true
	for _, r := range s {
		if !isLatin(r) {
			ascii = false
			break
		}
	}
	if ascii {
		return "(" + escapePDFString(s) + ")"
	}
	return "<FEFF" + utf16Hex(s) + ">"
}

// widthsArray 는 코드 32..255 의 폭 배열이다. 쓰지 않는 코드는 0.
func widthsArray(mono bool) string {
	var w [224]float64
	for i, v := range helveticaWidths {
		w[i] = v
	}
	for _, e := range winAnsiExtra {
		w[int(e.code)-32] = e.width
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range w {
		if i > 0 {
			b.WriteByte(' ')
		}
		if mono && v > 0 {
			v = courierWidth
		}
		b.WriteString(num(v))
	}
	b.WriteByte(']')
	return b.String()
}

func latinFontDict(base string, mono bool, toUnicode int) string {
	return "<< /Type /Font /Subtype /Type1 /BaseFont /" + base +
		" /Encoding /WinAnsiEncoding /FirstChar 32 /LastChar 255 /Widths " + widthsArray(mono) +
		fmt.Sprintf(" /ToUnicode %d 0 R >>", toUnicode)
}

// latinToUnicode 는 라틴 글꼴의 WinAnsi 코드를 유니코드로 잇는 CMap 이다.
func latinToUnicode() []byte {
	codes := make([]int, 0, len(winAnsiExtra))
	byCode := map[int]rune{}
	for r, e := range winAnsiExtra {
		codes = append(codes, int(e.code))
		byCode[int(e.code)] = r
	}
	sort.Ints(codes)
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("/CMapName /Narak-WinAnsi-UCS def\n/CMapType 2 def\n")
	b.WriteString("1 begincodespacerange\n<00> <FF>\nendcodespacerange\n")
	b.WriteString("1 beginbfrange\n<20> <7E> <0020>\nendbfrange\n")
	fmt.Fprintf(&b, "%d beginbfchar\n", len(codes))
	for _, c := range codes {
		fmt.Fprintf(&b, "<%02X> <%04X>\n", c, byCode[c])
	}
	b.WriteString("endbfchar\nendcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(b.String())
}

// koreanFontDicts 는 Type0 글꼴, CID 글꼴, 글꼴 설명 사전을 만든다. 글꼴은 묻지 않고
// 보는 쪽(뷰어)의 한글 글꼴로 대신 그린다.
func koreanFontDicts(cidFont, descriptor, toUnicode int) (string, string, string) {
	type0 := fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /HYGoThic-Medium /Encoding /UniKS-UTF16-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", cidFont, toUnicode)
	cid := fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType0 /BaseFont /HYGoThic-Medium /CIDSystemInfo << /Registry (Adobe) /Ordering (Korea1) /Supplement 2 >> /FontDescriptor %d 0 R /DW %d >>", descriptor, cidWidth)
	desc := "<< /Type /FontDescriptor /FontName /HYGoThic-Medium /Flags 4 /FontBBox [-6 -145 1003 880] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 880 /StemV 93 >>"
	return type0, cid, desc
}

// identityToUnicode 는 UTF-16BE 코드를 그대로 유니코드로 잇는 ToUnicode CMap 이다.
// 범위 하나는 마지막 바이트만 바뀌게 256 글자씩 나누고, 대리 영역은 뺀다.
func identityToUnicode() []byte {
	var ranges []string
	for hi := 0; hi < 256; hi++ {
		if hi >= 0xD8 && hi <= 0xDF {
			continue
		}
		ranges = append(ranges, fmt.Sprintf("<%02X00> <%02XFF> <%02X00>", hi, hi, hi))
	}
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	b.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for i := 0; i < len(ranges); i += 100 {
		end := i + 100
		if end > len(ranges) {
			end = len(ranges)
		}
		fmt.Fprintf(&b, "%d beginbfrange\n", end-i)
		for _, r := range ranges[i:end] {
			b.WriteString(r)
			b.WriteByte('\n')
		}
		b.WriteString("endbfrange\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(b.String())
}
