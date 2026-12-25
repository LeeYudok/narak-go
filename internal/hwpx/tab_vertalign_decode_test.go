package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_CellVertAlignAndTabs_Spec pins #128: table cell vertical
// alignment (hp:subList/@vertAlign TOP/BOTTOM vs default CENTER) and document
// tab definitions (hh:tabPr / hh:tabItem with 1x HwpUnitChar vs 2x default
// scaling, linked via hh:paraPr/@tabPrIDRef) survive lossless HWPX round-trips.
func TestPAE_HWPX_CellVertAlignAndTabs_Spec(t *testing.T) {
	doc := (&docir.Document{
		Tabs: []docir.TabDef{
			{ID: 1, AutoLeft: true},
			{ID: 2, AutoRight: true},
			{
				ID:       3,
				AutoLeft: true,
				Stops: []docir.TabStop{
					{Pos: 13680, Type: "left", Leader: "none"},
					{Pos: 22565, Type: "center", Leader: "dot"},
					{Pos: 45130, Type: "right", Leader: "solid"},
				},
			},
		},
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "기본 탭 문단"}},
				{Paragraph: &docir.Paragraph{Text: "항목\t가운데\t오른쪽", ParaStyle: &docir.ParaStyle{TabID: 3}}},
				{Paragraph: &docir.Paragraph{Text: "자동 왼쪽 탭", ParaStyle: &docir.ParaStyle{Align: "left", TabID: 1}}},
				{Table: &docir.Table{Rows: 1, Cols: 3, Cells: []docir.Cell{
					{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "위 정렬", VertAlign: "top"},
					{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "가운데 정렬"},
					{Row: 0, Col: 2, RowSpan: 1, ColSpan: 1, Text: "아래 정렬", VertAlign: "bottom",
						Tables: []*docir.Table{{Rows: 1, Cols: 1, Cells: []docir.Cell{
							{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "중첩 셀 위", VertAlign: "top"},
						}}}},
				}}},
			},
		}},
	}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// Synthetic Hancom-like header and section verifying:
	// - default tabPr 0 is omitted from doc.Tabs
	// - tabPr 1 (autoTabLeft=1) and tabPr 2 (HwpUnitChar 1x vs default 2x tabItem)
	// - tabPr 3 (default-only 2x stored pos -> divided by 2)
	// - paraPr 10 references tabPrIDRef="2", paraPr 11 references tabPrIDRef="3"
	// - table cells with vertAlign TOP, CENTER (omitted), BOTTOM
	extraTabs := `` +
		`<hh:tabPr id="1" autoTabLeft="1" autoTabRight="0"/>` +
		`<hh:tabPr id="2" autoTabLeft="0" autoTabRight="1"><hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar"><hh:tabItem pos="22565" type="CENTER" leader="DOT" unit="HWPUNIT"/></hp:case><hp:default><hh:tabItem pos="45130" type="CENTER" leader="DOT"/></hp:default></hp:switch></hh:tabPr>` +
		`<hh:tabPr id="3" autoTabLeft="0" autoTabRight="0"><hp:switch><hp:default><hh:tabItem pos="27360" type="LEFT" leader="NONE"/></hp:default></hp:switch></hh:tabPr>`
	extraPara := `` +
		`<hh:paraPr id="10" tabPrIDRef="2" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>` +
		`<hh:paraPr id="11" tabPrIDRef="3" condense="0"><hh:align horizontal="JUSTIFY" vertical="BASELINE"/><hh:margin><hc:intent value="0" unit="HWPUNIT"/><hc:left value="0" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="0" unit="HWPUNIT"/><hc:next value="0" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="160" unit="HWPUNIT"/></hh:paraPr>`

	src := withHeaderAndSection(t, func(h string) string {
		h = strings.Replace(h, `</hh:tabProperties>`, extraTabs+`</hh:tabProperties>`, 1)
		h = strings.Replace(h, `</hh:paraProperties>`, extraPara+`</hh:paraProperties>`, 1)
		return fixItemCounts(h)
	}, ``+
		`<hp:p paraPrIDRef="10" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>탭2</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="11" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>탭3</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:tbl id="1001" rowCnt="1" colCnt="3"><hp:tr>`+
		`<hp:tc borderFillIDRef="2"><hp:subList vertAlign="TOP"><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>상</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/><hp:cellSz width="10000" height="2000"/></hp:tc>`+
		`<hp:tc borderFillIDRef="2"><hp:subList vertAlign="CENTER"><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>중</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="1" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/><hp:cellSz width="10000" height="2000"/></hp:tc>`+
		`<hp:tc borderFillIDRef="2"><hp:subList vertAlign="BOTTOM"><hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>하</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="2" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/><hp:cellSz width="10000" height="2000"/></hp:tc>`+
		`</hp:tr></hp:tbl><hp:t/></hp:run></hp:p>`)

	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tabs) != 3 {
		t.Fatalf("got %d Tabs, want 3: %+v", len(got.Tabs), got.Tabs)
	}
	if !got.Tabs[0].AutoLeft || got.Tabs[1].Stops[0] != (docir.TabStop{Pos: 22565, Type: "center", Leader: "dot"}) ||
		got.Tabs[2].Stops[0] != (docir.TabStop{Pos: 13680, Type: "left", Leader: "none"}) {
		t.Fatalf("decoded Tabs = %+v", got.Tabs)
	}
	if got.Sections[0].Blocks[0].Paragraph.ParaStyle.TabID != 2 || got.Sections[0].Blocks[1].Paragraph.ParaStyle.TabID != 3 {
		t.Fatalf("decoded TabIDs = %+v / %+v", got.Sections[0].Blocks[0].Paragraph.ParaStyle, got.Sections[0].Blocks[1].Paragraph.ParaStyle)
	}
	cells := got.Sections[0].Blocks[2].Table.Cells
	if cells[0].VertAlign != "top" || cells[1].VertAlign != "" || cells[2].VertAlign != "bottom" {
		t.Fatalf("decoded VertAlign = %q/%q/%q", cells[0].VertAlign, cells[1].VertAlign, cells[2].VertAlign)
	}

	if err := docir.VerifyRoundTrip(Codec{}, got); err != nil {
		t.Fatalf("decoded synthetic HWPX round-trip failed: %v", err)
	}

	outBytes, err := (Codec{}).Encode(got)
	if err != nil {
		t.Fatal(err)
	}
	hdr := readZipEntryText(t, outBytes, "Contents/header.xml")
	ids, cnt := headerListIDs(t, hdr, "hh:tabProperties", "<hh:tabPr ")
	if cnt != 4 || len(ids) != 4 {
		t.Fatalf("hh:tabProperties itemCnt=%d ids=%v, want 4 (0..3)", cnt, ids)
	}
	for i, id := range ids {
		if id != i {
			t.Fatalf("hh:tabProperties ids=%v, want contiguous 0..3", ids)
		}
	}
	secXML := readZipEntryText(t, outBytes, "Contents/section0.xml")
	for _, want := range []string{`vertAlign="TOP"`, `vertAlign="CENTER"`, `vertAlign="BOTTOM"`} {
		if !strings.Contains(secXML, want) {
			t.Errorf("encoded section0.xml missing %s", want)
		}
	}
}
