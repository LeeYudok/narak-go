// Package frontmatter builds deterministic YAML frontmatter and rule-based
// 3-depth taxonomy classification for converted Markdown documents.
package frontmatter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const TaxonomyVersion = "v4"

// Meta holds deterministic document metadata, extractive summary, weighted
// keywords, and 3-depth taxonomy classification with intersections.
type Meta struct {
	DocID           string
	Title           string
	Source          string
	Format          string
	ExtMismatch     bool
	SizeBytes       int64
	TaxonomyVersion string
	CategoryPath    string
	CategoryL1      string
	CategoryL2      string
	CategoryL3      string
	SecondaryPaths  []string
	DocType         string
	DocTypeBy       string
	Confidence      float64
	Summary         string
	Tags            []string
}

// Rule defines one 3-depth taxonomy classification rule.
type Rule struct {
	DocType  string   `json:"doc_type"`
	L1       string   `json:"l1"`
	L2       string   `json:"l2"`
	L3       string   `json:"l3"`
	Keywords []string `json:"keywords"`
}

// LoadRules reads a JSON array of Rule entries from path.
func LoadRules(path string) ([]Rule, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rules []Rule
	if err := json.Unmarshal(b, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

type taxonomyRule = Rule

var taxonomyRules = []taxonomyRule{
	{DocType: "approval_request", L1: "금융여신", L2: "여신심사", L3: "승인신청서", Keywords: []string{"승인신청서", "승인 신청서", "여신심사", "인수금융", "대출 승인", "신청서"}},
	{DocType: "benchmark_report", L1: "금융리스크", L2: "조기경보모형", L3: "벤치마킹보고", Keywords: []string{"벤치마킹", "결과보고", "조기경보"}},
	{DocType: "security_report", L1: "보안", L2: "취약점점검", L3: "점검보고서", Keywords: []string{"모의해킹", "취약점", "보안점검", "점검결과보고서", "침투테스트", "보안성심의", "firewall"}},
	{DocType: "compliance_legal", L1: "규정컴플라이언스", L2: "자금세탁_전자금융", L3: "법규안내", Keywords: []string{"법규", "자금세탁", "준법", "심의필", "고객확인", "kyc", "str", "ctr", "규정", "약관", "법령", "개인정보", "감독", "제재", "동의서", "전자금융"}},
	{DocType: "press_release", L1: "공공통계", L2: "조사통계", L3: "보도자료", Keywords: []string{"보도자료", "통계청", "잠정결과", "설명자료"}},
	{DocType: "work_report", L1: "경영기획", L2: "업무현황", L3: "업무보고", Keywords: []string{"업무보고", "주요업무", "현황보고", "주간보고", "월간보고", "최종보고서", "market_report"}},
	{DocType: "plan_strategy", L1: "경영기획", L2: "사업전략", L3: "추진계획", Keywords: []string{"추진 계획", "사업계획", "계획서", "로드맵", "전략", "구축"}},
	{DocType: "presentation", L1: "경영기획", L2: "대외발표", L3: "발표자료", Keywords: []string{"발표자료", "제안서", "소개자료", "브로슈어", "세미나", "포럼", "사례", "실전", "발표"}},
	{DocType: "dev_doc", L1: "IT개발", L2: "시스템설계", L3: "개발문서", Keywords: []string{"개발문서", "설계서", "아키텍처", "api 명세", "시스템 구성", "요구사항정의", "ai", "llm", "api", "ops", "인프라", "glossary", "blueprint"}},
	{DocType: "manual_guide", L1: "IT개발", L2: "운영교육", L3: "매뉴얼가이드", Keywords: []string{"매뉴얼", "사용자 가이드", "운영지침", "안내서", "가이드", "교육자료", "관리자교육", "guide"}},
	{DocType: "contract", L1: "법무계약", L2: "계약관리", L3: "계약견적서", Keywords: []string{"계약서", "약정서", "협약서", "견적서", "발주서"}},
	{DocType: "meeting_minutes", L1: "경영기획", L2: "협업기록", L3: "회의록", Keywords: []string{"회의록", "미팅노트", "의사록"}},
	{DocType: "test_qa", L1: "IT개발", L2: "품질검증", L3: "테스트QA", Keywords: []string{"테스트", "스크린샷", "검증결과", "qa", "체크리스트"}},
	{DocType: "data_sheet", L1: "공공데이터", L2: "통계목록", L3: "데이터시트", Keywords: []string{"가입 현황", "가입사업장", "통신판매", "연도말", "사업자", "목록", "명단", "통계표", "현황", "사용내역", "데이터"}},
}

// normalizeHangulNFC composes macOS NFD Hangul Jamo (L+V+optional T) into
// precomposed Hangul syllables (U+AC00..U+D7A3) without external dependencies.
func normalizeHangulNFC(s string) string {
	const (
		lBase  = 0x1100
		lCount = 19
		vBase  = 0x1161
		vCount = 21
		tBase  = 0x11A7
		tCount = 28
		sBase  = 0xAC00
	)
	runes := []rune(s)
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		l := runes[i]
		if l >= lBase && l < lBase+lCount && i+1 < len(runes) {
			v := runes[i+1]
			if v >= vBase && v < vBase+vCount {
				lv := sBase + ((l - lBase) * vCount * tCount) + ((v - vBase) * tCount)
				i++
				if i+1 < len(runes) {
					t := runes[i+1]
					if t > tBase && t < tBase+tCount {
						lv += t - tBase
						i++
					}
				}
				out = append(out, lv)
				continue
			}
		}
		out = append(out, l)
	}
	return string(out)
}

// Classify3Depth assigns primary 3-depth taxonomy (L1/L2/L3) and intersection
// secondary_paths using weighted signals (filename +4, summary/keywords +2, body +1).
func Classify3Depth(filename, summary, body string, keywords []string) (l1, l2, l3, docType, by string, conf float64, secondary []string) {
	return Classify3DepthWithRules(filename, summary, body, keywords, taxonomyRules)
}

// Classify3DepthWithRules runs 3-depth classification using the provided rules.
func Classify3DepthWithRules(filename, summary, body string, keywords []string, rules []Rule) (l1, l2, l3, docType, by string, conf float64, secondary []string) {
	sample := body
	if len(sample) > 4096 {
		sample = sample[:4096]
	}
	nameNorm := strings.ToLower(normalizeHangulNFC(filename))
	sumNorm := strings.ToLower(normalizeHangulNFC(summary + " " + strings.Join(keywords, " ")))
	bodyNorm := strings.ToLower(normalizeHangulNFC(sample))

	type scored struct {
		rule  taxonomyRule
		score int
	}
	var hits []scored
	if len(rules) == 0 {
		rules = taxonomyRules
	}
	for _, r := range rules {
		score := 0
		for _, kw := range r.Keywords {
			if strings.Contains(nameNorm, kw) {
				score += 4
			}
			if strings.Contains(sumNorm, kw) {
				score += 2
			}
			if strings.Contains(bodyNorm, kw) {
				score++
			}
		}
		if score > 0 {
			hits = append(hits, scored{rule: r, score: score})
		}
	}

	if len(hits) == 0 {
		if len(strings.TrimSpace(body)) < 80 {
			return "미분류", "내용없음", "스캔_빈문서", "empty_or_scanned", "rule", 0.90, nil
		}
		ext := strings.ToLower(filepath.Ext(strings.TrimSuffix(filename, ".md")))
		switch ext {
		case ".csv", ".xlsx", ".xls", ".ods":
			return "공공데이터", "통계목록", "데이터시트", "data_sheet", "format", 0.50, nil
		case ".pptx", ".ppt", ".odp":
			return "경영기획", "대외발표", "발표자료", "presentation", "format", 0.50, nil
		default:
			return "일반", "기타문서", "일반문서", "general_doc", "fallback", 0.40, nil
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].rule.DocType < hits[j].rule.DocType
	})

	top := hits[0]
	c := 0.50 + 0.08*float64(top.score)
	if c > 0.95 {
		c = 0.95
	}
	for _, h := range hits[1:] {
		if h.score >= 3 && h.score*2 >= top.score {
			secondary = append(secondary, h.rule.L1+"/"+h.rule.L2+"/"+h.rule.L3)
			if len(secondary) == 2 {
				break
			}
		}
	}
	return top.rule.L1, top.rule.L2, top.rule.L3, top.rule.DocType, "rule", c, secondary
}

