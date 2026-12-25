package hwp

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_HWP(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go 바이너리 HWP 라운드트립 테스트"}},
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "값"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상태"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "정상"},
							},
						},
					},
					{Paragraph: &docir.Paragraph{Text: "두 번째 본문 문단"}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestPAERoundTrip_HWP_MergedCells(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 3,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Text: "병합 헤더"},
								{Row: 0, Col: 2, RowSpan: 2, ColSpan: 1, Text: "세로 병합"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "좌"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "우"},
							},
						},
					},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE merged-cell round-trip failed: %v", err)
	}
}

func TestWriteMarkdownFile_HWP(t *testing.T) {
	md := "# HWP 바이너리 제목\n\n본문입니다.\n\n| 키 | 값 |\n| --- | --- |\n| k1 | v1 |\n"
	out := filepath.Join(t.TempDir(), "out.hwp")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	doc, err := OpenFile(out)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if len(doc.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(doc.Sections))
	}
}

// TestPAE_HWP_EmptyTableRows_Spec pins #60: blank form rows must survive
// rendering in their original positions, even when every data row is blank.
func TestPAE_HWP_EmptyTableRows_Spec(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows string
		want string
	}{
		{"blank form", "| | |\n| | |\n", "|||\n|||\n"},
		{"partially filled form", "| | |\n| A | B |\n| | |\n", "|||\n|A|B|\n|||\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "form.hwp")
			if err := WriteMarkdownFile(path, "| 항목 | 값 |\n| --- | --- |\n"+tc.rows); err != nil {
				t.Fatalf("WriteMarkdownFile: %v", err)
			}
			doc, err := OpenFile(path)
			if err != nil {
				t.Fatalf("OpenFile: %v", err)
			}
			var md bytes.Buffer
			if err := Render(&md, doc); err != nil {
				t.Fatalf("Render: %v", err)
			}
			const header = "|항목|값|\n|---|---|\n"
			_, rows, found := strings.Cut(md.String(), header)
			if want := tc.want + "\n"; !found || rows != want {
				t.Errorf("Markdown = %q, want table %q", md.String(), header+want)
			}
		})
	}
}

// TestPAE_HWP_ControlCharsPageDef_Spec pins #9. Before the fix the encoder
// wrote a tab as one raw unit, which DecodeParaText rejects as an unclosed
// eight-unit control ("control 9 ... is not closed by itself"), and it always
// wrote the template's default A4 PAGE_DEF and no page-number control.
func TestPAE_HWP_ControlCharsPageDef_Spec(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			PageDef: &docir.PageDef{
				Width: 59528, Height: 84188,
				MarginLeft: 5669, MarginRight: 5669, MarginTop: 4251, MarginBottom: 4251,
				HeaderMargin: 2834, FooterMargin: 2834, Landscape: true,
			},
			PageNum: true,
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "본문"}},
				{Table: &docir.Table{Rows: 1, Cols: 2, Cells: []docir.Cell{
					{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "가"},
					{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "다"},
				}}},
			},
		}},
	}
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Tabs, line breaks and 묶음 빈칸 are written as HWP controls. The decoder
	// reads them back and, by design (docText), flattens them to spaces.
	for _, tc := range []struct{ in, want string }{
		{"항목\t값\t비고", "항목 값 비고"},
		{"첫 줄\n둘째 줄", "첫 줄 둘째 줄"},
		{"묶음\u00a0빈칸", "묶음 빈칸"},
	} {
		in := &docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
			{Paragraph: &docir.Paragraph{Text: tc.in}},
		}}}}
		b, err := Codec{}.Encode(in)
		if err != nil {
			t.Fatalf("encode %q: %v", tc.in, err)
		}
		got, err := Codec{}.Decode(b)
		if err != nil {
			t.Fatalf("decode %q: %v", tc.in, err)
		}
		if n := len(got.Sections[0].Blocks); n != 1 {
			t.Fatalf("decode %q: %d blocks, want 1", tc.in, n)
		}
		if txt := got.Sections[0].Blocks[0].Paragraph.Text; txt != tc.want {
			t.Errorf("decode %q: text %q, want %q", tc.in, txt, tc.want)
		}
	}
}

