package docir

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
)

func TestAnalyzeLayoutAndRenderPreview(t *testing.T) {
	pngData := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	doc := &Document{
		Sections: []Section{
			{
				Name:    "section0",
				Header:  "테스트 머리말",
				Footer:  "테스트 꼬리말",
				PageNum: true,
				Blocks: []Block{
					{
						PageHiding: &PageHiding{HideHeader: true, HideFooter: true, HidePageNum: true},
						Paragraph:  &Paragraph{Text: "표지 제목", Heading: 1, ParaStyle: &ParaStyle{Align: "center"}},
					},
					{
						PageBreak: true,
						Paragraph: &Paragraph{
							Text: "일반 굵게 기울임 밑줄 {{미치환}}",
							Runs: []TextRun{
								{Text: "일반 "},
								{Text: "굵게 ", CharStyle: &CharStyle{Bold: true}},
								{Text: "기울임 ", CharStyle: &CharStyle{Italic: true}},
								{Text: "밑줄 ", CharStyle: &CharStyle{Underline: true}},
								{Text: "{{미치환}}"},
							},
						},
					},
					{
						Table: &Table{
							Rows: 2, Cols: 2,
							Cells: []Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Width: 30000, Text: "A", BgColor: "#D9E2F3"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Width: 30000, Text: "B"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 2, Width: 60000, Text: "병합 셀"},
							},
						},
					},
					{Image: &Image{Format: "png", Data: pngData, Width: 10000, Height: 6000}},
					{Image: &Image{Format: "png", Data: nil}},
				},
			},
			{Name: "section1"},
		},
	}

	svgs, report := RenderPreviewSVGs(doc)
	if report.EstimatedPages < 3 || len(svgs) != report.EstimatedPages {
		t.Fatalf("unexpected page count: est=%d svgs=%d", report.EstimatedPages, len(svgs))
	}
	if !report.Pages[0].HeaderHidden || !report.Pages[0].PageNumHidden {
		t.Errorf("page 0 hiding flags missing: %+v", report.Pages[0])
	}
	codes := map[string]bool{}
	for _, iss := range report.Issues {
		codes[iss.Code] = true
	}
	for _, want := range []string{"unreplaced_placeholder", "table_width_overflow", "empty_image", "empty_section"} {
		if !codes[want] {
			t.Errorf("missing expected layout issue %q in %+v", want, report.Issues)
		}
	}

	// Verify every generated SVG is well-formed XML.
	for i, svg := range svgs {
		dec := xml.NewDecoder(bytes.NewReader([]byte(svg)))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("page %d SVG malformed XML: %v\n%s", i+1, err, svg)
			}
		}
	}
	if !strings.Contains(svgs[1], "data:image/png;base64,") {
		t.Errorf("embedded PNG data URI missing in page 2 SVG")
	}

	html := RenderPreviewHTML("테스트", svgs, report)
	if !strings.Contains(html, "not_verified") || !strings.Contains(html, "unreplaced_placeholder") {
		t.Errorf("preview HTML missing expected status or issue details")
	}
}

func TestPreviewMultiLineRunsAndPNG(t *testing.T) {
	// Build a valid 2x2 PNG image to embed in the preview test.
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetRGBA(1, 1, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	var imgBuf bytes.Buffer
	if err := png.Encode(&imgBuf, src); err != nil {
		t.Fatal(err)
	}

	longText := strings.Repeat("가나다라마바사아자차카타파하 ", 6)
	doc := &Document{
		Sections: []Section{{
			Name:    "section0",
			Header:  "헤더",
			Footer:  "푸터",
			PageNum: true,
			Blocks: []Block{
				{Paragraph: &Paragraph{Text: "인용문입니다", Kind: ParaQuote}},
				{Paragraph: &Paragraph{
					Text: longText + "끝",
					Runs: []TextRun{
						{Text: longText, CharStyle: &CharStyle{Bold: true, Color: "#1D4ED8"}},
						{Text: "끝", CharStyle: &CharStyle{Italic: true, Underline: true}},
					},
				}},
				{Table: &Table{
					Rows: 1, Cols: 2,
					Cells: []Cell{
						{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "중앙", VertAlign: "middle", BgColor: "#E2E8F0", Border: "thick",
							Paragraphs: []Paragraph{{Text: "중앙", CharStyle: &CharStyle{Bold: true}, ParaStyle: &ParaStyle{Align: "center"}}}},
						{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "테두리없음", Border: "none"},
					},
				}},
				{Image: &Image{Format: "png", Data: imgBuf.Bytes(), Width: 4000, Height: 4000}},
			},
		}},
	}

	svgs, _ := RenderPreviewSVGs(doc)
	if len(svgs) != 1 {
		t.Fatalf("expected 1 SVG page, got %d", len(svgs))
	}
	if !strings.Contains(svgs[0], "<tspan") || !strings.Contains(svgs[0], `text-decoration="underline"`) {
		t.Errorf("multi-line runs should preserve tspan styles in SVG")
	}
	if !strings.Contains(svgs[0], `fill="#94A3B8"`) {
		t.Errorf("quote accent bar missing in SVG")
	}
	if !strings.Contains(svgs[0], `stroke-width="1.2"`) || !strings.Contains(svgs[0], `text-anchor="middle"`) {
		t.Errorf("table cell border/alignment missing in SVG")
	}

	pngs, rep := RenderPreviewPNGs(doc)
	if len(pngs) != 1 || rep.EstimatedPages != 1 {
		t.Fatalf("expected 1 PNG page, got len=%d est=%d", len(pngs), rep.EstimatedPages)
	}
	decoded, err := png.Decode(bytes.NewReader(pngs[0]))
	if err != nil {
		t.Fatalf("RenderPreviewPNGs produced invalid PNG: %v", err)
	}
	if decoded.Bounds().Dx() < 100 || decoded.Bounds().Dy() < 100 {
		t.Fatalf("unexpected PNG dimensions: %v", decoded.Bounds())
	}
}
