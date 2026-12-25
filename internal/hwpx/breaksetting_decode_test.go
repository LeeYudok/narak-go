package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_BreakSettingAndTableRepeatHeader_Spec pins #131:
// hh:breakSetting attributes (breakLatinWord, breakNonLatinWord, keepWithNext,
// keepLines, pageBreakBefore, widowOrphan) and hp:tbl/@repeatHeader="0" survive
// lossless HWPX round-trips.
func TestPAE_HWPX_BreakSettingAndTableRepeatHeader_Spec(t *testing.T) {
	doc := (&docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{
					Text: "글자 단위 줄바꿈과 단락 유지",
					ParaStyle: &docir.ParaStyle{
						BreakLatin:      "break_word",
						BreakNonLatin:   "break_word",
						KeepWithNext:    true,
						KeepLines:       true,
						PageBreakBefore: true,
						WidowOrphan:     true,
					},
				}},
				{Paragraph: &docir.Paragraph{
					Text: "하이픈 줄바꿈",
					ParaStyle: &docir.ParaStyle{
						BreakLatin: "hyphenation",
					},
				}},
				{Table: &docir.Table{
					Rows:           1,
					Cols:           1,
					NoRepeatHeader: true,
					Cells:          []docir.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "제목줄 반복 없음"}},
				}},
				{Table: &docir.Table{
					Rows:  1,
					Cols:  1,
					Cells: []docir.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "기본 제목줄 반복"}},
				}},
			},
		}},
	}).Normalize()

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	hdrXML := readZipEntryText(t, out, "Contents/header.xml")
	for _, want := range []string{
		`breakLatinWord="BREAK_WORD" breakNonLatinWord="BREAK_WORD" widowOrphan="1" keepWithNext="1" keepLines="1" pageBreakBefore="1"`,
		`breakLatinWord="HYPHENATION" breakNonLatinWord="KEEP_WORD" widowOrphan="0" keepWithNext="0" keepLines="0" pageBreakBefore="0"`,
	} {
		if !strings.Contains(hdrXML, want) {
			t.Errorf("encoded header.xml missing %s", want)
		}
	}
	secXML := readZipEntryText(t, out, "Contents/section0.xml")
	if !strings.Contains(secXML, `repeatHeader="0"`) {
		t.Errorf("encoded section0.xml missing repeatHeader=\"0\"")
	}
	if !strings.Contains(secXML, `repeatHeader="1"`) {
		t.Errorf("encoded section0.xml missing repeatHeader=\"1\"")
	}
}