// Classify is a convenience wrapper around Classify3Depth.
func Classify(filename, body string) (docType, by string, confidence float64, tags []string) {
	title := ExtractTitle(filename, body)
	summary := ExtractSummary(body)
	kws := ExtractKeywords(filename, title, summary, body, 10)
	_, _, _, docType, by, confidence, _ = Classify3Depth(filename, summary, body, kws)
	return docType, by, confidence, kws
}

// ExtractTitle returns the first level-1 Markdown heading if present,
// or falls back to the cleaned NFC-normalized filename stem.
func ExtractTitle(filename, body string) string {
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# ") {
			if h := strings.TrimSpace(strings.TrimPrefix(t, "# ")); h != "" {
				return normalizeHangulNFC(h)
			}
		}
	}
	base := normalizeHangulNFC(filepath.Base(filename))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = strings.ReplaceAll(stem, "_", " ")
	stem = strings.ReplaceAll(stem, "+", " ")
	return strings.TrimSpace(stem)
}

// FormatYAML renders Meta as a YAML frontmatter block.
func FormatYAML(m Meta) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "doc_id: %q\n", m.DocID)
	fmt.Fprintf(&b, "title: %q\n", m.Title)
	fmt.Fprintf(&b, "source: %q\n", m.Source)
	fmt.Fprintf(&b, "format: %s\n", m.Format)
	fmt.Fprintf(&b, "ext_mismatch: %t\n", m.ExtMismatch)
	fmt.Fprintf(&b, "size_bytes: %d\n", m.SizeBytes)
	fmt.Fprintf(&b, "taxonomy_version: %s\n", m.TaxonomyVersion)
	fmt.Fprintf(&b, "category_path: %q\n", m.CategoryPath)
	fmt.Fprintf(&b, "category_l1: %q\n", m.CategoryL1)
	fmt.Fprintf(&b, "category_l2: %q\n", m.CategoryL2)
	fmt.Fprintf(&b, "category_l3: %q\n", m.CategoryL3)
	writeYAMLList(&b, "secondary_paths", m.SecondaryPaths)
	fmt.Fprintf(&b, "doc_type: %s\n", m.DocType)
	fmt.Fprintf(&b, "doc_type_by: %s\n", m.DocTypeBy)
	fmt.Fprintf(&b, "confidence: %.2f\n", m.Confidence)
	fmt.Fprintf(&b, "summary: %q\n", m.Summary)
	writeYAMLList(&b, "tags", m.Tags)
	b.WriteString("---\n\n")
	return b.String()
}

func writeYAMLList(b *strings.Builder, key string, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(b, "%s: []\n", key)
		return
	}
	fmt.Fprintf(b, "%s:\n", key)
	for _, it := range items {
		fmt.Fprintf(b, "  - %q\n", it)
	}
}
