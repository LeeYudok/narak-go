package pdf

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"narak/internal/textenc"
)

// glyph 는 문자열에서 꺼낸 글자 하나다. width 는 글꼴 크기 1 기준 폭이다.
type glyph struct {
	text  string
	width float64
	// wordSpace 는 Tw 를 더하는 1바이트 코드 32 인지 나타낸다.
	wordSpace bool
	// unknown 은 글꼴 정보로 글자를 정하지 못했는지 나타낸다.
	unknown bool
}

// codeKind 는 합성 글꼴(Type0)의 Encoding 이 코드를 나누는 방법이다.
type codeKind int

const (
	codeByCMap  codeKind = iota // ToUnicode 의 코드 공간을 따른다
	codeTwoByte                 // Identity 처럼 언제나 2바이트
	codeUnicode                 // 2바이트 코드가 UTF-16 값
	codeKorean                  // KSC 계열 1·2바이트 혼합(CP949)
)

// fontInfo 는 콘텐츠 텍스트 디코딩에 쓰는 폰트 메타데이터다.
type fontInfo struct {
	// defined 는 글꼴 사전을 읽었는지 나타낸다. 글꼴이 없으면 바이트를 글자로 본다.
	defined   bool
	toUnicode unicodeCMap
	composite bool
	bold      bool
	codes     codeKind
	// encoding 은 단순 글꼴의 코드별 글자다. 빈 문자열은 정해지지 않은 코드다.
	encoding  [256]string
	firstChar int
	widths    []float64
	cidWidths map[int]float64
	// cidTexts 는 코드가 곧 표준 글자 모음의 CID 인 글꼴에서 CID 별 글자다(korea1Table).
	cidTexts []string
	// missing 은 폭이 적히지 않은 글자의 폭, unit 은 폭 단위의 크기다.
	missing, unit float64
	// em 은 Type 3 글꼴에서 글꼴 크기 1 의 실제 글자 높이다.
	em float64
}

// maxCIDWidths 는 W 배열을 펼친 항목 수의 상한이다(메모리 보호).
const maxCIDWidths = 1 << 17

func newFontInfo() *fontInfo {
	return &fontInfo{missing: 500, unit: 0.001, em: 1}
}

// readFont 는 글꼴 사전에서 디코딩과 폭 계산에 필요한 값을 모은다.
func (d *Document) readFont(dict Dict) *fontInfo {
	fi := newFontInfo()
	fi.defined = true
	if tu, ok := dict["ToUnicode"]; ok {
		if data, err := d.streamBytes(tu); err == nil {
			fi.toUnicode = parseToUnicode(data)
		}
	}
	name, _ := resolveName(d, dict["BaseFont"])
	fi.bold = isBoldName(name)
	subtype, _ := resolveName(d, dict["Subtype"])
	if subtype == "Type0" {
		d.readCompositeFont(fi, dict)
		return fi
	}
	d.readEncoding(fi, dict, subtype)
	fi.firstChar = resolveInt(d, dict["FirstChar"])
	fi.widths = d.numbers(dict, "Widths")
	if desc, err := resolveDict(d, dict["FontDescriptor"]); err == nil && len(fi.widths) > 0 {
		if w := d.numbers(desc, "MissingWidth"); len(w) == 1 && w[0] > 0 {
			fi.missing = w[0]
		}
	}
	if subtype == "Type3" {
		if fm := d.numbers(dict, "FontMatrix"); len(fm) == 6 && fm[0] != 0 {
			fi.unit = math.Abs(fm[0])
			box := d.numbers(dict, "FontBBox")
			// 비트맵 글꼴은 단위가 픽셀이라 글꼴 크기 대신 글자 상자의 높이를 쓴다.
			if len(box) == 4 && box[3] > box[1] && math.Abs(fm[3]) != 0.001 {
				fi.em = (box[3] - box[1]) * math.Abs(fm[3])
			}
		}
	}
	return fi
}

