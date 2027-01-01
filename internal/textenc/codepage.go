package textenc

import (
	"strings"
	"unicode/utf8"
)

// dbcsTrails is the number of trail bytes, 0x40 to 0xFE, of a lead byte.
const dbcsTrails = 0xFE - 0x40 + 1

// Known reports whether DecodeCodePage has a table for the Windows code page.
func Known(codepage int) bool {
	switch codepage {
	case 932, 936, 949, 950, 51949, 54936, 65001:
		return true
	}
	return sbcsRow(codepage) != nil
}

// DecodeCodePage converts text in a Windows code page to UTF-8. Bytes the code
// page does not define become U+FFFD. An unknown code page is read as 1252.
func DecodeCodePage(data []byte, codepage int) string {
	switch codepage {
	case 65001:
		return strings.ToValidUTF8(string(data), "\uFFFD")
	case 932:
		return decodeDBCS(data, cp932Table[:], true)
	case 936, 54936:
		return decodeDBCS(data, cp936Table[:], false)
	case 950:
		return decodeDBCS(data, cp950Table[:], false)
	case 949, 51949:
		return string(eucKRToUTF8(data))
	}
	row := sbcsRow(codepage)
	if row == nil {
		row = sbcsRow(1252)
	}
	var b strings.Builder
	for _, c := range data {
		if c < 0x80 {
			b.WriteByte(c)
			continue
		}
		b.WriteRune(rune(row[c-0x80]))
	}
	return b.String()
}

func sbcsRow(codepage int) []uint16 {
	for i := range singleByteTables {
		if singleByteTables[i].codepage == codepage {
			return singleByteTables[i].chars[:]
		}
	}
	return nil
}

func decodeDBCS(data []byte, table []uint16, kana bool) string {
	var b strings.Builder
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case kana && c >= 0xA1 && c <= 0xDF: // half-width katakana
			b.WriteRune(rune(c) - 0xA1 + 0xFF61)
		case i+1 < len(data) && c >= 0x81 && c <= 0xFE && data[i+1] >= 0x40 && data[i+1] <= 0xFE:
			at := int(c-0x81)*dbcsTrails + int(data[i+1]-0x40)
			r := rune(table[at])
			if r == 0 {
				b.WriteRune(utf8.RuneError)
				if data[i+1] < 0x80 {
					continue // keep the ASCII byte after a broken lead byte
				}
			} else {
				b.WriteRune(r)
			}
			i++
		default:
			b.WriteRune(utf8.RuneError)
		}
	}
	return b.String()
}

// CodePageForCharset gives the code page of a Windows font charset, as used by
// RTF font tables. ok is false for charsets that do not name one.
func CodePageForCharset(charset int) (codepage int, ok bool) {
	switch charset {
	case 0:
		return 1252, true
	case 77:
		return 10000, true
	case 128:
		return 932, true
	case 129, 130:
		return 949, true
	case 134:
		return 936, true
	case 136:
		return 950, true
	case 161:
		return 1253, true
	case 162:
		return 1254, true
	case 163:
		return 1258, true
	case 177:
		return 1255, true
	case 178:
		return 1256, true
	case 186:
		return 1257, true
	case 204:
		return 1251, true
	case 222:
		return 874, true
	case 238:
		return 1250, true
	}
	return 0, false
}

// CodePageForLabel gives the code page for an encoding name as HTML and XML
// declare it. ok is false for names without a table.
func CodePageForLabel(label string) (codepage int, ok bool) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8":
		return 65001, true
	case "euc-kr", "ks_c_5601-1987", "ks_c_5601", "ksc5601", "korean", "cp949", "ms949", "windows-949":
		return 949, true
	case "shift_jis", "shift-jis", "sjis", "x-sjis", "ms_kanji", "windows-31j", "cp932":
		return 932, true
	case "gb2312", "gbk", "gb18030", "x-gbk", "chinese", "cp936":
		return 936, true
	case "big5", "big5-hkscs", "x-x-big5", "cp950":
		return 950, true
	case "us-ascii", "ascii", "iso-8859-1", "iso8859-1", "latin1", "l1", "windows-1252", "cp1252":
		return 1252, true // browsers read Latin-1 as 1252 too
	case "iso-8859-2", "latin2":
		return 28592, true
	case "iso-8859-5", "cyrillic":
		return 28595, true
	case "iso-8859-6", "arabic":
		return 28596, true
	case "iso-8859-7", "greek":
		return 28597, true
	case "iso-8859-8", "hebrew", "iso-8859-8-i":
		return 28598, true
	case "iso-8859-9", "latin5":
		return 1254, true
	case "iso-8859-15", "latin-9":
		return 28605, true
	case "koi8-r", "koi8":
		return 20866, true
	case "ibm866", "cp866":
		return 866, true
	case "macintosh", "x-mac-roman":
		return 10000, true
	case "tis-620", "iso-8859-11", "windows-874":
		return 874, true
	case "windows-1250", "cp1250":
		return 1250, true
	case "windows-1251", "cp1251":
		return 1251, true
	case "windows-1253", "cp1253":
		return 1253, true
	case "windows-1254", "cp1254":
		return 1254, true
	case "windows-1255", "cp1255":
		return 1255, true
	case "windows-1256", "cp1256":
		return 1256, true
	case "windows-1257", "cp1257":
		return 1257, true
	case "windows-1258", "cp1258":
		return 1258, true
	}
	return 0, false
}
