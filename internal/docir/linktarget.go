package docir

import "strings"

const upperHex = "0123456789ABCDEF"

// FileTarget writes a relative file path as the target of a Markdown link.
// File names may hold spaces and lone parentheses, which would end the link.
func FileTarget(path string) string { return linkTarget(path, true) }

// URLTarget does the same for a URL. Its percent escapes stay as they are.
func URLTarget(url string) string { return linkTarget(url, false) }

func linkTarget(s string, escapePercent bool) string {
	parens := !balancedParens(s)
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c <= ' ', c == 0x7F, c == '<', c == '>', c == '\\',
			parens && (c == '(' || c == ')'),
			escapePercent && c == '%' && i+2 < len(s) && isHexDigit(s[i+1]) && isHexDigit(s[i+2]):
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func balancedParens(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
