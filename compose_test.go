package narak_test

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/internal/docir"
	"narak/internal/hwpx"
)

func composeTestSpecs() []narak.ComposeSpec {
	return []narak.ComposeSpec{
		{
			Preset: narak.PresetOfficial,
			Org:    "디지털문서지원센터",
			Official: &narak.OfficialMeta{
				Recipient:   "각 부서장",
				Via:         "기획조정팀장",
				Subject:     "문서 표준화 점검 협조 요청",
				Sender:      "디지털문서지원센터장",
				Attachments: []string{"점검표 1부."},
				Enforcement: "센터-104 (2027.01.02.)",
				Contact:     "홍길동 (02-0000-0000)",
				Disclosure:  "공개",
				ShowEndMark: true,
			},
			Sections: []narak.ComposeSection{{
				Blocks: []narak.ComposeBlock{
					{Kind: "paragraph", Text: "1. **표준화 점검**을 요청합니다."},
					{Kind: "table", Table: &narak.ComposeTable{
						Caption:    "일정표",
						Headers:    []string{"구분", "일정"},
						Rows:       [][]string{{"제출", "2027.01.20."}},
						ColWeights: []int{30, 70},
						Aligns:     []string{"center", "left"},
					}},
				},
			}},
		},
		{
			Preset:   narak.PresetSummary,
			Title:    "문서 자동화 현황 요약보고",
			Subtitle: "2027년 1분기",
			Org:      "문서기술팀",
			Author:   "김철수",
			Date:     "2027.01.02.",
			Summary:  "핵심 **성과 요약**",
			Sections: []narak.ComposeSection{{
				Heading: "주요 성과",
				Blocks: []narak.ComposeBlock{
					{Kind: "list", Items: []string{"**굵게** 항목", "코드 `**유지**`"}},
					{Kind: "table", Table: &narak.ComposeTable{
						Headers: []string{"영역", "상태"},
						Rows:    [][]string{{"편집", "**지원**<br>정상"}},
					}},
				},
			}},
		},
		{
			Preset:    narak.PresetPlan,
			Title:     "공공문서 품질 고도화 계획보고",
			Subtitle:  "단계별 추진 계획",
			Org:       "디지털문서지원센터",
			Author:    "문서기술팀",
			Date:      "2027.01.02.",
			DocNumber: "계획-2027-01",
			Summary:   "**조판 계약** 표준화 목표",
			Sections: []narak.ComposeSection{
				{
					Heading: "Ⅰ. 배경",
					Blocks:  []narak.ComposeBlock{{Kind: "paragraph", Text: "품질 관리 기준 수립"}},
				},
				{
					Heading:   "Ⅱ. 일정 및 예산",
					PageBreak: true,
					Blocks: []narak.ComposeBlock{
						{Kind: "table", Table: &narak.ComposeTable{
							ColWeights: []int{25, 50, 25},
							Cells: []narak.ComposeCell{
								{Row: 0, Col: 0, Text: "단계", Bold: true, Align: "center", BgColor: "#D9E2F3"},
								{Row: 0, Col: 1, Text: "과제", Bold: true, Align: "center", BgColor: "#D9E2F3"},
								{Row: 0, Col: 2, Text: "예산", Bold: true, Align: "center", BgColor: "#D9E2F3"},
								{Row: 1, Col: 0, RowSpan: 2, Text: "1단계", Bold: true, Align: "center", VertAlign: "center"},
								{Row: 1, Col: 1, Text: "**조판** 구현"},
								{Row: 1, Col: 2, Text: "10,000", Align: "right"},
								{Row: 2, Col: 1, Text: "구조 검사"},
								{Row: 2, Col: 2, Text: "5,000", Align: "right"},
								{Row: 3, Col: 0, ColSpan: 2, Text: "합계", Bold: true, Align: "center", BgColor: "#F2F5F9"},
								{Row: 3, Col: 2, Text: "15,000", Bold: true, Align: "right", BgColor: "#F2F5F9"},
							},
						}},
					},
				},
			},
		},
	}
}

func TestComposeHWPXRoundTripAndWrite(t *testing.T) {
	dir := t.TempDir()
	for _, spec := range composeTestSpecs() {
		t.Run(string(spec.Preset), func(t *testing.T) {
			doc, err := narak.Compose(spec)
			if err != nil {
				t.Fatalf("Compose: %v", err)
			}
			if err := docir.VerifyRoundTrip(hwpx.Codec{}, doc); err != nil {
				t.Fatalf("HWPX round-trip failed for %s: %v", spec.Preset, err)
			}

			for _, ext := range []string{".hwpx", ".hwp"} {
				out := filepath.Join(dir, string(spec.Preset)+ext)
				if err := narak.WriteComposed(out, spec); err != nil {
					t.Fatalf("WriteComposed(%s): %v", ext, err)
				}
				raw, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				rep, err := narak.InspectHWP(raw)
				if err != nil {
					t.Fatalf("InspectHWP(%s): %v", ext, err)
				}
				if !rep.StructureOK || rep.Sections == 0 || rep.PageReview != "not_verified" || rep.HancomCompat != "not_verified" {
					t.Fatalf("unexpected report: %+v", rep)
				}
				md, err := narak.ToMarkdown(out)
				if err != nil || strings.TrimSpace(md) == "" {
					t.Fatalf("ToMarkdown(%s): %q, %v", ext, md, err)
				}
				if ext == ".hwpx" && spec.Preset == narak.PresetPlan {
					zr, err := zip.OpenReader(out)
					if err != nil {
						t.Fatal(err)
					}
					defer zr.Close()
					var headerXML, secXML string
					for _, f := range zr.File {
						if f.Name == "Contents/header.xml" || f.Name == "Contents/section0.xml" {
							rc, err := f.Open()
							if err != nil {
								t.Fatal(err)
							}
							b, err := io.ReadAll(rc)
							rc.Close()
							if err != nil {
								t.Fatal(err)
							}
							if f.Name == "Contents/header.xml" {
								headerXML = string(b)
							} else {
								secXML = string(b)
							}
						}
					}
					for _, want := range []string{"<hp:pageHiding ", `pageBreak="1"`, "<hp:pageNum ", "<hp:header ", "<hp:footer ", `colSpan="2"`, `rowSpan="2"`} {
						if !strings.Contains(secXML, want) {
							t.Errorf("plan section0.xml missing %q", want)
						}
					}
					if !strings.Contains(headerXML, "<hh:bold/>") {
						t.Errorf("plan header.xml missing <hh:bold/>")
					}
				}
			}
		})
	}
}

func TestInspectHWP_Errors(t *testing.T) {
	rep, err := narak.InspectHWP([]byte("not an hwp document"))
	if err == nil || rep.StructureOK || rep.PageReview != "not_verified" || rep.HancomCompat != "not_verified" {
		t.Fatalf("non-HWP input: rep=%+v err=%v", rep, err)
	}
	rep, err = narak.InspectHWP([]byte{'P', 'K', 3, 4, 0, 0})
	if err == nil || rep.StructureOK {
		t.Fatalf("corrupt zip input: rep=%+v err=%v", rep, err)
	}
}
