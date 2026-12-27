package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// pdfOf 는 객체 1..n 으로 된 PDF 다. 첫 객체가 Catalog 다.
func pdfOf(objects ...string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")
	offsets := make([]int, 0, len(objects))
	for i, body := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

func streamOf(content string) string {
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)
}

// headingsOf 는 문서를 읽어 쪽마다의 제목 줄을 차례로 돌려준다.
func headingsOf(t *testing.T, data []byte) string {
	t.Helper()
	doc, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	pages, err := doc.Pages()
	if err != nil {
		t.Fatalf("Pages: %v", err)
	}
	return headingLinesOf(doc.pageTexts(pages))
}

func headingLinesOf(pages []pageText) string {
	style := documentStyle(pages)
	var out []string
	for _, p := range pages {
		for _, line := range strings.Split(p.markdown(style), "\n") {
			if strings.HasPrefix(line, "#") {
				out = append(out, line)
			}
		}
	}
	return strings.Join(out, "\n")
}

// 쪽마다 같은 자리에 작게 되풀이되는 굵은 줄은 머리말이다. 한 번만 나오는 줄은 제목이다.
func TestPAE_PDF_RunningHeader_Spec(t *testing.T) {
	pages := make([]pageText, 4)
	for i := range pages {
		pages[i].runs = append(prose("Body", 72, 680, 12), boldAt(fmt.Sprintf("%d Annual Report", i+1), 72, 760, 10))
	}
	pages[2].runs = append(pages[2].runs, boldAt("Findings", 72, 720, 10))
	pages[3].runs[len(pages[3].runs)-1] = boldAt("Closing Remarks", 72, 760, 10)
	(&Document{}).addHints(pages)
	wantText(t, headingLinesOf(pages), "### Findings\n### Closing Remarks")
}

// 두 줄로 나뉜 제목은 하나로 잇고, 이웃한 다른 제목은 나눈다.
func TestPAE_PDF_HeadingGroup_Spec(t *testing.T) {
	cases := []struct {
		name  string
		lines []TextRun
		want  string
	}{
		{"wrapped", []TextRun{boldAt("Measuring the Effects", 72, 740, 14), boldAt("of Long Titles", 72, 723, 14)}, "## Measuring the Effects of Long Titles"},
		{"loosely wrapped", []TextRun{boldAt("Measuring the Effects", 72, 750, 14), boldAt("of Long Titles", 72, 720, 14)}, "## Measuring the Effects of Long Titles"},
		{"numbered neighbours", []TextRun{boldAt("3 Methods", 72, 740, 14), boldAt("3.1 Data", 72, 723, 14)}, "## 3 Methods\n## 3.1 Data"},
		{"a wider gap", []TextRun{boldAt("Annual Report", 72, 757, 14), boldAt("of the Board", 72, 741, 14), boldAt("Summary", 72, 717, 14)}, "## Annual Report of the Board\n## Summary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantText(t, headingLinesOf([]pageText{{runs: append(tc.lines, prose("Body", 72, 680, 12)...)}}), tc.want)
		})
	}
}

// 본문과 모양이 같아도 홀로 선 장의 이름은 제목이다.
func TestPAE_PDF_PlainChapter_Spec(t *testing.T) {
	cases := []struct {
		text string
		gap  float64
		want string
	}{
		{"CHAPTER 1.", 30, "## CHAPTER 1."},
		{"Appendix B. Sample Forms", 30, "## Appendix B. Sample Forms"},
		{"제2장 총칙", 30, "## 제2장 총칙"},
		{"제3절 적용 범위", 30, "### 제3절 적용 범위"},
		{"CHAPTER 1.", 12, ""},
		{"제2장에서는 용어를 정한다", 30, ""},
		{"Section 3 describes the method", 30, ""},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s gap %v", tc.text, tc.gap), func(t *testing.T) {
			runs := prose("Before", 72, 740, 6)
			y := runs[len(runs)-1].Y - tc.gap
			runs = append(append(runs, at(tc.text, 72, y, 10)), prose("After", 72, y-tc.gap, 6)...)
			wantText(t, headingLinesOf([]pageText{{runs: runs}}), tc.want)
		})
	}
}

// 쪽 번호가 붙은 차례의 항목은 굵어도 제목이 아니다.
func TestPAE_PDF_ContentsLine_Spec(t *testing.T) {
	runs := []TextRun{boldAt("Contents", 72, 740, 14)}
	for i, title := range []string{"1 Introduction", "2 Approach", "References"} {
		y := 700 - float64(i)*24
		runs = append(runs, boldAt(title, 72, y, 10), boldAt(fmt.Sprint(3*i+2), 500, y, 10))
	}
	wantText(t, headingLinesOf([]pageText{{runs: append(runs, prose("Body", 72, 600, 12)...)}}), "## Contents")
}

