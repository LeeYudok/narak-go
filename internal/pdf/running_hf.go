package pdf

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// stripRunningHeadersFooters removes repeating running header/footer lines
// (such as company banners or "Page N of M" footers) across pages of a PDF
// with at least 3 pages. Normalization replaces digits with '#' so sequential
// page numbers match as the same pattern.
func stripRunningHeadersFooters(pageMDs []string) []string {
	n := len(pageMDs)
	if n < 3 {
		return pageMDs
	}
	threshold := max(3, (n+1)/2)

	splitLines := make([][]string, n)
	headerCounts := make(map[string]int)
	footerCounts := make(map[string]int)

	for i, md := range pageMDs {
		if strings.TrimSpace(md) == "" {
			continue
		}
		lines := strings.Split(md, "\n")
		splitLines[i] = lines
		if first := firstNonEmptyLine(lines); first >= 0 {
			if norm := normalizeRunningLine(lines[first]); norm != "" {
				headerCounts[norm]++
			}
		}
		if last := lastNonEmptyLine(lines); last >= 0 {
			if norm := normalizeRunningLine(lines[last]); norm != "" {
				footerCounts[norm]++
			}
		}
	}

	out := make([]string, n)
	for i, md := range pageMDs {
		lines := splitLines[i]
		if len(lines) == 0 {
			out[i] = md
			continue
		}
		if first := firstNonEmptyLine(lines); first >= 0 {
			if norm := normalizeRunningLine(lines[first]); norm != "" && headerCounts[norm] >= threshold {
				lines = lines[first+1:]
			}
		}
		if last := lastNonEmptyLine(lines); last >= 0 {
			if norm := normalizeRunningLine(lines[last]); norm != "" && footerCounts[norm] >= threshold {
				lines = lines[:last]
			}
		}
		trimmed := strings.TrimSpace(strings.Join(lines, "\n"))
		if trimmed != "" {
			trimmed += "\n"
		}
		out[i] = trimmed
	}
	return out
}

func firstNonEmptyLine(lines []string) int {
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			return i
		}
	}
	return -1
}

func lastNonEmptyLine(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}
	return -1
}

func normalizeRunningLine(line string) string {
	s := strings.TrimSpace(line)
	if s == "" || utf8.RuneCountInString(s) > 120 {
		return ""
	}
	// Never treat Markdown headings, tables, or image links as running chrome.
	if strings.HasPrefix(s, "#") || strings.HasPrefix(s, "|") || strings.HasPrefix(s, "![") {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		if unicode.IsDigit(r) {
			b.WriteByte('#')
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
