package frontmatter

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

var stopwords = map[string]bool{
	"및": true, "등": true, "또는": true, "경우": true, "대한": true, "통해": true,
	"위하여": true, "위한": true, "관한": true, "관련": true, "따른": true, "따라": true,
	"해당": true, "기준": true, "내용": true, "사항": true, "부분": true, "정도": true,
	"이상": true, "이하": true, "이내": true, "포함": true, "제외": true, "실시": true,
	"진행": true, "수행": true, "적용": true, "구분": true, "합계": true, "기타": true,
	"있음": true, "없음": true, "합니다": true, "입니다": true, "the": true, "and": true,
	"for": true, "with": true, "from": true, "that": true, "this": true, "are": true,
	"was": true, "were": true, "section": true, "table": true, "pdf": true, "hwp": true,
	"hwpx": true, "docx": true, "xlsx": true, "pptx": true, "csv": true, "txt": true,
	"html": true, "md": true, "v1": true, "v2": true,
	"않는": true, "되는": true, "하는": true, "있는": true, "없는": true, "같은": true,
	"일은": true, "것은": true, "수는": true, "스스로": true, "다시": true, "매우": true,
	"모두": true, "이후": true, "이전": true, "현재": true, "기존": true, "신규": true,
	"최종": true, "전체": true, "각각": true, "주요": true, "기반": true, "방식": true,
	"page": true, "part": true, "slide": true, "값에": true, "allrights": true, "normal": true,
}

var protectedWords = map[string]bool{
	"스스로": true, "서로": true, "바로": true, "따로": true, "새로": true,
	"도로": true, "경로": true, "자료": true, "개요": true, "목표": true, "결과": true,
}

var koParticles = []string{
	"에서는", "으로는", "에게는", "에서의", "으로서", "으로써",
	"에서", "으로", "에게", "까지", "부터", "처럼", "보다", "라고", "이라는",
	"은", "는", "이", "가", "을", "를", "의", "에", "와", "과", "도", "만", "로",
}

func stripKoParticle(tok string) string {
	if protectedWords[tok] || strings.HasSuffix(tok, "제도") {
		return tok
	}
	for _, p := range koParticles {
		if strings.HasSuffix(tok, p) && len([]rune(tok)) > len([]rune(p))+1 {
			return strings.TrimSuffix(tok, p)
		}
	}
	return tok
}

func tokenize(s string) []string {
	s = normalizeHangulNFC(strings.ToLower(s))
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) == 0 {
			return
		}
		tok := stripKoParticle(string(cur))
		cur = cur[:0]
		if !IsValidTag(tok) {
			return
		}
		out = append(out, tok)
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

var predicateSuffixes = []string{
	"한다", "된다", "이다", "는다", "었다", "았다", "했다",
	"하고", "하며", "하여", "해서", "지는", "되는", "하는",
}

// IsValidTag reports whether tok is a clean noun/keyword candidate suitable
// for frontmatter tags (rejecting digits, glued tokens, predicates, and truncated stems).
func IsValidTag(tok string) bool {
	rt := []rune(tok)
	if len(rt) < 2 || len(rt) > 10 || stopwords[tok] {
		return false
	}
	if isNoisyToken(tok, rt) {
		return false
	}
	return true
}

func isNoisyToken(tok string, rt []rune) bool {
	if unicode.IsDigit(rt[0]) || strings.HasPrefix(tok, "section") || strings.HasPrefix(tok, "table") {
		return true
	}
	hasHangul, hasDigit, hasASCII := false, false, false
	for _, r := range rt {
		if r >= 0xAC00 && r <= 0xD7A3 {
			hasHangul = true
		} else if unicode.IsDigit(r) {
			hasDigit = true
		} else if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasASCII = true
		} else {
			return true
		}
	}
	if hasHangul && (hasDigit || hasASCII) {
		return true
	}
	for _, suf := range predicateSuffixes {
		if strings.HasSuffix(tok, suf) {
			return true
		}
	}
	if len(rt) >= 3 {
		for _, end := range []string{"다", "지", "고", "며", "면", "게", "요"} {
			if strings.HasSuffix(tok, end) {
				return true
			}
		}
	}
	if strings.HasSuffix(tok, "으") || strings.HasSuffix(tok, "르") {
		return true
	}
	return false
}

