package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"narak/internal/docir"
)

func slideDoc() *docir.Document {
	land := &docir.PageDef{Width: 96000, Height: 54000, Landscape: true}
	return &docir.Document{
		Title: "분기 보고",
		Sections: []docir.Section{
			{
				PageDef: land, PageNum: true, Footer: "내부용",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "한글 제목 Title", Heading: 1}},
					{Paragraph: &docir.Paragraph{Text: "본문 문단입니다 with English (parens) \\ 100% 검토·승인 “따옴표” — 끝"}},
					{Paragraph: &docir.Paragraph{Text: "- 첫 항목", Kind: docir.ParaList}},
					{Paragraph: &docir.Paragraph{Text: "1. 번호 항목", Kind: docir.ParaList, Level: 1}},
					{Paragraph: &docir.Paragraph{Text: "인용 문장", Kind: docir.ParaQuote}},
					{Paragraph: &docir.Paragraph{Text: "func main() {\n    println(\"hi\")\n}", Kind: docir.ParaCode, Lang: "go"}},
				},
			},
			{
				PageDef: land, PageNum: true,
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "표 장", Heading: 2}},
					{Table: &docir.Table{Rows: 2, Cols: 2, Cells: []docir.Cell{
						{Row: 0, Col: 0, Text: "이름"}, {Row: 0, Col: 1, Text: "값"},
						{Row: 1, Col: 0, Text: "가"}, {Row: 1, Col: 1, Text: "1"},
					}}},
				},
			},
		},
	}
}

func TestPAERoundTrip_PDFSlides(t *testing.T) {
	if err := docir.VerifyRoundTrip(Codec{}, slideDoc()); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestPDFPagesAndText(t *testing.T) {
	b, err := (Codec{}).Encode(slideDoc())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("/MediaBox [0 0 960 540]")) {
		t.Fatal("landscape 16:9 page size missing")
	}
	for _, want := range []string{"/HYGoThic-Medium", "/UniKS-UTF16-H", "/Helvetica", "/Courier", "/NarakIR", "/Title <FEFF"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Fatalf("missing %s", want)
		}
	}
	text := extractText(t, b)
	for _, want := range []string{"한글 제목", "Title", "본문 문단입니다", "(parens)", "첫 항목", "번호 항목", "인용 문장", "검토", "·", "“", "따옴표", "”", "—", "println", "이름", "값", "내부용"} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered text lacks %q:\n%s", want, text)
		}
	}
	pdoc, _ := Open(b)
	pages, err := pdoc.Pages()
	if err != nil || len(pages) != 2 {
		t.Fatalf("pages %d err %v, want 2 (one per section)", len(pages), err)
	}
}

func TestPDFPaginatesLongText(t *testing.T) {
	long := strings.Repeat("긴 문단 long paragraph 를 여러 쪽에 나눠 씁니다. ", 400)
	doc := &docir.Document{Sections: []docir.Section{{Blocks: []docir.Block{{Paragraph: &docir.Paragraph{Text: long}}}}}}
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	pdoc, _ := Open(b)
	pages, _ := pdoc.Pages()
	if len(pages) < 3 {
		t.Fatalf("pages %d, want long text split over several A4 pages", len(pages))
	}
}

func TestPDFImages(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	m.Set(1, 1, color.NRGBA{R: 255, A: 128})
	var pngBuf, jpgBuf bytes.Buffer
	if err := png.Encode(&pngBuf, m); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpgBuf, m, nil); err != nil {
		t.Fatal(err)
	}
	doc := &docir.Document{Sections: []docir.Section{{Blocks: []docir.Block{
		{Image: &docir.Image{Format: "png", Data: pngBuf.Bytes()}},
		{Image: &docir.Image{Format: "jpg", Data: jpgBuf.Bytes(), Width: 30000, Height: 20000}},
		{Image: &docir.Image{Format: "gif", Data: []byte("GIF89a")}},
	}}}}
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(b, []byte("/Subtype /Image")); n != 2 {
		t.Fatalf("image objects %d, want 2 (png+jpg, gif skipped)", n)
	}
	for _, want := range []string{"/Filter /DCTDecode", "/Width 4 /Height 3", "/Im1 ", "/Im2 "} {
		if !bytes.Contains(b, []byte(want)) {
			t.Fatalf("missing %s", want)
		}
	}
}

func TestPDFEmptyDocument(t *testing.T) {
	b, err := (Codec{}).Encode(&docir.Document{})
	if err != nil {
		t.Fatal(err)
	}
	pdoc, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	if pages, _ := pdoc.Pages(); len(pages) != 1 {
		t.Fatalf("pages %d, want 1", len(pages))
	}
}

func TestWrapLine(t *testing.T) {
	lines := wrapText("aaaa bbbb cccc", textWidth("aaaa bbbb", 10, false)+0.1, 10, false, false)
	if strings.Join(lines, "|") != "aaaa bbbb|cccc" {
		t.Fatalf("got %q", lines)
	}
	lines = wrapText("가나다라마바", 25, 10, false, false)
	if strings.Join(lines, "|") != "가나|다라|마바" {
		t.Fatalf("got %q", lines)
	}
	lines = wrapText("  x\n\ny", 1000, 10, true, true)
	if strings.Join(lines, "|") != "  x||y" {
		t.Fatalf("got %q", lines)
	}
}

func extractText(t *testing.T, b []byte) string {
	t.Helper()
	pdoc, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := pdoc.Pages()
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, p := range pages {
		runs, err := pdoc.pageRuns(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range runs {
			sb.WriteString(r.Text)
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}