// 여백에 세로로 쓴 글은 본문 줄에 섞이지 않고 한 줄로 남는다.
func TestPAE_PDF_TurnedMargin_Spec(t *testing.T) {
	stream := show("First line of the body", 72, 700) + show("Second line of the body", 72, 686) +
		"BT /F1 20 Tf 0 1 -1 0 40 650 Tm (Stamp) Tj ( 2026) Tj ET\n"
	wantText(t, pageOf(drawn(stream, Dict{})), "First line of the body\nSecond line of the body\nStamp 2026\n")
}

// bodyText 는 본문 여섯 줄을 y 아래로 찍는 콘텐츠다.
func bodyText(y int) string {
	var b strings.Builder
	for i := range 6 {
		b.WriteString(show(fmt.Sprintf("running text of the body %d", i), 72, y-12*i))
	}
	return b.String()
}

// 북마크와 글이 같은 줄은 본문과 모양이 같아도 제목이고, 단계는 북마크의 깊이다.
func TestPAE_PDF_BookmarkHeading_Spec(t *testing.T) {
	first := bodyText(740) + show("Scope", 72, 660) + bodyText(640) + show("Scope", 72, 500)
	second := show("2.1 Terms", 72, 740) + show("Terms", 72, 720) + bodyText(700) + show("Long bookmark", 72, 600) + show("title", 72, 588) + bodyText(560)
	const page = "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R >>"
	data := pdfOf(
		"<< /Type /Catalog /Pages 2 0 R /Outlines 7 0 R /Names << /Dests << /Names [(terms) << /D [4 0 R /Fit] >>] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		fmt.Sprintf(page, 5), fmt.Sprintf(page, 6), streamOf(first), streamOf(second),
		"<< /First 8 0 R /Last 10 0 R >>",
		"<< /Title (Scope) /Dest [3 0 R /Fit] /Next 9 0 R >>",
		"<< /Title (2 Definitions) /First 11 0 R /Next 10 0 R >>",
		"<< /Title (Long bookmark title) >>",
		"<< /Title (2.1 Terms) /A << /S /GoTo /D (terms) >> >>",
	)
	wantText(t, headingsOf(t, data), "# Scope\n## 2.1 Terms\n# Long bookmark title")
}

// 구조 태그가 있으면 그 단계를 쓰고, 표의 칸과 차례의 항목은 굵어도 제목이 아니다.
func TestPAE_PDF_StructureHeading_Spec(t *testing.T) {
	tagged := func(id int, tag, content string) string {
		return fmt.Sprintf("/%s << /MCID %d >> BDC\n%sEMC\n", tag, id, content)
	}
	big := func(text string, y int) string {
		return strings.Replace(show(text, 72, y), " 10 Tf", " 16 Tf", 1)
	}
	content := tagged(0, "Heading2", show("Tagged as a", 72, 740)+show("heading", 72, 728)) +
		tagged(1, "H3", show("Next tagged heading", 72, 716)) +
		tagged(2, "P", bodyText(690)) +
		tagged(3, "TD", big("Large cell", 600)) +
		tagged(4, "TOCI", big("Contents entry", 570)) +
		tagged(5, "H1", show("A sentence tagged by mistake.", 72, 540)) +
		tagged(6, "P", bodyText(510)+bodyText(420))
	data := pdfOf(
		"<< /Type /Catalog /Pages 2 0 R /StructTreeRoot 5 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /StructParents 0 >>",
		streamOf(content),
		"<< /Type /StructTreeRoot /RoleMap << /Heading2 /H2 >> /ParentTree << /Kids [<< /Limits [0 0] /Nums [0 6 0 R] >>] >> >>",
		"[7 0 R 8 0 R 9 0 R 10 0 R 11 0 R 12 0 R 9 0 R]",
		"<< /S /Heading2 /P 5 0 R >>",
		"<< /S /H3 /P 5 0 R >>",
		"<< /S /P /P 5 0 R >>",
		"<< /S /TD /P 5 0 R >>",
		"<< /S /TOCI /P 5 0 R >>",
		"<< /S /H1 /P 5 0 R >>",
	)
	wantText(t, headingsOf(t, data), "## Tagged as a heading\n### Next tagged heading")
}