// ExtractSummary extracts the top 2 representative sentences from body using
// position, cue-phrase, and length scoring (Edmundson/Luhn style).
func ExtractSummary(body string) string {
	type cand struct {
		idx   int
		text  string
		score float64
	}
	var cands []cand
	cueWords := []string{"요약", "개요", "배경", "목적", "주요", "summary", "결과", "결론"}
	lines := strings.Split(body, "\n")
	if len(lines) > 200 {
		lines = lines[:200]
	}
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "|---") || strings.HasPrefix(line, "## section") {
			continue
		}
		line = strings.TrimLeft(line, "#-*○●▫·| ")
		line = strings.ReplaceAll(line, "|", " ")
		line = strings.TrimSpace(line)
		rlen := len([]rune(line))
		if rlen < 20 || rlen > 220 {
			continue
		}
		score := 1.0
		if i < 25 {
			score += 2.0
		} else if i < 60 {
			score += 1.0
		}
		low := strings.ToLower(line)
		for _, cw := range cueWords {
			if strings.Contains(low, cw) {
				score += 1.5
			}
		}
		if rlen >= 35 && rlen <= 140 {
			score += 1.0
		}
		cands = append(cands, cand{idx: len(cands), text: line, score: score})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].idx < cands[j].idx
	})
	if len(cands) > 2 {
		cands = cands[:2]
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].idx < cands[j].idx })
	var parts []string
	for _, c := range cands {
		parts = append(parts, c.text)
	}
	res := strings.Join(parts, " ")
	runes := []rune(res)
	if len(runes) > 260 {
		res = string(runes[:260]) + "..."
	}
	return res
}

// ComputeIDF computes smoothed inverse document frequency across a corpus of documents.
func ComputeIDF(docs []string) map[string]float64 {
	df := map[string]int{}
	for _, d := range docs {
		sample := d
		if len(sample) > 8192 {
			sample = sample[:8192]
		}
		seen := map[string]bool{}
		for _, tok := range tokenize(sample) {
			if !seen[tok] {
				seen[tok] = true
				df[tok]++
			}
		}
	}
	n := float64(len(docs))
	idf := make(map[string]float64, len(df))
	for tok, c := range df {
		idf[tok] = math.Log((n+1.0)/(float64(c)+1.0)) + 1.0
	}
	return idf
}

// ExtractKeywords extracts up to limit weighted keywords without corpus IDF.
func ExtractKeywords(filename, title, summary, body string, limit int) []string {
	return ExtractKeywordsWithIDF(filename, title, summary, body, nil, limit)
}

// ExtractKeywordsWithIDF extracts up to limit weighted keywords from filename/title (+4.0),
// headings/table headers (+3.0), summary (+2.5), and body (+1.0 capped), scaled by idf when non-nil.
func ExtractKeywordsWithIDF(filename, title, summary, body string, idf map[string]float64, limit int) []string {
	if limit <= 0 {
		limit = 10
	}
	scores := map[string]float64{}
	add := func(text string, w float64, capW float64) {
		seen := map[string]float64{}
		for _, tok := range tokenize(text) {
			if capW > 0 && seen[tok] >= capW {
				continue
			}
			scores[tok] += w
			seen[tok] += w
		}
	}

	add(filename+" "+title, 4.0, 8.0)
	add(summary, 2.5, 5.0)

	var headBuf strings.Builder
	sample := body
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	for _, line := range strings.Split(sample, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") || (strings.HasPrefix(t, "|") && !strings.HasPrefix(t, "|---")) {
			headBuf.WriteString(t)
			headBuf.WriteByte('\n')
		}
	}
	add(headBuf.String(), 3.0, 6.0)
	add(sample, 1.0, 5.0)

	type kv struct {
		term  string
		score float64
	}
	list := make([]kv, 0, len(scores))
	for k, v := range scores {
		if idf != nil {
			if w, ok := idf[k]; ok {
				v *= w
			}
		}
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].term < list[j].term
	})
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.term
	}
	return out
}
