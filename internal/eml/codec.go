package eml

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf8"

	"narak/internal/textenc"
)

// decodeBase64 decodes standard RFC 4648 base64 bytes, ignoring ASCII
// whitespace and tolerating missing padding. It returns ok=false if any
// unexpected non-whitespace character was skipped.
func decodeBase64(src []byte) ([]byte, bool) {
	out := make([]byte, 0, len(src)*3/4+3)
	var quad [4]byte
	q := 0
	ok := true
	done := false

	for _, c := range src {
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		if c == '=' {
			done = true
			if q == 2 {
				out = append(out, (quad[0]<<2)|(quad[1]>>4))
				q = 0
			} else if q == 3 {
				out = append(out, (quad[0]<<2)|(quad[1]>>4), (quad[1]<<4)|(quad[2]>>2))
				q = 0
			}
			continue
		}
		if done {
			continue
		}
		v, valid := b64Value(c)
		if !valid {
			ok = false
			continue
		}
		quad[q] = v
		q++
		if q == 4 {
			out = append(out,
				(quad[0]<<2)|(quad[1]>>4),
				(quad[1]<<4)|(quad[2]>>2),
				(quad[2]<<6)|quad[3],
			)
			q = 0
		}
	}
	if q == 2 {
		out = append(out, (quad[0]<<2)|(quad[1]>>4))
	} else if q == 3 {
		out = append(out, (quad[0]<<2)|(quad[1]>>4), (quad[1]<<4)|(quad[2]>>2))
	} else if q == 1 {
		ok = false
	}
	return out, ok
}

func b64Value(c byte) (byte, bool) {
	switch {
	case c >= 'A' && c <= 'Z':
		return c - 'A', true
	case c >= 'a' && c <= 'z':
		return c - 'a' + 26, true
	case c >= '0' && c <= '9':
		return c - '0' + 52, true
	case c == '+':
		return 62, true
	case c == '/':
		return 63, true
	default:
		return 0, false
	}
}

// decodeQuotedPrintable decodes RFC 2045 quoted-printable bodies or RFC 2047
// Q-encoded header segments (when isHeaderQ is true).
func decodeQuotedPrintable(src []byte, isHeaderQ bool) []byte {
	out := make([]byte, 0, len(src))
	for i := 0; i < len(src); i++ {
		c := src[i]
		if isHeaderQ && c == '_' {
			out = append(out, ' ')
			continue
		}
		if c != '=' {
			out = append(out, c)
			continue
		}
		if !isHeaderQ {
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
				continue
			}
			if i+2 < len(src) && src[i+1] == '\r' && src[i+2] == '\n' {
				i += 2
				continue
			}
		}
		if i+2 < len(src) {
			var decoded [1]byte
			if n, err := hex.Decode(decoded[:], src[i+1:i+3]); err == nil && n == 1 {
				out = append(out, decoded[0])
				i += 2
				continue
			}
		}
		out = append(out, '=')
	}
	return out
}

// decodeRFC2047 decodes RFC 2047 encoded words (=?charset?B|Q?text?=).
// Whitespace strictly between adjacent encoded words is ignored, and raw bytes
// from adjacent encoded words sharing the same charset are merged before
// charset decoding so split multi-byte characters do not corrupt.
func decodeRFC2047(s string) string {
	if !strings.Contains(s, "=?") {
		return s
	}
	var out strings.Builder
	var pendingCharset string
	var pendingBytes []byte
	hadWord := false

	flushPending := func() {
		if pendingCharset != "" {
			out.WriteString(decodeCharset(pendingBytes, pendingCharset))
			pendingCharset = ""
			pendingBytes = pendingBytes[:0]
		}
	}

	i := 0
	for i < len(s) {
		start := strings.Index(s[i:], "=?")
		if start < 0 {
			flushPending()
			out.WriteString(s[i:])
			break
		}
		gap := s[i : i+start]
		wordStart := i + start
		cs, raw, next, ok := parseEncodedWord(s, wordStart)
		if !ok {
			flushPending()
			out.WriteString(gap)
			out.WriteString("=?")
			i = wordStart + 2
			hadWord = false
			continue
		}
		isWS := len(gap) > 0 && strings.Trim(gap, " \t\r\n") == ""
		if !(hadWord && isWS) && gap != "" {
			flushPending()
			out.WriteString(gap)
		}
		normCS := strings.ToLower(cs)
		if pendingCharset != "" && pendingCharset == normCS {
			pendingBytes = append(pendingBytes, raw...)
		} else {
			flushPending()
			pendingCharset = normCS
			pendingBytes = append(pendingBytes[:0], raw...)
		}
		hadWord = true
		i = next
	}
	flushPending()
	return out.String()
}

func parseEncodedWord(s string, start int) (charset string, raw []byte, next int, ok bool) {
	if !strings.HasPrefix(s[start:], "=?") {
		return "", nil, 0, false
	}
	q1 := strings.IndexByte(s[start+2:], '?')
	if q1 <= 0 {
		return "", nil, 0, false
	}
	csEnd := start + 2 + q1
	charset = s[start+2 : csEnd]
	if lang := strings.IndexByte(charset, '*'); lang > 0 {
		charset = charset[:lang]
	}
	if csEnd+2 >= len(s) || s[csEnd+2] != '?' {
		return "", nil, 0, false
	}
	enc := s[csEnd+1]
	textStart := csEnd + 3
	end := strings.Index(s[textStart:], "?=")
	if end < 0 {
		return "", nil, 0, false
	}
	text := s[textStart : textStart+end]
	if strings.ContainsAny(text, " \t\r\n") {
		return "", nil, 0, false
	}
	switch enc {
	case 'B', 'b':
		raw, _ = decodeBase64([]byte(text))
	case 'Q', 'q':
		raw = decodeQuotedPrintable([]byte(text), true)
	default:
		return "", nil, 0, false
	}
	return charset, raw, textStart + end + 2, true
}

