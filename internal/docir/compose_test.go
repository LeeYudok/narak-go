package docir

import (
	"errors"
	"strings"
	"testing"
)

func TestComposePresets(t *testing.T) {
	t.Run("official", func(t *testing.T) {
		doc, err := Compose(ComposeSpec{
			Preset: PresetOfficial,
			Org:    "지원센터",
			Official: &OfficialMeta{
				Recipient:   "각 부서장",
				Via:         "팀장",
				Subject:     "협조 요청",
				Sender:      "지원센터장",
				Attachments: []string{"붙임1.hwpx"},
				Enforcement: "센터-1 (2027.01.02.)",
				Contact:     "02-0000-0000",
				Disclosure:  "공개",
				ShowEndMark: true,
			},
			Sections: []ComposeSection{{
				Blocks: []ComposeBlock{
					{Kind: "paragraph", Text: "본문 **강조** 내용"},
					{Kind: "list", Items: []string{"항목 1", "2. 항목 2"}},
					{Kind: "quote", Text: "인용 **내용**"},
					{Kind: "code", Lang: "txt", Text: "**코드 유지**"},
				},
			}},
		})
		if err != nil {
			t.Fatalf("Compose(official): %v", err)
		}
		sec := doc.Sections[0]
		if sec.PageNum {
			t.Errorf("official preset should default PageNum=false")
		}
		if sec.PageDef == nil || printableWidth(*sec.PageDef) != 48190 {
			t.Errorf("unexpected official PageDef: %+v", sec.PageDef)
		}
		foundEnd, foundCode := false, false
		for _, blk := range sec.Blocks {
			if blk.Paragraph != nil {
				if blk.Paragraph.Text == "끝." {
					foundEnd = true
				}
				if blk.Paragraph.Kind == ParaCode && blk.Paragraph.Text == "**코드 유지**" {
					foundCode = true
				}
			}
		}
		if !foundEnd || !foundCode {
			t.Fatalf("missing expected blocks: end=%v code=%v", foundEnd, foundCode)
		}
	})

	t.Run("summary with optional cover and callout", func(t *testing.T) {
		showPageNum := false
		doc, err := Compose(ComposeSpec{
			Preset:      PresetSummary,
			Title:       "요약 보고서",
			Subtitle:    "부제",
			Org:         "기획팀",
			Author:      "작성자",
			Date:        "2027.01.02.",
			ShowPageNum: &showPageNum,
			Cover:       &CoverSpec{Enabled: true, Category: "내부용"},
			Summary:     "핵심 **요약**",
			Sections: []ComposeSection{{
				Heading: "주요 내용",
				Blocks: []ComposeBlock{
					{Kind: "table", Table: &ComposeTable{
						Caption: "표 1",
						Headers: []string{"항목", "내용"},
						Rows:    [][]string{{"A", "**굵게**<br>일반"}},
					}},
					{Kind: "callout", Title: "참고", Text: "강조 **메모**"},
				},
			}},
		})
		if err != nil {
			t.Fatalf("Compose(summary): %v", err)
		}
		sec := doc.Sections[0]
		if sec.PageNum {
			t.Errorf("ShowPageNum=false was ignored")
		}
		if sec.Blocks[0].PageHiding == nil || !sec.Blocks[0].PageHiding.HidePageNum {
			t.Errorf("cover first block missing PageHiding")
		}
	})

	t.Run("plan without cover and custom page", func(t *testing.T) {
		doc, err := Compose(ComposeSpec{
			Preset:    PresetPlan,
			Title:     "추진 계획",
			Org:       "센터",
			Author:    "담당자",
			Date:      "2027.01.02.",
			DocNumber: "P-1",
			Cover:     &CoverSpec{Enabled: false},
			Page: &PageSpec{
				WidthMM: 210, HeightMM: 297,
				MarginLeft: 15, MarginRight: 15,
				MarginTop: 15, MarginBottom: 15,
				HeaderMargin: 8, FooterMargin: 8,
			},
			Sections: []ComposeSection{{
				Heading:   "1장",
				PageBreak: true,
				Blocks: []ComposeBlock{
					{Kind: "heading", Level: 2, Text: "소제목"},
					{Kind: "page_break"},
					{Kind: "paragraph", Align: "center", Text: "가운데 문단"},
				},
			}},
		})
		if err != nil {
			t.Fatalf("Compose(plan): %v", err)
		}
		sec := doc.Sections[0]
		if !sec.PageNum || sec.Header != "추진 계획" || sec.Footer != "센터" {
			t.Errorf("unexpected plan running controls: pageNum=%v header=%q footer=%q", sec.PageNum, sec.Header, sec.Footer)
		}
		if sec.Blocks[0].PageHiding != nil {
			t.Errorf("cover disabled but PageHiding was emitted")
		}
		if !sec.Blocks[0].PageBreak {
			t.Errorf("section PageBreak not preserved")
		}
	})

	t.Run("plan default cover auto meta", func(t *testing.T) {
		doc, err := Compose(ComposeSpec{
			Preset:    PresetPlan,
			Title:     "기본 표지 계획",
			Org:       "기관",
			Author:    "작성자",
			Date:      "2027.01.02.",
			DocNumber: "2027-01",
			Summary:   "요약",
		})
		if err != nil {
			t.Fatalf("Compose(plan auto cover): %v", err)
		}
		sec := doc.Sections[0]
		if sec.Blocks[0].PageHiding == nil || !sec.Blocks[0].PageHiding.HideHeader {
			t.Fatalf("expected cover PageHiding")
		}
		foundBreak := false
		for _, blk := range sec.Blocks {
			if blk.PageBreak {
				foundBreak = true
			}
		}
		if !foundBreak {
			t.Fatalf("expected PageBreak before body after cover")
		}
	})
}

func TestComposeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec ComposeSpec
		want ComposeErrKind
	}{
		{"invalid preset", ComposeSpec{Preset: "memo"}, ComposeErrInvalidPreset},
		{"negative page margin", ComposeSpec{Preset: PresetSummary, Title: "T", Summary: "S", Page: &PageSpec{MarginLeft: -1}}, ComposeErrInvalidLayout},
		{"zero printable width", ComposeSpec{Preset: PresetSummary, Title: "T", Summary: "S", Page: &PageSpec{WidthMM: 100, MarginLeft: 60, MarginRight: 60}}, ComposeErrInvalidLayout},
		{"zero printable height", ComposeSpec{Preset: PresetSummary, Title: "T", Summary: "S", Page: &PageSpec{HeightMM: 100, MarginTop: 60, MarginBottom: 60}}, ComposeErrInvalidLayout},
		{"official missing subject", ComposeSpec{Preset: PresetOfficial, Official: &OfficialMeta{Recipient: "A"}, Sections: []ComposeSection{{Blocks: []ComposeBlock{{Text: "x"}}}}}, ComposeErrMissingRequired},
		{"official missing recipient", ComposeSpec{Preset: PresetOfficial, Title: "S", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Text: "x"}}}}}, ComposeErrMissingRequired},
		{"official missing body", ComposeSpec{Preset: PresetOfficial, Title: "S", Official: &OfficialMeta{Recipient: "A"}}, ComposeErrMissingRequired},
		{"summary missing title", ComposeSpec{Preset: PresetSummary, Summary: "S"}, ComposeErrMissingRequired},
		{"summary missing body", ComposeSpec{Preset: PresetSummary, Title: "T"}, ComposeErrMissingRequired},
		{"bad section level", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Level: 7, Blocks: []ComposeBlock{{Text: "x"}}}}}, ComposeErrInvalidBlock},
		{"bad block kind", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Kind: "video"}}}}}, ComposeErrInvalidBlock},
		{"bad heading level", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Kind: "heading", Level: 9, Text: "h"}}}}}, ComposeErrInvalidBlock},
		{"empty list", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Kind: "list"}}}}}, ComposeErrInvalidBlock},
		{"nil table", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Kind: "table"}}}}}, ComposeErrInvalidBlock},
		{"empty table", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Kind: "table", Table: &ComposeTable{}}}}}}, ComposeErrInvalidTable},
		{"col_weights mismatch", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Table: &ComposeTable{Headers: []string{"A", "B"}, ColWeights: []int{1}}}}}}}, ComposeErrInvalidTable},
		{"col_weights non-positive", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Table: &ComposeTable{Headers: []string{"A", "B"}, ColWeights: []int{1, 0}}}}}}}, ComposeErrInvalidTable},
		{"negative cell index", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Table: &ComposeTable{Cells: []ComposeCell{{Row: -1, Col: 0, Text: "x"}}}}}}}}, ComposeErrInvalidTable},
		{"overlapping cells", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Table: &ComposeTable{Cells: []ComposeCell{{Row: 0, Col: 0, ColSpan: 2, Text: "a"}, {Row: 0, Col: 1, Text: "b"}}}}}}}}, ComposeErrInvalidTable},
		{"cell overlaps header", ComposeSpec{Preset: PresetSummary, Title: "T", Sections: []ComposeSection{{Blocks: []ComposeBlock{{Table: &ComposeTable{Headers: []string{"A"}, Cells: []ComposeCell{{Row: 0, Col: 0, Text: "b"}}}}}}}}, ComposeErrInvalidTable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compose(tc.spec)
			var ce *ComposeError
			if !errors.As(err, &ce) {
				t.Fatalf("err = %v, want *ComposeError", err)
			}
			if ce.Kind != tc.want {
				t.Errorf("kind = %d, want %d (%s)", ce.Kind, tc.want, ce.Error())
			}
			if !strings.Contains(ce.Error(), "docir compose:") {
				t.Errorf("unexpected error string: %q", ce.Error())
			}
		})
	}
}
