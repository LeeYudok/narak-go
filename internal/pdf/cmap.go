package pdf

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const maxCMapCodeBytes = 4

type unicodeCMap struct {
	mappings   map[string]string
	codeSpaces [maxCMapCodeBytes + 1][]codeSpaceRange
	hasSpaces  bool
	maxWidth   int
}

type codeSpaceRange struct {
	lo, hi string
}

type cmapToken struct {
	kind byte
	text string
}

// parseToUnicode 는 원본 코드 바이트와 UTF-16BE 목적지 문자열을 연결한다.
func parseToUnicode(data []byte) unicodeCMap {
	cm := unicodeCMap{mappings: map[string]string{}}
	l := lexer{b: data}
	for {
		token := nextCMapToken(&l)
		if token.kind == 0 {
			return cm
		}
		if token.kind != 'w' {
			continue
		}
		switch token.text {
		case "begincodespacerange":
			cm.parseCodeSpaces(readCMapBlock(&l, "endcodespacerange"))
		case "beginbfchar":
			cm.parseBfChar(readCMapBlock(&l, "endbfchar"))
		case "beginbfrange":
			cm.parseBfRange(readCMapBlock(&l, "endbfrange"))
		}
	}
}

func nextCMapToken(l *lexer) cmapToken {
	l.skipWS()
	if l.i == len(l.b) {
		return cmapToken{}
	}
	switch l.b[l.i] {
	case '<':
		if l.i+1 < len(l.b) && l.b[l.i+1] == '<' {
			l.i += 2
			return cmapToken{kind: '?'}
		}
		value, err := l.parseHexString()
		if err == nil {
			return cmapToken{kind: '<', text: value}
		}
		// 잘못된 16진 문자열도 토큰 하나로 세어 뒤의 배열 항목 위치를 유지한다.
		for l.i < len(l.b) && l.b[l.i] != '>' {
			l.i++
		}
		if l.i < len(l.b) {
			l.i++
		}
	case '(':
		_, _ = l.parseLiteralString()
	case '/':
		_, _ = l.parseName()
	case '[', ']':
		kind := l.b[l.i]
		l.i++
		return cmapToken{kind: kind}
	default:
		if word := l.readToken(); word != "" {
			return cmapToken{kind: 'w', text: word}
		}
		l.i++
	}
	return cmapToken{kind: '?'}
}

func readCMapBlock(l *lexer, end string) []cmapToken {
	var tokens []cmapToken
	for {
		token := nextCMapToken(l)
		if token.kind == 0 || (token.kind == 'w' && token.text == end) {
			return tokens
		}
		tokens = append(tokens, token)
	}
}

func (t cmapToken) isCode() bool {
	return t.kind == '<' && len(t.text) > 0 && len(t.text) <= maxCMapCodeBytes
}

func (cm *unicodeCMap) parseCodeSpaces(tokens []cmapToken) {
	for i := 0; i+1 < len(tokens); i += 2 {
		lo, hi := tokens[i], tokens[i+1]
		if !lo.isCode() || !hi.isCode() || len(lo.text) != len(hi.text) {
			continue
		}
		valid := true
		for j := range len(lo.text) {
			if lo.text[j] > hi.text[j] {
				valid = false
				break
			}
		}
		if valid {
			width := len(lo.text)
			cm.codeSpaces[width] = append(cm.codeSpaces[width], codeSpaceRange{lo.text, hi.text})
			cm.hasSpaces = true
			cm.maxWidth = max(cm.maxWidth, width)
		}
	}
}

func (cm *unicodeCMap) parseBfChar(tokens []cmapToken) {
	for i := 0; i+1 < len(tokens); i += 2 {
		src, dst := tokens[i], tokens[i+1]
		if src.isCode() && dst.kind == '<' {
			cm.setMapping(src.text, dst.text)
		}
	}
}

