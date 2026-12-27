package pdf

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestStripRunningHeadersFooters(t *testing.T) {
	cases := []struct {
		name     string
		pages    []string
		want     []string
		warnings []string
	}{
		{
			name:  "fewer than three pages stay untouched",
			pages: []string{"Header\nBody 1\nPage 1", "Header\nBody 2\nPage 2"},
			want:  []string{"Header\nBody 1\nPage 1", "Header\nBody 2\nPage 2"},
		},
		{
			name: "identical header and page footer are removed",
			pages: []string{
				"ACME Confidential\n\nFirst body.\n\nPage 1 of 4",
				"ACME Confidential\n\nSecond body.\n\nPage 2 of 4",
				"ACME Confidential\n\nThird body.\n\nPage 3 of 4",
				"# Appendix Heading\n\nFourth body.\n\nPage 4 of 4",
			},
			want: []string{"First body.\n", "Second body.\n", "Third body.\n", "# Appendix Heading\n\nFourth body.\n"},
			warnings: []string{
				`pdf: removed repeated header on 3 pages: "ACME Confidential"`,
				`pdf: removed page number footer on 4 pages, first: "Page 1 of 4"`,
			},
		},
		{
			name:  "article numbers are body text",
			pages: []string{"제1조\n\n목적", "제2조\n\n정의", "제3조\n\n적용", "제4조\n\n책임"},
			want:  []string{"제1조\n\n목적\n", "제2조\n\n정의\n", "제3조\n\n적용\n", "제4조\n\n책임\n"},
		},
		{
			name:  "amounts are body text",
			pages: []string{"가\n\n합계 1,200원", "나\n\n합계 3,450원", "다\n\n합계 7,800원"},
			want:  []string{"가\n\n합계 1,200원\n", "나\n\n합계 3,450원\n", "다\n\n합계 7,800원\n"},
		},
		{
			name:  "bare numbers out of page order are body text",
			pages: []string{"가\n\n120", "나\n\n95", "다\n\n310"},
			want:  []string{"가\n\n120\n", "나\n\n95\n", "다\n\n310\n"},
		},
		{
			name:  "dates that advance daily are body text",
			pages: []string{"2026-01-01\n\n가", "2026-01-02\n\n나", "2026-01-03\n\n다"},
			want:  []string{"2026-01-01\n\n가\n", "2026-01-02\n\n나\n", "2026-01-03\n\n다\n"},
		},
		{
			name:  "numbering that starts after a cover page",
			pages: []string{"표지", "가\n\n1쪽", "나\n\n2쪽", "다\n\n3쪽"},
			want:  []string{"표지\n", "가\n", "나\n", "다\n"},
			warnings: []string{
				`pdf: removed page number footer on 3 pages, first: "1쪽"`,
			},
		},
		{
			name:  "address and page of total, as browsers print it",
			pages: []string{"가\n\nhttps://example.com/a 1/3", "나\n\nhttps://example.com/a 2/3", "다\n\nhttps://example.com/a 3/3"},
			want:  []string{"가\n", "나\n", "다\n"},
			warnings: []string{
				`pdf: removed page number footer on 3 pages, first: "https://example.com/a 1/3"`,
			},
		},
		{
			name:  "day and month in a line are body text",
			pages: []string{"1/12 회의\n\n가", "2/12 회의\n\n나", "3/12 회의\n\n다"},
			want:  []string{"1/12 회의\n\n가\n", "2/12 회의\n\n나\n", "3/12 회의\n\n다\n"},
		},
		{
			name:  "same page label on every page",
			pages: []string{"가\n\nPage 1 of 1", "나\n\nPage 1 of 1", "다\n\nPage 1 of 1"},
			want:  []string{"가\n", "나\n", "다\n"},
			warnings: []string{
				`pdf: removed repeated footer on 3 pages: "Page 1 of 1"`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := stripRunningHeadersFooters(tc.pages)
			if !slices.Equal(got, tc.want) {
				t.Errorf("pages = %q, want %q", got, tc.want)
			}
			if !slices.Equal(warnings, tc.warnings) {
				t.Errorf("warnings = %q, want %q", warnings, tc.warnings)
			}
		})
	}
}

// 쪽번호의 자릿수가 바뀌어도(9→10, 99→100) 모두 지워야 한다.
func TestStripRunningPageNumbersAcrossDigitWidths(t *testing.T) {
	for _, n := range []int{8, 12, 19, 30, 120} {
		pages := make([]string, n)
		for i := range pages {
			pages[i] = fmt.Sprintf("본문 %c\n\n- %d -", rune(0xAC00+i), i+1)
		}
		got, warnings := stripRunningHeadersFooters(pages)
		for i, page := range got {
			if want := fmt.Sprintf("본문 %c\n", rune(0xAC00+i)); page != want {
				t.Errorf("%d pages: page %d = %q, want %q", n, i+1, page, want)
			}
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], fmt.Sprintf("on %d pages", n)) {
			t.Errorf("%d pages: warnings = %q", n, warnings)
		}
	}
}

func TestPageNumber(t *testing.T) {
	cases := []struct {
		line  string
		shape string
		num   int
		ok    bool
	}{
		{"3", "#", 3, true},
		{"- 12 -", "- # -", 12, true},
		{"3 / 12", "# / 12", 3, true},
		{"page 3", "page #", 3, true},
		{"acme 2026 | page 3 of 12", "acme 2026 | page # of 12", 3, true},
		{"p. 7", "p. #", 7, true},
		{"acme—page 3", "acme—page #", 3, true},
		{"7 쪽", "# 쪽", 7, true},
		{"페이지 7", "페이지 #", 7, true},
		{"example.com 3/20", "example.com #/20", 3, true},
		{"3 / 20 acme", "# / 20 acme", 3, true},
		{"example.com 3/12", "", 0, false},
		{"v3/20", "", 0, false},
		{"3/20일", "", 0, false},
		{"제3조", "", 0, false},
		{"3.", "", 0, false},
		{"(3)", "", 0, false},
		{"2-3", "", 0, false},
		{"2026-01-02", "", 0, false},
		{"합계 1,200원", "", 0, false},
		{"step 3", "", 0, false},
		{"homepage", "", 0, false},
		{"", "", 0, false},
		{"99999999999999999999", "", 0, false},
	}
	for _, tc := range cases {
		shape, num, ok := pageNumber(tc.line, 20)
		if shape != tc.shape || num != tc.num || ok != tc.ok {
			t.Errorf("pageNumber(%q) = %q, %d, %v, want %q, %d, %v", tc.line, shape, num, ok, tc.shape, tc.num, tc.ok)
		}
	}
}
