package html

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// namedEntities 는 문서에 흔히 나오는 이름 엔티티다. 목록에 없는 이름은 원문 그대로 둔다.
var namedEntities = map[string]rune{
	"amp": '&', "lt": '<', "gt": '>', "quot": '"', "apos": '\'', "nbsp": 0xA0,
	"middot": 0xB7, "hellip": 0x2026, "mdash": 0x2014, "ndash": 0x2013,
	"lsquo": 0x2018, "rsquo": 0x2019, "ldquo": 0x201C, "rdquo": 0x201D, "bull": 0x2022,
	"copy": 0xA9, "reg": 0xAE, "trade": 0x2122, "times": 0xD7, "divide": 0xF7,
	"laquo": 0xAB, "raquo": 0xBB, "larr": 0x2190, "uarr": 0x2191, "rarr": 0x2192, "darr": 0x2193,
	"harr": 0x2194, "rArr": 0x21D2, "lArr": 0x21D0, "le": 0x2264, "ge": 0x2265, "ne": 0x2260,
	"deg": 0xB0, "plusmn": 0xB1, "para": 0xB6, "sect": 0xA7, "euro": 0x20AC, "yen": 0xA5,
	"cent": 0xA2, "pound": 0xA3, "micro": 0xB5, "shy": 0xAD, "ensp": 0x2002, "emsp": 0x2003,
	"thinsp": 0x2009, "zwj": 0x200D, "zwnj": 0x200C, "check": 0x2713, "star": 0x2606,
	"infin": 0x221E, "sum": 0x2211, "minus": 0x2212, "frac12": 0xBD, "frac14": 0xBC, "frac34": 0xBE,
}

// decodeEntities 는 &amp; &#123; &#x1F; 같은 문자 참조를 글자로 푼다.
func decodeEntities(s string) string {
	if strings.IndexByte(s, '&') < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '&' {
			b.WriteByte(s[i])
			i++
			continue
		}
		r, n, ok := entityAt(s[i:])
		if !ok {
			b.WriteByte('&')
			i++
			continue
		}
		b.WriteRune(r)
		i += n
	}
	return b.String()
}

// entityAt 은 s 맨 앞(&)의 문자 참조를 읽어 글자와 바이트 길이를 돌려준다.
func entityAt(s string) (rune, int, bool) {
	semi := strings.IndexByte(s, ';')
	if semi < 2 || semi > 33 {
		return 0, 0, false
	}
	body := s[1:semi]
	if body[0] == '#' {
		num := body[1:]
		base := 10
		if len(num) > 0 && (num[0] == 'x' || num[0] == 'X') {
			num, base = num[1:], 16
		}
		v, err := strconv.ParseUint(num, base, 32)
		if err != nil {
			return 0, 0, false
		}
		r := rune(v)
		if r == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		return r, semi + 1, true
	}
	r, ok := namedEntities[body]
	if !ok {
		return 0, 0, false
	}
	return r, semi + 1, true
}
