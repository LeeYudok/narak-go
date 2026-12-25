package rewrite

import "strings"

// MissingFacts lists the numbers (like 24, 1.26.2, 3,000) and inline code
// spans (the text between single backticks) of src that do not appear in
// out, each once, in the order src first has them. It is a cheap check that
// the model kept the facts; a token found in out may still be used wrongly,
// and a short number can match inside a longer one.
func MissingFacts(src, out string) []string {
	var missing []string
	seen := map[string]bool{}
	for _, tok := range factTokens(src) {
		if seen[tok] {
			continue
		}
		seen[tok] = true
		if !strings.Contains(out, tok) {
			missing = append(missing, tok)
		}
	}
	return missing
}

// factTokens returns the inline code spans and numbers of s in order. Fenced
// code blocks are skipped: models keep them verbatim or the user sees it.
func factTokens(s string) []string {
	var toks []string
	inFence := false
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		toks = append(toks, lineTokens(line)...)
	}
	return toks
}

func lineTokens(line string) []string {
	var toks []string
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	for i := 0; i < len(line); {
		switch {
		case line[i] == '`':
			j := strings.IndexByte(line[i+1:], '`')
			if j < 0 {
				i++
				continue
			}
			if code := strings.TrimSpace(line[i+1 : i+1+j]); code != "" {
				toks = append(toks, code)
			}
			i += j + 2
		case isDigit(line[i]):
			j := i
			for j < len(line) && (isDigit(line[j]) ||
				((line[j] == '.' || line[j] == ',') && j+1 < len(line) && isDigit(line[j+1]))) {
				j++
			}
			toks = append(toks, line[i:j])
			i = j
		default:
			i++
		}
	}
	return toks
}
