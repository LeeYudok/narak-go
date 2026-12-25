package frontmatter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		body     string
		wantType string
		wantBy   string
	}{
		{
			name:     "approval request",
			filename: "1.예시호텔_인수금융_대출_승인신청서_v2.0.hwpx",
			body:     "심사팀 승인 신청서(신규)",
			wantType: "approval_request",
			wantBy:   "rule",
		},
		{
			name:     "press release",
			filename: "2024년+전국사업체조사+결과(잠정)+보도자료.hwpx",
			body:     "통계청 보도자료",
			wantType: "press_release",
			wantBy:   "rule",
		},
		{
			name:     "security report",
			filename: "쏙뱅크_모의해킹_점검결과보고서.hwpx",
			body:     "취약점 점검 결과",
			wantType: "security_report",
			wantBy:   "rule",
		},
		{
			name:     "empty or scanned",
			filename: "scan.pdf",
			body:     "   ",
			wantType: "empty_or_scanned",
			wantBy:   "rule",
		},
		{
			name:     "compliance legal",
			filename: "1.국내 자금세탁방지 법규의 이해.pdf",
			body:     "본문",
			wantType: "compliance_legal",
			wantBy:   "rule",
		},
		{
			name:     "data sheet csv",
			filename: "8-1_연도말 기준 가입사업장(2008).csv",
			body:     "사업장명,대표자",
			wantType: "data_sheet",
			wantBy:   "rule",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotBy, conf, _ := Classify(tc.filename, tc.body)
			if gotType != tc.wantType || gotBy != tc.wantBy {
				t.Errorf("Classify() = (%q, %q, %.2f), want (%q, %q)", gotType, gotBy, conf, tc.wantType, tc.wantBy)
			}
		})
	}
}

func TestExtractTitleAndFormatYAML(t *testing.T) {
	if got := ExtractTitle("a_b+c.hwpx", "# 실제 제목\n본문"); got != "실제 제목" {
		t.Errorf("ExtractTitle heading = %q", got)
	}
	if got := ExtractTitle("1.예시호텔_인수금융.hwpx", "본문만 있음"); got != "1.예시호텔 인수금융" {
		t.Errorf("ExtractTitle stem = %q", got)
	}
	yaml := FormatYAML(Meta{
		DocID:           "abc",
		Title:           "제목",
		Source:          "a.hwpx",
		Format:          "hwpx",
		SizeBytes:       100,
		TaxonomyVersion: TaxonomyVersion,
		DocType:         "approval_request",
		DocTypeBy:       "rule",
		Confidence:      0.80,
		Tags:            []string{"승인신청서"},
	})
	for _, want := range []string{"doc_id: \"abc\"", "doc_type: approval_request", "confidence: 0.80", "  - \"승인신청서\""} {
		if !strings.Contains(yaml, want) {
			t.Errorf("FormatYAML missing %q in:\n%s", want, yaml)
		}
	}
}

func TestPAE_Taxonomy_Spec(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		body     string
		wantType string
	}{
		{
			name:     "macOS NFD press release",
			filename: "2024년+보도자료.hwp",
			body:     "본문",
			wantType: "press_release",
		},
		{
			name:     "macOS NFD work report",
			filename: "(2) 서울신용보증재단주요업무보고.pdf",
			body:     "본문",
			wantType: "work_report",
		},
		{
			name:     "filename presentation beats body dev_doc",
			filename: "1. 녹슬지않는조기경보_발표자료.pdf",
			body:     "시스템 구성 설명",
			wantType: "presentation",
		},
		{
			name:     "filename test_qa beats body security_report",
			filename: "20260630_수신상품_가입시_에어브릿지_호출_테스트_스크린샷.xlsx",
			body:     "취약점 없음",
			wantType: "test_qa",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t1, b1, c1, _ := Classify(tc.filename, tc.body)
			t2, b2, c2, _ := Classify(tc.filename, tc.body)
			if t1 != t2 || b1 != b2 || c1 != c2 {
				t.Fatalf("Classify non-deterministic")
			}
			if t1 != tc.wantType {
				t.Errorf("Classify(%q) = %q, want %q", tc.filename, t1, tc.wantType)
			}
		})
	}
}

