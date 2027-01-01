package pdf

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Ref 는 간접 객체 참조다.
type Ref struct{ Num, Gen uint64 }

// Name 은 PDF 이름 객체다 (선행 슬래시 없이 저장한다).
type Name string

// Dict 는 사전 객체다.
type Dict map[string]object

// Stream 은 스트림 객체다. Codec 은 Data 가 아직 이미지 코덱으로 인코딩돼
// 있을 때 그 확장자다("jpg": DCTDecode). 빈 값이면 Data 는 완전히 디코딩됐다.
type Stream struct {
	Dict  Dict
	Data  []byte
	Codec string
}

// lexer 는 PDF 바이트를 순차 읽는 어휘 분석기다.
type lexer struct {
	b []byte
	i int
}

func isWS(c byte) bool {
	switch c {
	case 0, 9, 10, 12, 13, 32:
		return true
	}
	return false
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

// skipWS 는 공백과 주석(% ~ 줄 끝)을 건너뛴다.
func (l *lexer) skipWS() {
	for l.i < len(l.b) {
		c := l.b[l.i]
		if c == '%' {
			for l.i < len(l.b) && l.b[l.i] != '\n' {
				l.i++
			}
			continue
		}
		if isWS(c) {
			l.i++
			continue
		}
		break
	}
}

// readToken 은 공백/구분자 앞의 원시 토큰 하나를 반환한다.
func (l *lexer) readToken() string {
	l.skipWS()
	start := l.i
	for l.i < len(l.b) && !isWS(l.b[l.i]) && !isDelim(l.b[l.i]) {
		l.i++
	}
	return string(l.b[start:l.i])
}

// peekToken 은 다음 원시 토큰을 소비하지 않고 반환한다.
func (l *lexer) peekToken() string {
	save := l.i
	t := l.readToken()
	l.i = save
	return t
}

func (l *lexer) parseName() (Name, error) {
	if l.i >= len(l.b) || l.b[l.i] != '/' {
		return "", errors.New("pdf: 이름은 '/' 로 시작해야 함")
	}
	l.i++
	start := l.i
	for l.i < len(l.b) && !isWS(l.b[l.i]) && !isDelim(l.b[l.i]) {
		l.i++
	}
	raw := string(l.b[start:l.i])
	if strings.Contains(raw, "#") {
		var sb strings.Builder
		for j := 0; j < len(raw); j++ {
			if raw[j] == '#' && j+2 < len(raw) {
				if v, err := strconv.ParseUint(raw[j+1:j+3], 16, 8); err == nil {
					sb.WriteByte(byte(v))
					j += 2
					continue
				}
			}
			sb.WriteByte(raw[j])
		}
		raw = sb.String()
	}
	return Name(raw), nil
}

// parseLiteralString 은 '( ... )' 리터럴 문자열을 읽는다 (이스케이프/중첩 처리).
func (l *lexer) parseLiteralString() (string, error) {
	l.i++
	var sb []byte
	depth := 1
	for l.i < len(l.b) {
		c := l.b[l.i]
		if c == '\\' {
			l.i++
			if l.i >= len(l.b) {
				break
			}
			e := l.b[l.i]
			switch e {
			case 'n':
				sb = append(sb, '\n')
			case 'r':
				sb = append(sb, '\r')
			case 't':
				sb = append(sb, '\t')
			case 'b':
				sb = append(sb, '\b')
			case 'f':
				sb = append(sb, '\f')
			case '(', ')', '\\':
				sb = append(sb, e)
			default:
				if e >= '0' && e <= '7' {
					val := 0
					cnt := 0
					for cnt < 3 && l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '7' {
						val = val*8 + int(l.b[l.i]-'0')
						l.i++
						cnt++
					}
					sb = append(sb, byte(val))
					l.i--
				} else {
					sb = append(sb, e)
				}
			}
			l.i++
			continue
		}
		if c == '(' {
			depth++
		}
		if c == ')' {
			depth--
			if depth == 0 {
				l.i++
				return string(sb), nil
			}
		}
		sb = append(sb, c)
		l.i++
	}
	return "", errors.New("pdf: 리터럴 문자열 종결 안 됨")
}

func hexVal(c byte) (byte, error) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', nil
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, nil
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, nil
	}
	return 0, fmt.Errorf("pdf: 잘못된 16진 문자 %q", c)
}