// isBoldName 은 글꼴 이름이 굵은 글꼴을 뜻하는지 본다.
func isBoldName(name string) bool {
	lower := strings.ToLower(name)
	for _, word := range []string{"bold", "black", "heavy", "demi", "-medi", ",b"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return strings.HasSuffix(lower, "-bd") || strings.HasSuffix(lower, "bx10") || strings.HasSuffix(lower, "bx12")
}

// numbers 는 dict[key] 의 숫자 하나 또는 숫자 배열을 돌려준다. 숫자가 아닌 항목은 0 이다.
func (d *Document) numbers(dict Dict, key string) []float64 {
	o, err := d.resolveRef(dict[key])
	if err != nil {
		return []float64{}
	}
	if f, ok := o.asNumber(); ok {
		return []float64{f}
	}
	arr, _ := d.array(dict[key])
	out := make([]float64, len(arr))
	for i := range arr {
		if o, err := d.resolveRef(arr[i]); err == nil {
			if f, ok := o.asNumber(); ok {
				out[i] = f
			}
		}
	}
	return out
}

func (d *Document) readCompositeFont(fi *fontInfo, dict Dict) {
	fi.composite = true
	fi.missing = 1000
	if name, ok := resolveName(d, dict["Encoding"]); ok {
		switch {
		case strings.HasPrefix(name, "Identity"):
			fi.codes = codeTwoByte
		case strings.Contains(name, "UCS2"), strings.Contains(name, "UTF16"):
			fi.codes = codeUnicode
		case strings.HasPrefix(name, "KSC"):
			fi.codes = codeKorean
		}
	}
	kids, _ := d.array(dict["DescendantFonts"])
	if len(kids) == 0 {
		return
	}
	desc, err := resolveDict(d, kids[0])
	if err != nil {
		return
	}
	if dw := d.numbers(desc, "DW"); len(dw) == 1 {
		fi.missing = dw[0]
	}
	fi.cidWidths = d.readCIDWidths(desc)
	// ToUnicode 가 없거나 빠뜨린 글자도 글자 모음이 표준이면 CID 로 알 수 있다.
	if fi.codes == codeTwoByte && d.ordering(desc) == "Korea1" {
		fi.cidTexts = korea1Table()
	}
}

// ordering 은 CID 글꼴이 쓰는 Adobe 글자 모음의 이름이다. 모르면 빈 문자열이다.
func (d *Document) ordering(desc Dict) string {
	info, err := resolveDict(d, desc["CIDSystemInfo"])
	if err != nil {
		return ""
	}
	registry, _ := d.resolveRef(info["Registry"])
	order, _ := d.resolveRef(info["Ordering"])
	if name, ok := registry.asString(); !ok || name != "Adobe" {
		return ""
	}
	name, _ := order.asString()
	return name
}

// readCIDWidths 는 W 배열(c [w ...] 또는 c1 c2 w)을 CID 별 폭으로 펼친다.
func (d *Document) readCIDWidths(desc Dict) map[int]float64 {
	widths := map[int]float64{}
	arr, _ := d.array(desc["W"])
	nums := d.numbers(desc, "W")
	for i := 0; i+1 < len(arr) && len(widths) < maxCIDWidths; {
		first := int(nums[i])
		if _, ok := d.array(arr[i+1]); ok {
			for k, w := range d.numbers(Dict{"list": arr[i+1]}, "list") {
				widths[first+k] = w
			}
			i += 2
			continue
		}
		if i+2 >= len(arr) {
			break
		}
		last := min(int(nums[i+1]), first+math.MaxUint16)
		for cid := first; cid <= last && len(widths) < maxCIDWidths; cid++ {
			widths[cid] = nums[i+2]
		}
		i += 3
	}
	return widths
}

// readEncoding 은 단순 글꼴의 Encoding(기본 인코딩 + Differences)을 푼다.
func (d *Document) readEncoding(fi *fontInfo, dict Dict, subtype string) {
	base, _ := resolveName(d, dict["Encoding"])
	enc, err := resolveDict(d, dict["Encoding"])
	if err == nil {
		base, _ = resolveName(d, enc["BaseEncoding"])
	}
	high := winAnsiHigh
	switch {
	case base == "MacRomanEncoding":
		high = macRomanHigh
	case base == "StandardEncoding", base == "" && subtype == "Type1":
		high = standardHigh
		fi.encoding[0xAE], fi.encoding[0xAF] = "fi", "fl"
	}
	// Type 3 은 기본 인코딩이 없다. 이름 없는 코드를 라틴 글자로 읽으면 엉뚱한 글이 된다.
	if subtype != "Type3" || base != "" {
		for b := ' '; b <= '~'; b++ {
			fi.encoding[b] = string(b)
		}
		code := 0x80
		for _, r := range high {
			if r != 0 {
				fi.encoding[code] = string(r)
			}
			code++
		}
	}
	code := 0
	diffs, _ := d.array(enc["Differences"])
	for _, v := range diffs {
		if f, ok := v.asNumber(); ok {
			code = int(f)
			continue
		}
		name, ok := v.asName()
		if ok && code >= 0 && code < len(fi.encoding) {
			fi.encoding[code] = glyphText(string(name))
		}
		code++
	}
}

// glyphText 는 글리프 이름을 글자로 바꾼다. 모르는 이름이면 빈 문자열이다.
func glyphText(name string) string {
	name, _, _ = strings.Cut(name, ".")
	if text, ok := glyphNames[name]; ok {
		return text
	}
	if len(name) == 1 {
		return name
	}
	if parts := strings.Split(name, "_"); len(parts) > 1 {
		var sb strings.Builder
		for _, p := range parts {
			if p != "" {
				sb.WriteString(glyphText(p))
			}
		}
		return sb.String()
	}
	hex, ok := strings.CutPrefix(name, "uni")
	if !ok {
		hex, ok = strings.CutPrefix(name, "u")
	}
	if !ok || len(hex) < 4 || len(hex) > 6 {
		return ""
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || !utf8.ValidRune(rune(v)) {
		return ""
	}
	return string(rune(v))
}

// glyphs 는 표시 문자열을 글자로 나눈다. 글꼴이 없으면 바이트를 그대로 읽는다.
func (fi *fontInfo) glyphs(bs []byte) []glyph {
	if fi == nil {
		fi = newFontInfo()
	}
	out := make([]glyph, 0, len(bs))
	for len(bs) > 0 {
		var g glyph
		n := 1
		if fi.composite {
			g, n = fi.compositeGlyph(bs)
		} else {
			g = fi.simpleGlyph(bs[0])
		}
		g.wordSpace = n == 1 && bs[0] == ' '
		g.text = plainText(g.text)
		out = append(out, g)
		bs = bs[n:]
	}
	return out
}

// simpleGlyph 는 단순 글꼴의 1바이트 코드를 푼다. ToUnicode 의 코드 공간이 2바이트로
// 적혀 있어도 단순 글꼴의 코드는 언제나 1바이트다.
func (fi *fontInfo) simpleGlyph(b byte) glyph {
	g := glyph{width: fi.missing * fi.unit}
	if i := int(b) - fi.firstChar; i >= 0 && i < len(fi.widths) {
		g.width = fi.widths[i] * fi.unit
	}
	for _, key := range []string{string([]byte{b}), string([]byte{0, b})} {
		if text := fi.toUnicode.mappings[key]; isKnownText(text) {
			g.text = text
			return g
		}
	}
	g.text = fi.encoding[b]
	if g.text == "" {
		g.text = byteText(b)
		g.unknown = fi.defined
	}
	return g
}

func isKnownText(text string) bool {
	return text != "" && text != string(utf8.RuneError) && text != "\x00" && text != "\uf000"
}

// compositeGlyph 는 합성 글꼴의 다음 코드와 그 바이트 수를 돌려준다.
func (fi *fontInfo) compositeGlyph(bs []byte) (glyph, int) {
	if fi.codes == codeByCMap {
		text, n := fi.toUnicode.decodeCode(bs)
		return glyph{text: text, width: fi.cidWidth(bs[:n]), unknown: text == string(utf8.RuneError)}, n
	}
	n := 2
	if len(bs) == 1 || fi.codes == codeKorean && bs[0] < 0x80 {
		n = 1
	}
	g := glyph{width: fi.cidWidth(bs[:n])}
	text := fi.toUnicode.mappings[string(bs[:n])]
	if text == "" && n == 2 && bs[0] == 0 {
		text = fi.toUnicode.mappings[string(bs[1:2])]
	}
	switch {
	case isKnownText(text):
	case fi.codes == codeUnicode && n == 2:
		text = string(rune(bs[0])<<8 | rune(bs[1]))
	case fi.codes == codeKorean && n == 1:
		text = byteText(bs[0])
	case fi.codes == codeKorean:
		r, ok := textenc.DecodeEUCKRPair(bs[0], bs[1])
		text, g.unknown = string(r), !ok
	default:
		known := false
		if n == 2 {
			text, known = cidText(fi.cidTexts, int(bs[0])<<8|int(bs[1]))
		}
		if !known {
			text, g.unknown = string(utf8.RuneError), true
		}
	}
	g.text = text
	return g, n
}

func (fi *fontInfo) cidWidth(code []byte) float64 {
	cid := 0
	for _, b := range code {
		cid = cid<<8 | int(b)
	}
	if w, ok := fi.cidWidths[cid]; ok && fi.codes <= codeTwoByte {
		return w * fi.unit
	}
	if fi.codes > codeTwoByte && cid < 0x80 {
		return 0.5
	}
	return fi.missing * fi.unit
}

// plainText 는 합자를 글자로 풀고 보이지 않는 제어 문자를 뺀다.
func plainText(text string) string {
	if len(text) == 1 && text[0] >= ' ' {
		return text
	}
	var sb strings.Builder
	for _, r := range text {
		switch {
		case r >= 0xFB00 && r <= 0xFB06:
			sb.WriteString([...]string{"ff", "fi", "fl", "ffi", "ffl", "st", "st"}[r-0xFB00])
		case r == 0xA0, r >= 0x2000 && r <= 0x200A, r == 0x202F, r == '\t', r == '\n', r == '\r':
			sb.WriteByte(' ')
		case r < ' ', r == 0x7F, r >= 0x200B && r <= 0x200F, r == 0xFEFF:
		case r == 0xAD:
			sb.WriteByte('-')
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