func TestPAE_TaxonomyV4_Spec(t *testing.T) {
	body := `심사팀

[Deal Summary]
○ 예시호텔이 시설 개선을 위한 리파이낸싱 승인신청서를 제출함.
`
	title := ExtractTitle("1.예시호텔_인수금융_대출_승인신청서_v2.0.hwpx", body)
	sum := ExtractSummary(body)
	if sum == "" || !strings.Contains(sum, "예시호텔") {
		t.Fatalf("ExtractSummary unexpected: %q", sum)
	}
	kws := ExtractKeywords("1.예시호텔_인수금융_대출_승인신청서_v2.0.hwpx", title, sum, body, 8)
	if len(kws) < 3 {
		t.Fatalf("ExtractKeywords too few: %v", kws)
	}

	l1, l2, l3, docType, _, _, sec := Classify3Depth(
		"2026년 전자금융기반시설 보안 취약점 평가기준 안내서(배포용).pdf",
		"전자금융기반시설의 보안 취약점 점검 및 안내서입니다.",
		"전자금융감독규정 준수 및 보안 취약점 점검 기준",
		[]string{"전자금융", "보안", "취약점", "안내서"},
	)
	if l1 == "" || l2 == "" || l3 == "" || docType == "" {
		t.Fatalf("empty 3-depth result: %q/%q/%q (%q)", l1, l2, l3, docType)
	}
	if len(sec) == 0 {
		t.Errorf("expected intersection secondary_paths for security+compliance doc, got none")
	}
}

func TestPAE_KeywordQualityAndIDF(t *testing.T) {
	kws := ExtractKeywords(
		"1. 녹슬지않는조기경보_발표자료.pptx",
		"녹슬지 않는 조기경보",
		"모형은 스스로 새로워지고, 담당자는 판단에만 집중하는 조기경보 AI Agent 4년 일은",
		"스스로 새로워지고 4년 일은 않는 조기경보 모형 움직인다 기간약12개월",
		10,
	)
	for _, bad := range []string{"스스", "4년", "않는", "일은", "움직인다", "기간약12개월"} {
		for _, k := range kws {
			if k == bad {
				t.Errorf("unexpected noisy keyword %q in %v", bad, kws)
			}
		}
	}
	if yaml := FormatYAML(Meta{Tags: kws}); strings.Contains(yaml, "keywords:") {
		t.Errorf("FormatYAML should not emit duplicate keywords: field")
	}

	idf := ComputeIDF([]string{
		"공통 단어 문서 하나",
		"공통 단어 문서 둘",
		"공통 단어 문서 셋 특화키워드",
	})
	if idf["특화키워드"] <= idf["공통"] {
		t.Errorf("expected IDF(특화키워드)=%.2f > IDF(공통)=%.2f", idf["특화키워드"], idf["공통"])
	}
}

func TestPAE_TagValidator_Spec(t *testing.T) {
	cases := []struct {
		tok  string
		want bool
	}{
		{"조기경보", true},
		{"모형", true},
		{"인수금융", true},
		{"agent", true},
		{"부실", true},
		{"후보", true},
		{"모으", false},
		{"고르", false},
		{"녹슬지", false},
		{"움직인다", false},
		{"기간약12개월", false},
		{"4년", false},
		{"제안서p", false},
		{"요건서p", false},
		{"page", false},
		{"agent는가중치", false},
		{"ҹž", false},
		{"ñٷ", false},
		{"ͱݼ", false},
		{"section1", false},
		{"고객확인제도", true},
	}
	for _, tc := range cases {
		if got := IsValidTag(tc.tok); got != tc.want {
			t.Errorf("IsValidTag(%q) = %v, want %v", tc.tok, got, tc.want)
		}
	}
}

func TestPAE_ExternalTaxonomyRules(t *testing.T) {
	dir := t.TempDir()
	rp := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(rp, []byte(`[{"doc_type":"custom_ai","l1":"커스텀","l2":"AI","l3":"프롬프트","keywords":["특수프롬프트"]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	rules, err := LoadRules(rp)
	if err != nil {
		t.Fatalf("LoadRules failed: %v", err)
	}
	l1, l2, l3, docType, _, _, _ := Classify3DepthWithRules("doc.txt", "특수프롬프트", "특수프롬프트", nil, rules)
	if l1 != "커스텀" || l2 != "AI" || l3 != "프롬프트" || docType != "custom_ai" {
		t.Fatalf("got (%q/%q/%q, %q)", l1, l2, l3, docType)
	}
}