// decodeCharset converts raw bytes declared in charset to a UTF-8 string
// using internal/textenc.
func decodeCharset(data []byte, charset string) string {
	if len(data) == 0 {
		return ""
	}
	cs := strings.ToLower(strings.Trim(strings.TrimSpace(charset), `"'`))
	switch cs {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		if utf8.Valid(data) {
			return string(data)
		}
		return string(textenc.ToUTF8(data))
	case "utf-16", "utf-16le", "utf-16be":
		return string(textenc.ToUTF8(data))
	}
	if cp, ok := textenc.CodePageForLabel(cs); ok {
		return textenc.DecodeCodePage(data, cp)
	}
	if utf8.Valid(data) {
		return string(data)
	}
	return string(textenc.ToUTF8(data))
}

// parseMediaType parses a Content-Type or Content-Disposition header value into
// a lower-case media type/disposition and decoded parameters (RFC 2045,
// RFC 2047, and RFC 2231 continuations/encoded values).
func parseMediaType(raw string) (string, map[string]string) {
	params := make(map[string]string)
	segments := splitHeaderParams(raw)
	if len(segments) == 0 {
		return "", params
	}
	mediaType := strings.ToLower(strings.TrimSpace(segments[0]))

	type contPart struct {
		idx     int
		value   string
		encoded bool
	}
	conts := make(map[string][]contPart)

	for _, seg := range segments[1:] {
		eq := strings.IndexByte(seg, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(seg[:eq]))
		val := strings.TrimSpace(seg[eq+1:])
		if base, idx, enc, isCont := parseRFC2231Key(key); isCont {
			conts[base] = append(conts[base], contPart{
				idx:     idx,
				value:   unquoteParam(val),
				encoded: enc,
			})
			continue
		}
		if strings.HasSuffix(key, "*") {
			base := strings.TrimSuffix(key, "*")
			params[base] = decodeRFC2231Value(unquoteParam(val))
			continue
		}
		params[key] = decodeRFC2047(unquoteParam(val))
	}

	for base, parts := range conts {
		// Sort by continuation index (insertion sort keeps imports minimal).
		for i := 1; i < len(parts); i++ {
			cur := parts[i]
			j := i - 1
			for j >= 0 && parts[j].idx > cur.idx {
				parts[j+1] = parts[j]
				j--
			}
			parts[j+1] = cur
		}
		var joined strings.Builder
		anyEncoded := false
		for _, p := range parts {
			joined.WriteString(p.value)
			if p.encoded {
				anyEncoded = true
			}
		}
		if anyEncoded {
			params[base] = decodeRFC2231Value(joined.String())
		} else {
			params[base] = decodeRFC2047(joined.String())
		}
	}
	return mediaType, params
}

func splitHeaderParams(s string) []string {
	var parts []string
	var cur strings.Builder
	inQuote := false
	escape := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escape {
			cur.WriteByte(c)
			escape = false
			continue
		}
		if c == '\\' && inQuote {
			cur.WriteByte(c)
			escape = true
			continue
		}
		if c == '"' {
			inQuote = !inQuote
			cur.WriteByte(c)
			continue
		}
		if c == ';' && !inQuote {
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if strings.TrimSpace(cur.String()) != "" {
		parts = append(parts, strings.TrimSpace(cur.String()))
	}
	return parts
}

func unquoteParam(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}
	var out strings.Builder
	escape := false
	for i := 1; i < len(s)-1; i++ {
		c := s[i]
		if escape {
			out.WriteByte(c)
			escape = false
			continue
		}
		if c == '\\' {
			escape = true
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

func parseRFC2231Key(key string) (base string, idx int, encoded bool, ok bool) {
	star := strings.IndexByte(key, '*')
	if star <= 0 || star == len(key)-1 {
		return "", 0, false, false
	}
	rest := key[star+1:]
	if strings.HasSuffix(rest, "*") {
		encoded = true
		rest = strings.TrimSuffix(rest, "*")
	}
	if rest == "" {
		return "", 0, false, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 0 {
		return "", 0, false, false
	}
	return key[:star], n, encoded, true
}

func decodeRFC2231Value(s string) string {
	charset := "utf-8"
	encoded := s
	if q1 := strings.IndexByte(s, '\''); q1 >= 0 {
		if q2 := strings.IndexByte(s[q1+1:], '\''); q2 >= 0 {
			if q1 > 0 {
				charset = s[:q1]
			}
			encoded = s[q1+1+q2+1:]
		}
	}
	var raw bytes.Buffer
	for i := 0; i < len(encoded); i++ {
		if encoded[i] == '%' && i+2 < len(encoded) {
			var b [1]byte
			if n, err := hex.Decode(b[:], []byte(encoded[i+1:i+3])); err == nil && n == 1 {
				raw.WriteByte(b[0])
				i += 2
				continue
			}
		}
		raw.WriteByte(encoded[i])
	}
	return decodeCharset(raw.Bytes(), charset)
}
