package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_NumberingAndBullets_Spec pins #125: document-level hh:numbering
// and hh:bullet definitions, hh:paraPr/hh:heading (NUMBER, OUTLINE, BULLET,
// including levels >= 7 wrapped in hp:switch 2016/paragraph), and section
// outlineShapeIDRef survive lossless HWPX round-trips, while NONE headings
// stay empty.
func TestPAE_HWPX_NumberingAndBullets_Spec(t *testing.T) {
	doc := (&docir.Document{
		Numberings: []docir.NumberingDef{
			{
				ID:    1,
				Start: 0,
				Levels: []docir.NumberingLevel{
					{Level: 1, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "digit", Format: "^1. "},
					{Level: 2, Start: 1, Align: "right", UseInstWidth: false, AutoIndent: true, WidthAdjust: -10, TextOffsetType: "hwpunit", TextOffset: 120, NumFormat: "hangul_syllable", Format: "^2.&", CharStyle: &docir.CharStyle{Font: "맑은 고딕", SizePt: 11, Bold: true}},
					{Level: 3, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "digit", Format: "(^3)"},
					{Level: 4, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "hangul_syllable", Format: "(^4)"},
					{Level: 5, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "digit", Format: "^5)"},
					{Level: 6, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "hangul_syllable", Format: "^6)"},
					{Level: 7, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "circled_digit", Format: "^7", Checkable: true},
					{Level: 8, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "circled_hangul_syllable", Format: "^8", Checkable: true},
					{Level: 9, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "hangul_jamo", Format: ""},
					{Level: 10, Start: 1, Align: "left", UseInstWidth: true, AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "roman_small", Format: "", Checkable: true},
				},
			},
			{
				ID:    2,
				Start: 3,
				Levels: []docir.NumberingLevel{
					{Level: 1, Start: 5, Align: "center", AutoIndent: true, TextOffsetType: "percent", TextOffset: 50, NumFormat: "roman_capital", Format: "^1."},
				},
			},
		},
		Bullets: []docir.BulletDef{
			{ID: 1, Char: "·"},
			{
				ID:          2,
				Char:        "☐",
				CheckedChar: "☑",
				UseImage:    true,
				Head: &docir.NumberingLevel{
					Level:          0,
					Align:          "right",
					UseInstWidth:   true,
					AutoIndent:     false,
					WidthAdjust:    200,
					TextOffsetType: "hwpunit",
					TextOffset:     100,
					NumFormat:      "digit",
					CharStyle:      &docir.CharStyle{Font: "맑은 고딕", Color: "#003366"},
					Checkable:      true,
				},
			},
		},
		Sections: []docir.Section{{
			Name:      "section0",
			OutlineID: 1,
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "기본 문단"}},
				{Paragraph: &docir.Paragraph{Text: "개요 1단계", ParaStyle: &docir.ParaStyle{HeadType: "outline", HeadID: 0, HeadLevel: 0}}},
				{Paragraph: &docir.Paragraph{Text: "개요 8단계", ParaStyle: &docir.ParaStyle{HeadType: "outline", HeadID: 0, HeadLevel: 7}}},
				{Paragraph: &docir.Paragraph{Text: "개요 9단계", ParaStyle: &docir.ParaStyle{HeadType: "outline", HeadID: 1, HeadLevel: 8}}},
				{Paragraph: &docir.Paragraph{Text: "문단 번호", ParaStyle: &docir.ParaStyle{Align: "left", HeadType: "number", HeadID: 2, HeadLevel: 0}}},
				{Paragraph: &docir.Paragraph{Text: "기본 글머리표", ParaStyle: &docir.ParaStyle{HeadType: "bullet", HeadID: 1, HeadLevel: 0}}},
				{Paragraph: &docir.Paragraph{Text: "체크 글머리표", ParaStyle: &docir.ParaStyle{HeadType: "bullet", HeadID: 2, HeadLevel: 0}}},
				{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{
					RowSpan: 1, ColSpan: 1,
					Paragraphs: []docir.Paragraph{
						{Text: "셀 번호", ParaStyle: &docir.ParaStyle{HeadType: "number", HeadID: 2, HeadLevel: 0}},
						{Text: "셀 글머리", ParaStyle: &docir.ParaStyle{HeadType: "bullet", HeadID: 1, HeadLevel: 0}},
					},
				}}}},
			},
		}},
	}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like HWPX decode + re-encode test covering:
	// - hh:numberings with custom charPrIDRef (custom font resolved after fontface loop)
	// - hh:bullets (default and custom with checkedChar)
	// - hh:paraPr/hh:heading (NUMBER, BULLET, OUTLINE, NONE, and level 8 inside hp:switch 2016/paragraph)
	// - Hancom "제목 1" style whose paraPr carries an OUTLINE heading
	// - hp:secPr/@outlineShapeIDRef
	extraFonts := `<hh:font id="2" face="맑은 고딕" type="TTF" isEmbedded="0"/>`
	extraChar := `<hh:charPr id="7" height="1100" textColor="#112233" shadeColor="none" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="1"><hh:fontRef hangul="2" latin="2" hanja="2" japanese="2" other="2" symbol="2" user="2"/><hh:ratio hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:spacing hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:relSz hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:offset hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:bold/><hh:underline type="NONE" shape="SOLID" color="#000000"/><hh:strikeout shape="NONE" color="#000000"/><hh:outline type="NONE"/><hh:shadow type="NONE" color="#C0C0C0" offsetX="10" offsetY="10"/></hh:charPr>`
	extraNumberings := `<hh:numberings itemCnt="1"><hh:numbering id="1" start="1"><hh:paraHead start="1" level="1" align="LEFT" useInstWidth="1" autoIndent="1" widthAdjust="0" textOffsetType="PERCENT" textOffset="50" numFormat="DIGIT" charPrIDRef="7" checkable="0">^1.</hh:paraHead><hh:paraHead start="1" level="2" align="LEFT" useInstWidth="1" autoIndent="1" widthAdjust="0" textOffsetType="PERCENT" textOffset="50" numFormat="HANGUL_SYLLABLE" charPrIDRef="4294967295" checkable="0">^2)</hh:paraHead></hh:numbering></hh:numberings>`
	extraBullets := `<hh:bullets itemCnt="2"><hh:bullet id="1" char="" useImage="0"><hh:paraHead level="0" align="LEFT" useInstWidth="0" autoIndent="1" widthAdjust="0" textOffsetType="PERCENT" textOffset="50" numFormat="DIGIT" charPrIDRef="4294967295" checkable="0"/></hh:bullet><hh:bullet id="2" char="☐" checkedChar="☑" useImage="0"><hh:paraHead level="0" align="LEFT" useInstWidth="0" autoIndent="1" widthAdjust="0" textOffsetType="PERCENT" textOffset="50" numFormat="DIGIT" charPrIDRef="7" checkable="1"/></hh:bullet></hh:bullets>`
	extraPara := `` +
		`<hh:paraPr id="10" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:heading type="NUMBER" idRef="1" level="0"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="11" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:heading type="BULLET" idRef="2" level="0"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="12" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/paragraph"><hh:heading type="OUTLINE" idRef="0" level="8"/></hp:case><hp:default><hh:heading type="NONE" idRef="0" level="0"/></hp:default></hp:switch><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="13" tabPrIDRef="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:heading type="NONE" idRef="0" level="0"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="14" tabPrIDRef="0"><hh:align horizontal="LEFT" vertical="BASELINE"/><hh:heading type="OUTLINE" idRef="0" level="0"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>`
	extraStyle := `<hh:style id="10" type="PARA" name="제목 1" engName="Heading 1" paraPrIDRef="14" charPrIDRef="0" nextStyleIDRef="0" langID="1042" lockForm="0"/>`

	src := withHeaderAndSection(t, func(h string) string {
		h = strings.ReplaceAll(h, `</hh:fontface>`, extraFonts+`</hh:fontface>`)
		h = strings.Replace(h, `</hh:charProperties>`, extraChar+`</hh:charProperties>`, 1)
		h = strings.Replace(h, `</hh:tabProperties>`, `</hh:tabProperties>`+extraNumberings+extraBullets, 1)
		h = strings.Replace(h, `</hh:paraProperties>`, extraPara+`</hh:paraProperties>`, 1)
		h = strings.Replace(h, `</hh:styles>`, extraStyle+`</hh:styles>`, 1)
		return fixItemCounts(h)
	}, ``+
		`<hp:p paraPrIDRef="10" styleIDRef="0"><hp:run charPrIDRef="0"><hp:secPr outlineShapeIDRef="1"/><hp:t>번호 문단</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="11" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>글머리 문단</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="12" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>스위치 개요</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="13" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>일반 문단</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="14" styleIDRef="10"><hp:run charPrIDRef="0"><hp:t>제목 스타일 개요</hp:t></hp:run></hp:p>`)

	decoded, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Numberings) != 1 || len(decoded.Numberings[0].Levels) != 2 {
		t.Fatalf("decoded Numberings = %+v", decoded.Numberings)
	}
	wantCS := docir.CharStyle{Font: "맑은 고딕", SizePt: 11, Bold: true, Color: "#112233"}
	if cs := decoded.Numberings[0].Levels[0].CharStyle; cs == nil || *cs != wantCS {
		t.Fatalf("numbering level 0 CharStyle = %+v, want %+v", cs, wantCS)
	}
	if len(decoded.Bullets) != 2 || decoded.Bullets[0].Head != nil || decoded.Bullets[1].CheckedChar != "☑" || decoded.Bullets[1].Head == nil || decoded.Bullets[1].Head.CharStyle == nil || *decoded.Bullets[1].Head.CharStyle != wantCS {
		t.Fatalf("decoded Bullets = %+v", decoded.Bullets)
	}
	if decoded.Sections[0].OutlineID != 1 {
		t.Fatalf("decoded OutlineID = %d, want 1", decoded.Sections[0].OutlineID)
	}
	wantParas := []*docir.ParaStyle{
		{HeadType: "number", HeadID: 1, HeadLevel: 0},
		{HeadType: "bullet", HeadID: 2, HeadLevel: 0},
		{HeadType: "outline", HeadID: 0, HeadLevel: 8},
		nil,
		{Align: "left", HeadType: "outline", HeadID: 0, HeadLevel: 0},
	}
	if len(decoded.Sections[0].Blocks) != len(wantParas) {
		t.Fatalf("got %d blocks, want %d", len(decoded.Sections[0].Blocks), len(wantParas))
	}
	for i, w := range wantParas {
		g := decoded.Sections[0].Blocks[i].Paragraph.ParaStyle
		if (g == nil) != (w == nil) || (g != nil && *g != *w) {
			t.Errorf("block %d ParaStyle = %+v, want %+v", i, g, w)
		}
	}

	if err := docir.VerifyRoundTrip(Codec{}, decoded); err != nil {
		t.Fatalf("decoded synthetic HWPX round-trip failed: %v", err)
	}

	// Verify emitted header.xml has contiguous 1..N IDs and matching itemCnt.
	outBytes, err := (Codec{}).Encode(decoded)
	if err != nil {
		t.Fatal(err)
	}
	hdr := readZipEntryText(t, outBytes, "Contents/header.xml")
	for _, c := range []struct {
		list, open string
		wantCount  int
	}{
		{"hh:numberings", "<hh:numbering ", 1},
		{"hh:bullets", "<hh:bullet ", 2},
	} {
		ids, cnt := headerListIDs(t, hdr, c.list, c.open)
		if cnt != c.wantCount || len(ids) != c.wantCount {
			t.Fatalf("%s itemCnt=%d ids=%v, want %d", c.list, cnt, ids, c.wantCount)
		}
		for i, id := range ids {
			if id != i+1 {
				t.Fatalf("%s ids=%v, want contiguous 1..%d", c.list, ids, c.wantCount)
			}
		}
	}
}

func readZipEntryText(t *testing.T, zipBytes []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
	t.Fatalf("missing zip entry %s", name)
	return ""
}
