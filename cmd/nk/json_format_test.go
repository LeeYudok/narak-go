package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMDToStructuredJSON(t *testing.T) {
	md := "# Main Report\n\nIntro line.\n\n## Table Section\n\n|A|B|\n|---|---|\n|1|2|\n\n<table>\n  <tr><th colspan=\"2\">Merged</th></tr>\n</table>\n"
	raw, err := mdToStructuredJSON("docs/report.hwp", md)
	if err != nil {
		t.Fatalf("mdToStructuredJSON: %v", err)
	}
	var doc structuredDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Source != "docs/report.hwp" || doc.Title != "Main Report" {
		t.Fatalf("unexpected meta: source=%q title=%q", doc.Source, doc.Title)
	}
	if len(doc.Sections) != 2 {
		t.Fatalf("sections = %d, want 2: %+v", len(doc.Sections), doc.Sections)
	}
	if !strings.Contains(doc.Sections[0].Content, "Intro line.") {
		t.Fatalf("section 0 content = %q", doc.Sections[0].Content)
	}
	if len(doc.Sections[1].Tables) != 2 {
		t.Fatalf("tables = %d, want 2: %+v", len(doc.Sections[1].Tables), doc.Sections[1].Tables)
	}
	if doc.Sections[1].Tables[0].Kind != "gfm" || doc.Sections[1].Tables[1].Kind != "html" {
		t.Fatalf("unexpected table kinds: %+v", doc.Sections[1].Tables)
	}
}

// 코드블록 안의 '#' 과 '|' 는 제목이나 표가 아니다.
func TestMDToStructuredJSONKeepsCodeFences(t *testing.T) {
	cases := []struct {
		name string
		code string
	}{
		{"backticks", "```sh\n# 주석\n\n| a | b |\n<table>\nmake\n```"},
		{"tildes", "~~~\n# 주석\n```\n| a | b |\n~~~"},
		{"longer fence", "````\n```\n# 주석\n```\n````"},
		{"unclosed fence", "```\n# 주석\n| a | b |"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := mdToStructuredJSON("a.hwp", "# 설치\n\n"+tc.code+"\n")
			if err != nil {
				t.Fatalf("mdToStructuredJSON: %v", err)
			}
			var doc structuredDoc
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if len(doc.Sections) != 1 {
				t.Fatalf("sections = %d, want 1: %+v", len(doc.Sections), doc.Sections)
			}
			if got := doc.Sections[0]; got.Heading != "설치" || got.Content != tc.code || len(got.Tables) != 0 {
				t.Errorf("section = %+v, want heading 설치, content %q, no tables", got, tc.code)
			}
		})
	}

	raw, err := mdToStructuredJSON("a.hwp", "# 가\n\n```\n# 주석\n```\n\n## 나\n\n|A|B|\n|---|---|\n|1|2|\n")
	if err != nil {
		t.Fatalf("mdToStructuredJSON: %v", err)
	}
	var doc structuredDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(doc.Sections) != 2 || doc.Sections[1].Heading != "나" || len(doc.Sections[1].Tables) != 1 {
		t.Errorf("sections after a fence = %+v, want 가 and 나 with one table", doc.Sections)
	}
}