func (cm *unicodeCMap) parseBfRange(tokens []cmapToken) {
	for len(tokens) >= 3 {
		lo, hi, dst := tokens[0], tokens[1], tokens[2]
		tokens = tokens[3:]
		var entries []cmapToken
		if dst.kind == '[' {
			end := 0
			for end < len(tokens) && tokens[end].kind != ']' {
				end++
			}
			if end == len(tokens) {
				return
			}
			entries, tokens = tokens[:end], tokens[end+1:]
		}
		if !lo.isCode() || !hi.isCode() || len(lo.text) != len(hi.text) || lo.text > hi.text {
			continue
		}
		cm.setRange(lo.text, hi.text, dst, entries)
	}
}

func (cm *unicodeCMap) setRange(lo, hi string, dst cmapToken, entries []cmapToken) {
	code := []byte(lo)
	switch dst.kind {
	case '[':
		for _, entry := range entries {
			if entry.kind == '<' {
				cm.setMapping(string(code), entry.text)
			}
			if string(code) == hi {
				break
			}
			incrementCMapBytes(code)
		}
	case '<':
		if len(dst.text) == 0 || len(dst.text)%2 != 0 {
			return
		}
		value := []byte(dst.text)
		// 일부 생성기는 마지막 소스 바이트를 넘는 범위도 쓴다.
		// 잘못된 3~4바이트 범위로 인한 과도한 확장을 막는다.
		for range 1 << 16 {
			cm.setMapping(string(code), string(value))
			if string(code) == hi || !incrementCMapBytes(value) {
				break
			}
			incrementCMapBytes(code)
		}
	}
}

func incrementCMapBytes(b []byte) bool {
	for i := len(b) - 1; i >= 0; i-- {
		b[i]++
		if b[i] != 0 {
			return true
		}
	}
	return false
}

func (cm *unicodeCMap) setMapping(code, dst string) {
	if len(dst)%2 != 0 {
		return
	}
	units := make([]uint16, len(dst)/2)
	for i := range units {
		units[i] = uint16(dst[2*i])<<8 | uint16(dst[2*i+1])
	}
	cm.mappings[code] = string(utf16.Decode(units))
	cm.maxWidth = max(cm.maxWidth, len(code))
}

// decodeCode 는 코드 공간에 따라 한 코드를 소비한다. 코드 공간이 없는
// CMap은 매핑된 가장 긴 코드부터 확인한다.
func (cm unicodeCMap) decodeCode(bs []byte) (string, int) {
	maxWidth := min(cm.maxWidth, len(bs))
	if cm.hasSpaces {
		for width := 1; width <= maxWidth; width++ {
			for _, space := range cm.codeSpaces[width] {
				if space.contains(bs[:width]) {
					if decoded, ok := cm.mappings[string(bs[:width])]; ok {
						return readable(decoded), width
					}
					if width > 1 {
						return string(utf8.RuneError), width
					}
					return byteText(bs[0]), 1
				}
			}
		}
	} else {
		for width := maxWidth; width >= 1; width-- {
			if decoded, ok := cm.mappings[string(bs[:width])]; ok {
				return readable(decoded), width
			}
		}
	}
	return byteText(bs[0]), 1
}

func (space codeSpaceRange) contains(code []byte) bool {
	for i, b := range code {
		if b < space.lo[i] || b > space.hi[i] {
			return false
		}
	}
	return true
}

func byteText(b byte) string {
	if b < ' ' {
		return ""
	}
	return string(rune(b))
}

func (cm unicodeCMap) decode(bs []byte) string {
	var text strings.Builder
	for len(bs) > 0 {
		decoded, size := cm.decodeCode(bs)
		text.WriteString(decoded)
		bs = bs[size:]
	}
	return text.String()
}

// readable 은 U+F000 을 읽지 못한 글자로 바꾼다. 한컴오피스는 글머리표나 낫표처럼
// 유니코드를 모르는 글자를 모두 이 값으로 적는다. 지우면 글자가 빠진 것을 알 수 없다.
func readable(text string) string {
	if text == "\uf000" {
		return string(utf8.RuneError)
	}
	return text
}