// parseHexString 은 '< ... >' 16진 문자열을 읽는다.
func (l *lexer) parseHexString() (string, error) {
	if l.i >= len(l.b) || l.b[l.i] != '<' {
		return "", errors.New("pdf: 16진 문자열은 '<' 로 시작해야 함")
	}
	l.i++
	var sb []byte
	var hi byte
	haveHi := false
	for l.i < len(l.b) && l.b[l.i] != '>' {
		if isWS(l.b[l.i]) {
			l.i++
			continue
		}
		v, err := hexVal(l.b[l.i])
		if err != nil {
			return "", err
		}
		if !haveHi {
			hi = v
			haveHi = true
		} else {
			sb = append(sb, hi<<4|v)
			haveHi = false
		}
		l.i++
	}
	if l.i >= len(l.b) {
		return "", errors.New("pdf: 16진 문자열 종결 안 됨")
	}
	l.i++
	if haveHi {
		sb = append(sb, hi<<4)
	}
	return string(sb), nil
}

func (l *lexer) parseNumber() (float64, error) {
	l.skipWS()
	start := l.i
	if l.i < len(l.b) && (l.b[l.i] == '+' || l.b[l.i] == '-') {
		l.i++
	}
	digits := false
	for l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '9' {
		l.i++
		digits = true
	}
	if l.i < len(l.b) && l.b[l.i] == '.' {
		l.i++
		for l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '9' {
			l.i++
			digits = true
		}
	}
	if !digits {
		return 0, fmt.Errorf("pdf: 잘못된 숫자 at %d", start)
	}
	f, err := strconv.ParseFloat(string(l.b[start:l.i]), 64)
	if err != nil {
		return 0, err
	}
	return f, nil
}

// parseNumberOrRef 는 숫자 또는 객체 참조(num gen R)를 반환한다.
func (l *lexer) parseNumberOrRef() (object, error) {
	a, err := l.parseNumber()
	if err != nil {
		return object{}, err
	}
	save := l.i
	l.skipWS()
	tok := l.readToken()
	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		l.skipWS()
		if l.peekToken() == "R" {
			l.readToken() // "R"
			return refObject(Ref{Num: uint64(a), Gen: uint64(n)}), nil
		}
	}
	l.i = save
	return numberObject(a), nil
}

func (l *lexer) parseArray() ([]object, error) {
	l.i++
	arr := []object{}
	for {
		l.skipWS()
		if l.i >= len(l.b) {
			return nil, errors.New("pdf: 배열 종결 안 됨")
		}
		if l.b[l.i] == ']' {
			l.i++
			return arr, nil
		}
		v, err := l.parseValue()
		if err != nil {
			return nil, err
		}
		if v.kind != objNull {
			arr = append(arr, v)
		}
	}
}

func (l *lexer) parseDict() (Dict, error) {
	l.i += 2
	d := Dict{}
	for {
		l.skipWS()
		if l.i+1 < len(l.b) && l.b[l.i] == '>' && l.b[l.i+1] == '>' {
			l.i += 2
			return d, nil
		}
		if l.i >= len(l.b) {
			return nil, errors.New("pdf: 사전 종결 안 됨")
		}
		if l.b[l.i] != '/' {
			return nil, fmt.Errorf("pdf: 사전 키가 이름이 아님 at %d", l.i)
		}
		key, err := l.parseName()
		if err != nil {
			return nil, err
		}
		val, err := l.parseValue()
		if err != nil {
			return nil, err
		}
		d[string(key)] = val
	}
}

func (l *lexer) parseValue() (object, error) {
	l.skipWS()
	if l.i >= len(l.b) {
		return object{}, io.EOF
	}
	c := l.b[l.i]
	switch {
	case c == '/':
		v, err := l.parseName()
		return nameObject(v), err
	case c == '(':
		v, err := l.parseLiteralString()
		return stringObject(v), err
	case c == '<':
		if l.i+1 < len(l.b) && l.b[l.i+1] == '<' {
			v, err := l.parseDict()
			return dictObject(v), err
		}
		v, err := l.parseHexString()
		return stringObject(v), err
	case c == '[':
		v, err := l.parseArray()
		return arrayObject(v), err
	case c == 't' || c == 'f':
		tok := l.readToken()
		switch tok {
		case "true":
			return boolObject(true), nil
		case "false":
			return boolObject(false), nil
		}
		return object{}, fmt.Errorf("pdf: 잘못된 토큰 %q", tok)
	case c == 'n':
		if l.readToken() == "null" {
			return object{}, nil
		}
		return object{}, errors.New("pdf: null 아님")
	case c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9'):
		return l.parseNumberOrRef()
	}
	return object{}, fmt.Errorf("pdf: 예상치 못한 문자 %q at %d", c, l.i)
}

// resolveDict 는 값이 참조면 실제 Dict 를 로드해 반환한다.
func resolveDict(d *Document, v object) (Dict, error) {
	o, err := d.resolveRef(v)
	if err != nil {
		return nil, err
	}
	dd, ok := o.asDict()
	if !ok {
		return nil, fmt.Errorf("pdf: Dict가 아닌 객체 종류 %d", o.kind)
	}
	return dd, nil
}
