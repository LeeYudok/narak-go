package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"narak/internal/docir"
)

// withHeaderAndSection returns an HWPX package built from an empty document
// whose Contents/header.xml has extraParaPr injected before </hh:paraProperties>
// (or replaced via editHeader) and whose Contents/section0.xml is body.
func withHeaderAndSection(t *testing.T, editHeader func(string) string, body string) []byte {
	t.Helper()
	base, err := (Codec{}).Encode(&docir.Document{})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "Contents/section0.xml" {
			sec := `<?xml version="1.0" encoding="UTF-8"?><hs:sec xmlns:hs="urn:hs" xmlns:hp="urn:hp">` + body + `</hs:sec>`
			if _, err := io.WriteString(w, sec); err != nil {
				t.Fatal(err)
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "Contents/header.xml" && editHeader != nil {
			data = []byte(editHeader(string(data)))
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestPAE_HWPX_ParaStyles_Spec keeps the paragraph shapes of a source HWPX
// (#119): alignment, percent line spacing, left/right margins, first-line and
// hanging indent, and spacing before/after survive round-trip in body
// paragraphs, blank paragraphs, and table cells, while role styles keep their
// own role paraPr without gaining a redundant ParaStyle.
func TestPAE_HWPX_ParaStyles_Spec(t *testing.T) {
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Text: "기본 문단"}},
		{Paragraph: &docir.Paragraph{Text: "왼쪽 정렬과 여백", ParaStyle: &docir.ParaStyle{
			Align: "left", LineSpacing: 130, MarginLeft: 1200, MarginRight: 400, Indent: 500, SpaceBefore: 600, SpaceAfter: 200,
		}}},
		{Paragraph: &docir.Paragraph{Text: "내어쓰기 문단", ParaStyle: &docir.ParaStyle{
			Align: "right", LineSpacing: 180, MarginLeft: 2000, Indent: -1000,
		}}},
		{Paragraph: &docir.Paragraph{Text: "배분 정렬", ParaStyle: &docir.ParaStyle{Align: "distribute"}}},
		{Paragraph: &docir.Paragraph{Blank: true, ParaStyle: &docir.ParaStyle{LineSpacing: 120, SpaceAfter: 300}}},
		{Paragraph: &docir.Paragraph{Text: "제목 역할", Heading: 1}},
		{Paragraph: &docir.Paragraph{Text: "가운데 제목", Heading: 1, ParaStyle: &docir.ParaStyle{Align: "center", SpaceBefore: 800}}},
		{Paragraph: &docir.Paragraph{Text: "- 목록 0", Kind: docir.ParaList, Level: 0}},
		{Paragraph: &docir.Paragraph{Text: "- 목록 1", Kind: docir.ParaList, Level: 1}},
		{Paragraph: &docir.Paragraph{Text: "- 목록 2", Kind: docir.ParaList, Level: 2}},
		{Paragraph: &docir.Paragraph{Text: "인용 문단", Kind: docir.ParaQuote}},
		{Paragraph: &docir.Paragraph{Text: "code()", Kind: docir.ParaCode}},
		{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{RowSpan: 1, ColSpan: 1,
			Paragraphs: []docir.Paragraph{
				{Text: "셀 가운데", ParaStyle: &docir.ParaStyle{Align: "center", LineSpacing: 140}},
				{Text: "셀 여백", ParaStyle: &docir.ParaStyle{MarginLeft: 300, SpaceBefore: 100, SpaceAfter: 100}},
			}}}}},
	}}}}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like header testing:
	// - paraPr 10: hp:switch prefers HwpUnitChar case (HWPUNIT + CHAR) over doubled default
	// - paraPr 11: hp:default only (2x stored values, including odd CHAR low bit)
	// - paraPr 12: bare hh:margin (2x stored) + FIXED lineSpacing (2x stored -> 750 HWPUNIT)
	// - paraPr 13: matches writer default (JUSTIFY, 160%, zero margins) -> nil ParaStyle
	extraPara := `` +
		`<hh:paraPr id="10" tabPrIDRef="0"><hh:align horizontal="CENTER" vertical="BASELINE"/>` +
		`<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">` +
		`<hh:margin><hc:intent value="-500" unit="HWPUNIT"/><hc:left value="100" unit="CHAR"/><hc:right value="200" unit="HWPUNIT"/><hc:prev value="300" unit="HWPUNIT"/><hc:next value="400" unit="HWPUNIT"/></hh:margin>` +
		`<hh:lineSpacing type="PERCENT" value="145" unit="HWPUNIT"/>` +
		`</hp:case><hp:default>` +
		`<hh:margin><hc:intent value="-1000" unit="HWPUNIT"/><hc:left value="201" unit="HWPUNIT"/><hc:right value="400" unit="HWPUNIT"/><hc:prev value="600" unit="HWPUNIT"/><hc:next value="800" unit="HWPUNIT"/></hh:margin>` +
		`<hh:lineSpacing type="PERCENT" value="145" unit="HWPUNIT"/>` +
		`</hp:default></hp:switch></hh:paraPr>` +
		`<hh:paraPr id="11" tabPrIDRef="0"><hh:align horizontal="LEFT" vertical="BASELINE"/>` +
		`<hp:switch><hp:default>` +
		`<hh:margin><hc:intent value="-1000" unit="HWPUNIT"/><hc:left value="201" unit="HWPUNIT"/><hc:right value="400" unit="HWPUNIT"/><hc:prev value="600" unit="HWPUNIT"/><hc:next value="800" unit="HWPUNIT"/></hh:margin>` +
		`<hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/>` +
		`</hp:default></hp:switch></hh:paraPr>` +
		`<hh:paraPr id="12" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/>` +
		`<hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="1600" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin>` +
		`<hh:lineSpacing type="FIXED" value="1500" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="13" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/>` +
		`<hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin>` +
		`<hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>`

	src := withHeaderAndSection(t, func(h string) string {
		// Also customize paraPr 0 to 130% to confirm non-default paraPr 0 is kept.
		h = strings.Replace(h, `<hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/>`, `<hh:lineSpacing type="PERCENT" value="130" unit="HWPUNIT"/>`, 2)
		return strings.Replace(h, `</hh:paraProperties>`, extraPara+`</hh:paraProperties>`, 1)
	}, ``+
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>커스텀 기본</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="10" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>스위치 우선</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="11" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>디폴트 전용</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="12" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>고정 줄간격</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="13" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>기본과 동일</hp:t></hp:run></hp:p>`)

	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []*docir.ParaStyle{
		{LineSpacing: 130},
		{Align: "center", LineSpacing: 145, MarginLeft: 500, MarginRight: 200, Indent: -500, SpaceBefore: 300, SpaceAfter: 400},
		{Align: "left", MarginLeft: 500, MarginRight: 200, Indent: -500, SpaceBefore: 300, SpaceAfter: 400},
		{MarginLeft: 800, LineSpacingType: "fixed", LineSpacing: 750},
		nil,
	}
	if len(got.Sections[0].Blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(got.Sections[0].Blocks), len(want))
	}
	for i, w := range want {
		g := got.Sections[0].Blocks[i].Paragraph.ParaStyle
		if (g == nil) != (w == nil) || (g != nil && *g != *w) {
			t.Errorf("block %d ParaStyle = %+v, want %+v", i, g, w)
		}
	}
}

func TestParaStyleHelpers(t *testing.T) {
	reg := newStyleRegistry()
	if id := reg.registerPara(&docir.ParaStyle{Align: "justify", LineSpacing: 160}); id != 0 {
		t.Fatalf("default-equivalent ParaStyle registered as %d, want 0", id)
	}
	refs := decodeRefs{paraStyles: map[string]docir.ParaStyle{"0": {}, "1": {Align: "left"}}}
	if refs.paraStyleOf("") != nil || refs.paraStyleOf("0") != nil || refs.paraStyleOf("9") != nil {
		t.Fatal("default or missing paraPr returned non-nil ParaStyle")
	}
	if ps := refs.paraStyleOf("1"); ps == nil || ps.Align != "left" {
		t.Fatalf("paraStyleOf(1) = %+v", ps)
	}
	if lvl, ok := listLevelOfParaPr(paraList0 + 2); !ok || lvl != 2 {
		t.Fatalf("listLevelOfParaPr = (%d, %v), want (2, true)", lvl, ok)
	}
	if _, ok := listLevelOfParaPr(0); ok {
		t.Fatal("listLevelOfParaPr(0) should be false")
	}
}

// TestPAE_HWPX_TableAnchorParaStyle_Spec pins #129: table and image blocks
// keep the ParaStyle of their anchoring paragraph (such as 100%/107% line
// spacing), and the section's secPr run matches the first paragraph's charPr
// so a small leading blank paragraph does not expand to 10pt.
func TestPAE_HWPX_TableAnchorParaStyle_Spec(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Blank: true, CharStyle: &docir.CharStyle{SizePt: 6, Bold: true}}},
		{Table: &docir.Table{
			Rows:      1,
			Cols:      1,
			ParaStyle: &docir.ParaStyle{LineSpacing: 100},
			Cells:     []docir.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "요약 표"}},
		}},
		{Table: &docir.Table{
			Rows:      1,
			Cols:      1,
			ParaStyle: &docir.ParaStyle{LineSpacing: 107, SpaceAfter: 800},
			Cells:     []docir.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "월별 표"}},
		}},
		{Image: &docir.Image{
			Format:    "png",
			Data:      pngBytes,
			Width:     5000,
			Height:    3000,
			ParaStyle: &docir.ParaStyle{Align: "center", LineSpacing: 100},
		}},
	}}}}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
	outBytes, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	secXML := readZipEntryText(t, outBytes, "Contents/section0.xml")
	if strings.Contains(secXML, `<hp:run charPrIDRef="0"><hp:secPr`) {
		t.Errorf("secPr run used default charPrIDRef=0 instead of first paragraph's 6pt charPr")
	}
}
