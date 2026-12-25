package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_PageControlsAndHeaderFooter_Spec pins #127: per-page
// hp:pageHiding (on paragraph, table, and image blocks), hp:pageNum placement
// and formatting, inline hp:autoNum fields, and applyPageType (BOTH/EVEN/ODD)
// headers and footers with styled paragraphs survive lossless HWPX round-trips
// while preserving backward compatibility with legacy Section.Header/Footer/PageNum.
func TestPAE_HWPX_PageControlsAndHeaderFooter_Spec(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	doc := (&docir.Document{Sections: []docir.Section{
		{
			Name:    "section0",
			Header:  "단순 머리말",
			Footer:  "단순 꼬리말",
			PageNum: true,
			Blocks: []docir.Block{
				{
					Table:      &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "표지 표"}}},
					PageHiding: &docir.PageHiding{HideHeader: true, HideFooter: true, HidePageNum: true},
				},
				{
					Paragraph:  &docir.Paragraph{Text: "본문 시작"},
					PageBreak:  true,
					PageHiding: &docir.PageHiding{HideMasterPage: true, HideBorder: true, HideFill: true},
				},
				{
					Image:      &docir.Image{Format: "png", Data: pngBytes, Width: 5000, Height: 3000},
					PageHiding: &docir.PageHiding{HidePageNum: true},
				},
			},
		},
		{
			Name: "section1",
			Headers: []docir.HeaderFooter{
				{ApplyPage: "even", Paragraphs: []docir.Paragraph{{Text: "짝수 머리말", ParaStyle: &docir.ParaStyle{Align: "left"}}}},
				{ApplyPage: "odd", Paragraphs: []docir.Paragraph{{Text: "홀수 머리말", ParaStyle: &docir.ParaStyle{Align: "right"}}}},
			},
			Footers: []docir.HeaderFooter{
				{ApplyPage: "both", Paragraphs: []docir.Paragraph{{
					ParaStyle: &docir.ParaStyle{Align: "center"},
					Runs: []docir.TextRun{
						{Text: "- "},
						{AutoNum: &docir.AutoNum{Num: 1, NumType: "page", Format: "digit"}},
						{Text: " -"},
					},
				}}},
			},
			PageNumDef: &docir.PageNumDef{Pos: "top_right", Format: "roman_capital", SideChar: ""},
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Runs: []docir.TextRun{
					{Text: "현재 쪽: "},
					{AutoNum: &docir.AutoNum{Num: 1, NumType: "page", Format: "roman_small", PrefixChar: "[", SuffixChar: "]", Supscript: true}},
				}}},
			},
		},
	}}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like section verifying:
	// - duplicate secPr + ctrl footer with inline autoNum + nested pageNum is deduplicated
	// - EVEN and ODD headers are both kept
	// - pageHiding between two tables in one paragraph attaches to the table block
	// - trailing pageHiding after a table attaches to that table block
	extraPara := `<hh:paraPr id="10" tabPrIDRef="0" condense="0"><hh:align horizontal="CENTER" vertical="BASELINE"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>`
	tblXML := `<hp:tbl id="1001" rowCnt="1" colCnt="1"><hp:tr><hp:tc borderFillIDRef="2"><hp:subList><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:ctrl><hp:pageHiding hideHeader="0" hideFooter="0" hideMasterPage="0" hideBorder="0" hideFill="0" hidePageNum="1"/></hp:ctrl></hp:run><hp:run charPrIDRef="0"><hp:t>표지</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/><hp:cellSz width="10000" height="2000"/></hp:tc></hp:tr></hp:tbl>`
	footerXML := `<hp:footer id="674" applyPageType="BOTH"><hp:subList vertAlign="BOTTOM"><hp:p paraPrIDRef="10" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>- </hp:t></hp:run><hp:run charPrIDRef="0"><hp:ctrl><hp:autoNum num="1" numType="PAGE"><hp:autoNumFormat type="DIGIT" userChar="" prefixChar="" suffixChar="" supscript="0"/></hp:autoNum></hp:ctrl></hp:run><hp:run charPrIDRef="0"><hp:ctrl><hp:pageNum pos="BOTTOM_CENTER" formatType="DIGIT" sideChar="-"/></hp:ctrl></hp:run><hp:run charPrIDRef="0"><hp:t> -</hp:t></hp:run></hp:p></hp:subList></hp:footer>`
	evenHeaderXML := `<hp:header id="101" applyPageType="EVEN"><hp:subList vertAlign="TOP"><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>짝수쪽</hp:t></hp:run></hp:p></hp:subList></hp:header>`
	oddHeaderXML := `<hp:header id="102" applyPageType="ODD"><hp:subList vertAlign="TOP"><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>홀수쪽</hp:t></hp:run></hp:p></hp:subList></hp:header>`

	src := withHeaderAndSection(t, func(h string) string {
		h = strings.Replace(h, `</hh:paraProperties>`, extraPara+`</hh:paraProperties>`, 1)
		return fixItemCounts(h)
	}, ``+
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:secPr outlineShapeIDRef="0">`+
		footerXML+evenHeaderXML+oddHeaderXML+
		`</hp:secPr><hp:ctrl>`+footerXML+`</hp:ctrl><hp:ctrl>`+evenHeaderXML+`</hp:ctrl><hp:ctrl>`+oddHeaderXML+`</hp:ctrl></hp:run>`+
		`<hp:run charPrIDRef="0">`+tblXML+`<hp:t/></hp:run>`+
		`<hp:run charPrIDRef="0"><hp:ctrl><hp:pageHiding hideHeader="0" hideFooter="0" hideMasterPage="0" hideBorder="0" hideFill="0" hidePageNum="1"/></hp:ctrl></hp:run>`+
		`<hp:run charPrIDRef="0"><hp:t>   </hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>본문</hp:t></hp:run></hp:p>`)

	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	sec := got.Sections[0]
	if len(sec.Headers) != 2 || sec.Headers[0].ApplyPage != "even" || sec.Headers[1].ApplyPage != "odd" {
		t.Fatalf("Headers = %+v, want even + odd", sec.Headers)
	}
	if len(sec.Footers) != 1 || sec.Footers[0].ApplyPage != "both" || len(sec.Footers[0].Paragraphs) != 1 || len(sec.Footers[0].Paragraphs[0].Runs) != 3 {
		t.Fatalf("Footers = %+v, want 1 deduplicated BOTH footer with 3 runs", sec.Footers)
	}
	if sec.PageNum || sec.PageNumDef != nil {
		t.Fatalf("PageNum = %v, PageNumDef = %+v, want false/nil when footer already renders page autoNum", sec.PageNum, sec.PageNumDef)
	}
	if len(sec.Blocks) != 2 || sec.Blocks[0].Table == nil || sec.Blocks[0].PageHiding == nil || !sec.Blocks[0].PageHiding.HidePageNum {
		t.Fatalf("Blocks[0] should carry PageHiding on table: %+v", sec.Blocks)
	}
	if err := docir.VerifyRoundTrip(Codec{}, got); err != nil {
		t.Fatalf("decoded synthetic HWPX round-trip failed: %v", err)
	}

	outBytes, err := (Codec{}).Encode(got)
	if err != nil {
		t.Fatal(err)
	}
	secXML := readZipEntryText(t, outBytes, "Contents/section0.xml")
	for _, want := range []string{
		`applyPageType="EVEN"`,
		`applyPageType="ODD"`,
		`<hp:autoNum num="1" numType="PAGE">`,
		`<hp:pageHiding hideHeader="0" hideFooter="0" hideMasterPage="0" hideBorder="0" hideFill="0" hidePageNum="1"/>`,
	} {
		if !strings.Contains(secXML, want) {
			t.Errorf("encoded section0.xml missing %s", want)
		}
	}
	if strings.Contains(secXML, `<hp:pageNum `) {
		t.Errorf("encoded section0.xml should not emit duplicate section-level pageNum when footer already has page autoNum")
	}

	// Standalone section-level hp:pageNum (no footer autoNum) must decode and round-trip.
	standaloneSrc := withHeaderAndSection(t, nil,
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:secPr outlineShapeIDRef="0"/></hp:run>`+
			`<hp:run charPrIDRef="0"><hp:ctrl><hp:pageNum pos="BOTTOM_CENTER" formatType="DIGIT" sideChar="-"/></hp:ctrl></hp:run>`+
			`<hp:run charPrIDRef="0"><hp:t>본문</hp:t></hp:run></hp:p>`)
	standaloneDoc, err := (Codec{}).Decode(standaloneSrc)
	if err != nil {
		t.Fatal(err)
	}
	if !standaloneDoc.Sections[0].PageNum {
		t.Fatalf("standalone pageNum not decoded: %+v", standaloneDoc.Sections[0])
	}
	standaloneOut, err := (Codec{}).Encode(standaloneDoc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readZipEntryText(t, standaloneOut, "Contents/section0.xml"), `<hp:pageNum pos="BOTTOM_CENTER" formatType="DIGIT" sideChar="-"/>`) {
		t.Errorf("standalone pageNum missing from re-encoded section0.xml")
	}
}
