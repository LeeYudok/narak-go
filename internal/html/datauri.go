package html

import "strings"

// dataImage 는 src 의 data: URI 에서 그림 형식과 바이트를 꺼낸다. base64 로 담긴
// 래스터 그림만 받는다(외부 주소·SVG 는 읽지 않는다).
func dataImage(src string) (string, []byte, bool) {
	src = strings.TrimSpace(src)
	if len(src) < 5 || !strings.EqualFold(src[:5], "data:") {
		return "", nil, false
	}
	comma := strings.IndexByte(src, ',')
	if comma < 0 {
		return "", nil, false
	}
	meta := strings.ToLower(src[5:comma])
	if !strings.HasSuffix(meta, ";base64") {
		return "", nil, false
	}
	mime := strings.TrimSuffix(meta, ";base64")
	if semi := strings.IndexByte(mime, ';'); semi >= 0 {
		mime = mime[:semi]
	}
	format := ""
	switch mime {
	case "image/png":
		format = "png"
	case "image/jpeg", "image/jpg":
		format = "jpg"
	case "image/gif":
		format = "gif"
	case "image/bmp":
		format = "bmp"
	default:
		return "", nil, false
	}
	data, ok := decodeBase64(src[comma+1:])
	if !ok || len(data) == 0 {
		return "", nil, false
	}
	return format, data, true
}

// decodeBase64 는 표준·URL 안전 알파벳의 base64 를 푼다. 공백과 퍼센트 인코딩 안 된
// 줄바꿈은 건너뛴다. 잘못된 글자가 있으면 실패한다.
func decodeBase64(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s)*3/4)
	var acc uint32
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		var v byte
		switch {
		case c >= 'A' && c <= 'Z':
			v = c - 'A'
		case c >= 'a' && c <= 'z':
			v = c - 'a' + 26
		case c >= '0' && c <= '9':
			v = c - '0' + 52
		case c == '+' || c == '-':
			v = 62
		case c == '/' || c == '_':
			v = 63
		case c == '=':
			i = len(s)
			continue
		case isSpace(c):
			continue
		default:
			return nil, false
		}
		acc = acc<<6 | uint32(v)
		n++
		if n == 4 {
			out = append(out, byte(acc>>16), byte(acc>>8), byte(acc))
			acc, n = 0, 0
		}
	}
	switch n {
	case 2:
		out = append(out, byte(acc>>4))
	case 3:
		out = append(out, byte(acc>>10), byte(acc>>2))
	case 1:
		return nil, false
	}
	return out, true
}
