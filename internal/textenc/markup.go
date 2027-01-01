package textenc

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// declarationLimit is how far into a page its encoding declaration may be.
// Browsers look at 1024 bytes; real pages put comments before it.
const declarationLimit = 8192

// MarkupToUTF8 decodes an HTML or XML document. A byte order mark wins, then
// valid UTF-8, then the encoding the document declares. Without any of these
// the encoding is guessed as ToUTF8 does.
func MarkupToUTF8(data []byte) []byte {
	if detect(data) != kindEUCKR && (utf8.Valid(data) || bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF})) {
		return ToUTF8(data)
	}
	codepage, ok := CodePageForLabel(declaredEncoding(data))
	if !ok || codepage == 65001 {
		// Nothing declared, or a declaration the bytes contradict.
		return ToUTF8(data)
	}
	text := DecodeCodePage(data, codepage)
	if codepage == 28596 && strings.IndexFunc(text, notArabicText) >= 0 {
		// Pages labelled ISO-8859-6 are often windows-1256.
		if arabic := DecodeCodePage(data, 1256); !strings.ContainsRune(arabic, utf8.RuneError) {
			text = arabic
		}
	}
	return []byte(text)
}

// notArabicText reports characters that ISO-8859-6 leaves undefined or uses
// for control codes.
func notArabicText(r rune) bool { return r == utf8.RuneError || r >= 0x80 && r < 0xA0 }

// declaredEncoding returns the value of the first charset= or encoding= near
// the start of the document, or "".
func declaredEncoding(data []byte) string {
	head := strings.ToLower(string(data[:min(len(data), declarationLimit)]))
	for _, key := range []string{"charset", "encoding"} {
		for from := 0; ; {
			i := strings.Index(head[from:], key)
			if i < 0 {
				break
			}
			from += i + len(key)
			rest := strings.TrimLeft(head[from:], " \t\r\n")
			if !strings.HasPrefix(rest, "=") {
				continue
			}
			rest = strings.TrimLeft(rest[1:], " \t\r\n\"'")
			end := strings.IndexAny(rest, " \t\r\n\"';>?/")
			if end > 0 {
				return rest[:end]
			}
		}
	}
	return ""
}
