package html

import (
	"bytes"
	"strings"
)

type tokenKind int

const (
	tokText tokenKind = iota
	tokStart
	tokEnd
)

type attr struct {
	key string
	val string
}

// token 은 HTML 의 시작 태그·끝 태그·글자 덩어리 하나다.
type token struct {
	kind  tokenKind
	name  string // 소문자 태그 이름. 원문 글자 요소의 글자면 그 요소 이름
	attrs []attr
	self  bool   // <x/> 로 스스로 닫혔다
	text  string // tokText: 엔티티를 푼 글자(원문 글자 요소는 원문 그대로)
}

func (t token) attr(key string) (string, bool) {
	for _, a := range t.attrs {
		if a.key == key {
			return a.val, true
		}
	}
	return "", false
}

// rawTextElements 는 끝 태그가 나올 때까지 안을 마크업으로 읽지 않는 요소다.
var rawTextElements = map[string]bool{
	"script": true, "style": true, "textarea": true, "title": true, "xmp": true,
	"iframe": true, "noembed": true, "noframes": true, "noscript": true, "plaintext": true,
}

// tokenizer 는 HTML 바이트를 차례로 토큰으로 자른다. 깨진 마크업도 멈추지 않고
// 끝까지 읽는다(브라우저처럼 관대하게).
type tokenizer struct {
	b   []byte
	i   int
	raw string
}

func newTokenizer(b []byte) *tokenizer { return &tokenizer{b: b} }

func (t *tokenizer) next() (token, bool) {
	for t.i < len(t.b) {
		if t.raw != "" {
			return t.rawText(), true
		}
		rest := t.b[t.i:]
		if rest[0] != '<' {
			return t.textRun(), true
		}
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			end := bytes.Index(rest[4:], []byte("-->"))
			if end < 0 {
				t.i = len(t.b)
			} else {
				t.i += 4 + end + 3
			}
		case len(rest) > 1 && (rest[1] == '!' || rest[1] == '?'):
			t.skipPast('>')
		case len(rest) > 2 && rest[1] == '/' && isLetter(rest[2]):
			return t.endTag(), true
		case len(rest) > 1 && rest[1] == '/':
			t.skipPast('>')
		case len(rest) > 1 && isLetter(rest[1]):
			return t.startTag(), true
		default:
			t.i++
			return token{kind: tokText, text: "<"}, true
		}
	}
	return token{}, false
}

func (t *tokenizer) skipPast(c byte) {
	j := bytes.IndexByte(t.b[t.i:], c)
	if j < 0 {
		t.i = len(t.b)
		return
	}
	t.i += j + 1
}

func (t *tokenizer) textRun() token {
	j := bytes.IndexByte(t.b[t.i:], '<')
	end := len(t.b)
	if j >= 0 {
		end = t.i + j
	}
	s := string(t.b[t.i:end])
	t.i = end
	return token{kind: tokText, text: decodeEntities(s)}
}

// rawText 는 원문 글자 요소의 안쪽을 끝 태그 직전까지 한 덩어리로 돌려준다.
func (t *tokenizer) rawText() token {
	name := t.raw
	t.raw = ""
	end := indexFold(t.b[t.i:], "</"+name)
	var body string
	if end < 0 {
		body = string(t.b[t.i:])
		t.i = len(t.b)
	} else {
		body = string(t.b[t.i : t.i+end])
		t.i += end
	}
	if name == "title" || name == "textarea" {
		body = decodeEntities(body)
	}
	return token{kind: tokText, name: name, text: body}
}

func (t *tokenizer) endTag() token {
	i := t.i + 2
	start := i
	for i < len(t.b) && !isSpace(t.b[i]) && t.b[i] != '>' && t.b[i] != '/' {
		i++
	}
	name := strings.ToLower(string(t.b[start:i]))
	t.i = i
	t.skipPast('>')
	return token{kind: tokEnd, name: name}
}

func (t *tokenizer) startTag() token {
	b := t.b
	i := t.i + 1
	start := i
	for i < len(b) && !isSpace(b[i]) && b[i] != '>' && b[i] != '/' {
		i++
	}
	tok := token{kind: tokStart, name: strings.ToLower(string(b[start:i]))}
	for i < len(b) {
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i >= len(b) {
			break
		}
		if b[i] == '>' {
			i++
			break
		}
		if b[i] == '/' {
			i++
			if i < len(b) && b[i] == '>' {
				tok.self = true
			}
			continue
		}
		ks := i
		for i < len(b) && !isSpace(b[i]) && b[i] != '=' && b[i] != '>' && b[i] != '/' {
			i++
		}
		if ks == i {
			i++
			continue
		}
		key := strings.ToLower(string(b[ks:i]))
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		val := ""
		if i < len(b) && b[i] == '=' {
			i++
			for i < len(b) && isSpace(b[i]) {
				i++
			}
			if i < len(b) && (b[i] == '"' || b[i] == '\'') {
				q := b[i]
				i++
				vs := i
				for i < len(b) && b[i] != q {
					i++
				}
				val = string(b[vs:i])
				if i < len(b) {
					i++
				}
			} else {
				vs := i
				for i < len(b) && !isSpace(b[i]) && b[i] != '>' {
					i++
				}
				val = string(b[vs:i])
			}
			val = decodeEntities(val)
		}
		tok.attrs = append(tok.attrs, attr{key: key, val: val})
	}
	t.i = i
	if rawTextElements[tok.name] && !tok.self {
		t.raw = tok.name
	}
	return tok
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// indexFold 는 대소문자를 가리지 않고 ASCII 부분 문자열 sub 의 첫 위치를 찾는다.
func indexFold(b []byte, sub string) int {
	n := len(sub)
	for i := 0; i+n <= len(b); i++ {
		match := true
		for j := 0; j < n; j++ {
			c := b[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