// TestPAE_HWP_StylesImages_Spec pins #12. Before the fix the encoder wrote
// the golden DocInfo unchanged and every paragraph with character shape 0,
// so styles read back as nil, and it skipped image blocks, so real files
// lost blocks ("block count: got 54, want 57"). It also never wrote header
// or footer controls.
func TestPAE_HWP_StylesImages_Spec(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{R: 0x1F, G: 0x4E, B: 0x79, A: 0xFF})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}

	title := &docir.CharStyle{Font: "휴먼명조", SizePt: 13, Bold: true, Color: "#000000"}
	accent := &docir.CharStyle{Font: "맑은 고딕", SizePt: 10.5, Italic: true, Underline: true, Color: "#1F4E79"}
	body := &docir.CharStyle{Font: "함초롬바탕", SizePt: 10, Color: "#000000"}
	doc := &docir.Document{Sections: []docir.Section{{
		Name:    "section0",
		Header:  "기관 머리글",
		Footer:  "기밀 바닥글",
		PageNum: true,
		Blocks: []docir.Block{
			// Multi-run paragraph first: its spans follow the section
			// controls, so their positions must count those units.
			{Paragraph: &docir.Paragraph{
				Text:      "제목 강조 본문",
				CharStyle: title,
				ParaStyle: &docir.ParaStyle{Align: "center", LineSpacing: 180},
				Runs: []docir.TextRun{
					{Text: "제목 ", CharStyle: title},
					{Text: "강조", CharStyle: accent},
					{Text: " 본문", CharStyle: body},
				},
			}},
			{Paragraph: &docir.Paragraph{Text: "왼쪽 정렬 문단", CharStyle: accent,
				ParaStyle: &docir.ParaStyle{Align: "left", LineSpacing: 160, MarginLeft: 1000, MarginRight: 400, Indent: -500, SpaceBefore: 600, SpaceAfter: 200}}},
			{Paragraph: &docir.Paragraph{Text: "스타일 없는 문단"}},
			{Table: &docir.Table{Rows: 3, Cols: 2, Cells: []docir.Cell{
				{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "머리칸", BgColor: "#D9E2F3"},
				{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "테두리 없음", Border: "none"},
				{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "첫째 줄\n둘째 줄", Paragraphs: []docir.Paragraph{
					{Text: "첫째 줄", CharStyle: title},
					{Text: "둘째 줄", ParaStyle: &docir.ParaStyle{Align: "right", LineSpacing: 150}},
				}},
				{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "색과 무테", BgColor: "#FFF2CC", Border: "none"},
				// The decoder keeps a tab and a line break raw in the cell
				// Text but flattens them in the paragraph.
				{Row: 2, Col: 0, RowSpan: 1, ColSpan: 2, Text: "항목\t값\n다음 줄", Paragraphs: []docir.Paragraph{
					{Text: "항목 값 다음 줄", CharStyle: accent},
				}},
			}}},
			// The decoder appends a section's images after its other blocks.
			{Image: &docir.Image{Format: "png", Data: pngBuf.Bytes(), Width: 300, Height: 225}},
		},
	}}}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// 한글 opens the file only when ID_MAPPINGS counts every DocInfo entry.
	b, err := Codec{}.Encode(doc)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	d, err := Parse(b)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	count := map[uint16]uint32{}
	var idm []uint32
	Walk(d.DocInfo, func(r *Record) {
		count[r.Tag]++
		if r.Tag == TagIDMappings {
			for i := 0; i+4 <= len(r.Data); i += 4 {
				idm = append(idm, binary.LittleEndian.Uint32(r.Data[i:]))
			}
		}
	})
	if len(idm) < 14 {
		t.Fatalf("ID_MAPPINGS has %d counts, want >= 14", len(idm))
	}
	var faces uint32
	for _, n := range idm[1:8] {
		faces += n
	}
	for _, tc := range []struct {
		name      string
		got, want uint32
	}{
		{"BIN_DATA", count[TagBinData], idm[0]},
		{"FACE_NAME", count[TagFaceName], faces},
		{"BORDER_FILL", count[TagBorderFill], idm[8]},
		{"CHAR_SHAPE", count[TagCharShape], idm[9]},
		{"PARA_SHAPE", count[TagParaShape], idm[13]},
		{"BinData streams", uint32(len(d.BinData)), idm[0]},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %d records, ID_MAPPINGS says %d", tc.name, tc.got, tc.want)
		}
	}
	// 휴먼명조 and 맑은 고딕 join the template's face in each of the seven
	// language groups; three char shapes and three para shapes join
	// the template's one; three cell fills join the template's two.
	if want := []uint32{1, 3, 3, 3, 3, 3, 3, 3, 5}; !equalUint32s(idm[:9], want) {
		t.Errorf("ID_MAPPINGS[0:9] = %v, want %v", idm[:9], want)
	}
	if idm[9] != 4 || idm[13] != 4 {
		t.Errorf("char shapes %d, para shapes %d, want 4 and 4", idm[9], idm[13])
	}
}

func equalUint32s(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestPAE_HWP_EmptyParaNoParaText_Spec pins Hancom HWP 5.0's rule that an
// empty paragraph (char_count == 1, only CR) must not emit a PARA_TEXT record.
func TestPAE_HWP_EmptyParaNoParaText_Spec(t *testing.T) {
	doc := &docir.Document{Sections: []docir.Section{{
		Blocks: []docir.Block{{
			Table: &docir.Table{
				Rows: 1,
				Cols: 2,
				Cells: []docir.Cell{
					{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "제목"},
					{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: ""},
				},
			},
		}},
	}}}
	b, err := Codec{}.Encode(doc)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	d, err := Parse(b)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	Walk(d.Sections[0], func(r *Record) {
		if r.Tag != TagParaHeader {
			return
		}
		if len(r.Data) < 4 {
			return
		}
		nChars := uint32(r.Data[0]) | uint32(r.Data[1])<<8 | uint32(r.Data[2])<<16 | uint32(r.Data[3])<<24
		nChars &= 0x7FFFFFFF
		if nChars != 1 {
			return
		}
		for _, ch := range r.Children {
			if ch.Tag == TagParaText {
				t.Fatalf("empty paragraph (nChars=1) must not emit TagParaText")
			}
		}
	})
}
