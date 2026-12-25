package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_LineSpacingRatioCondense_Spec pins #126: non-PERCENT line
// spacing (FIXED, AT_LEAST including value=0, BETWEEN_LINES with 1x HwpUnitChar
// vs 2x default scaling), character horizontal width ratio (hh:ratio/@hangul),
// and paragraph condense (hh:paraPr/@condense) survive lossless HWPX round-trips
// while default values (PERCENT 160, ratio 100, condense 0) remain empty.
func TestPAE_HWPX_LineSpacingRatioCondense_Spec(t *testing.T) {
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Text: "기본 문단", CharStyle: &docir.CharStyle{Ratio: 100}}},
		{Paragraph: &docir.Paragraph{
			Text:      "고정 줄간격과 장평",
			CharStyle: &docir.CharStyle{Ratio: 95, Spacing: -5},
			ParaStyle: &docir.ParaStyle{Align: "left", LineSpacingType: "fixed", LineSpacing: 1200, Condense: 20},
		}},
		{Paragraph: &docir.Paragraph{
			Text:      "최소 줄간격 0",
			CharStyle: &docir.CharStyle{Ratio: 120},
			ParaStyle: &docir.ParaStyle{LineSpacingType: "at_least", LineSpacing: 0},
		}},
		{Paragraph: &docir.Paragraph{
			Text:      "최소 줄간격 양수",
			ParaStyle: &docir.ParaStyle{LineSpacingType: "at_least", LineSpacing: 1400},
		}},
		{Paragraph: &docir.Paragraph{
			Text:      "여백만 줄간격",
			ParaStyle: &docir.ParaStyle{LineSpacingType: "between", LineSpacing: 500, Condense: 10},
		}},
		{Paragraph: &docir.Paragraph{
			Blank:     true,
			ParaStyle: &docir.ParaStyle{LineSpacingType: "fixed", LineSpacing: 1000},
		}},
		{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{
			RowSpan: 1, ColSpan: 1,
			Paragraphs: []docir.Paragraph{
				{
					Text:      "셀 고정 줄간격",
					CharStyle: &docir.CharStyle{Ratio: 90},
					ParaStyle: &docir.ParaStyle{LineSpacingType: "fixed", LineSpacing: 1100, Condense: 15},
				},
			},
		}}}},
	}}}}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like header verifying:
	// - charPr 7: ratio 95, charPr 8: default ratio 100 (omitted)
	// - paraPr 10: hp:switch FIXED 1200 in HwpUnitChar vs 2400 in default + condense 20
	// - paraPr 11: hp:default only AT_LEAST 2800 (2x stored -> 1400)
	// - paraPr 12: AT_LEAST value=0
	// - paraPr 13: BETWEEN_LINES 1000 in default (2x stored -> 500)
	// - paraPr 14: default PERCENT 160 + condense 0 -> nil ParaStyle
	extraChar := `` +
		`<hh:charPr id="7" height="1000" textColor="#000000" shadeColor="none" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="1"><hh:fontRef hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:ratio hangul="95" latin="95" hanja="95" japanese="95" other="95" symbol="95" user="95"/><hh:spacing hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:relSz hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:offset hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/></hh:charPr>` +
		`<hh:charPr id="8" height="1000" textColor="#000000" shadeColor="none" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="1"><hh:fontRef hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:ratio hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:spacing hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:relSz hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:offset hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/></hh:charPr>`
	extraPara := `` +
		`<hh:paraPr id="10" tabPrIDRef="0" condense="20"><hh:align horizontal="LEFT" vertical="BASELINE"/><hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar"><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="FIXED" value="1200" unit="HWPUNIT"/></hp:case><hp:default><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="FIXED" value="2400" unit="HWPUNIT"/></hp:default></hp:switch></hh:paraPr>` +
		`<hh:paraPr id="11" tabPrIDRef="0" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hp:switch><hp:default><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="AT_LEAST" value="2800" unit="HWPUNIT"/></hp:default></hp:switch></hh:paraPr>` +
		`<hh:paraPr id="12" tabPrIDRef="0" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar"><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="AT_LEAST" value="0" unit="HWPUNIT"/></hp:case><hp:default><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="AT_LEAST" value="0" unit="HWPUNIT"/></hp:default></hp:switch></hh:paraPr>` +
		`<hh:paraPr id="13" tabPrIDRef="0" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="BETWEEN_LINES" value="1000" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="14" tabPrIDRef="0" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>`

	src := withHeaderAndSection(t, func(h string) string {
		h = strings.Replace(h, `</hh:charProperties>`, extraChar+`</hh:charProperties>`, 1)
		h = strings.Replace(h, `</hh:paraProperties>`, extraPara+`</hh:paraProperties>`, 1)
		return fixItemCounts(h)
	}, ``+
		`<hp:p paraPrIDRef="10" styleIDRef="0"><hp:run charPrIDRef="7"><hp:t>고정과 장평</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="11" styleIDRef="0"><hp:run charPrIDRef="8"><hp:t>최소 디폴트</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="12" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>최소 영</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="13" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>여백만</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="14" styleIDRef="0"><hp:run charPrIDRef="8"><hp:t>기본값</hp:t></hp:run></hp:p>`)

	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	wantParas := []*docir.ParaStyle{
		{Align: "left", LineSpacingType: "fixed", LineSpacing: 1200, Condense: 20},
		{LineSpacingType: "at_least", LineSpacing: 1400},
		{LineSpacingType: "at_least", LineSpacing: 0},
		{LineSpacingType: "between", LineSpacing: 500},
		nil,
	}
	wantChars := []*docir.CharStyle{
		{Ratio: 95},
		nil,
		nil,
		nil,
		nil,
	}
	if len(got.Sections[0].Blocks) != len(wantParas) {
		t.Fatalf("got %d blocks, want %d", len(got.Sections[0].Blocks), len(wantParas))
	}
	for i := range wantParas {
		p := got.Sections[0].Blocks[i].Paragraph
		if (p.ParaStyle == nil) != (wantParas[i] == nil) || (p.ParaStyle != nil && *p.ParaStyle != *wantParas[i]) {
			t.Errorf("block %d ParaStyle = %+v, want %+v", i, p.ParaStyle, wantParas[i])
		}
		if (p.CharStyle == nil) != (wantChars[i] == nil) || (p.CharStyle != nil && *p.CharStyle != *wantChars[i]) {
			t.Errorf("block %d CharStyle = %+v, want %+v", i, p.CharStyle, wantChars[i])
		}
	}

	if err := docir.VerifyRoundTrip(Codec{}, got); err != nil {
		t.Fatalf("decoded synthetic HWPX round-trip failed: %v", err)
	}

	outBytes, err := (Codec{}).Encode(got)
	if err != nil {
		t.Fatal(err)
	}
	hdr := readZipEntryText(t, outBytes, "Contents/header.xml")
	for _, want := range []string{
		`condense="20"`,
		`<hh:ratio hangul="95" latin="95" hanja="95" japanese="95" other="95" symbol="95" user="95"/>`,
		`<hh:lineSpacing type="FIXED" value="1200" unit="HWPUNIT"/></hp:case>`,
		`<hh:lineSpacing type="FIXED" value="2400" unit="HWPUNIT"/></hp:default>`,
		`<hh:lineSpacing type="AT_LEAST" value="0" unit="HWPUNIT"/></hp:case>`,
		`<hh:lineSpacing type="BETWEEN_LINES" value="500" unit="HWPUNIT"/></hp:case>`,
	} {
		if !strings.Contains(hdr, want) {
			t.Errorf("encoded header.xml missing %s", want)
		}
	}
}
