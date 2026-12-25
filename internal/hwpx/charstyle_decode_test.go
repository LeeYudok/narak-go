package hwpx

import (
	"testing"

	"narak/internal/docir"
)

// TestPAE_HWPX_CharStyles_Spec keeps the character shapes of a source HWPX
// (#118). The decoder ignored charPr, so every run took the body style: a
// report of 30 charPr came out with 7, lines wrapped differently and 115
// pages became 121. Font, size, bold, italic, underline, colour, letter
// spacing and shade must survive, per paragraph and per run, and an empty
// paragraph keeps the charPr that sets its line height.
func TestPAE_HWPX_CharStyles_Spec(t *testing.T) {
	title := &docir.CharStyle{Font: "맑은 고딕", SizePt: 13, Bold: true, Color: "#2F5496", Spacing: -5}
	code := &docir.CharStyle{SizePt: 10.5, Shade: "#EEEEEE"}
	doc := (&docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Text: "1. 점검 개요", CharStyle: title}},
		{Paragraph: &docir.Paragraph{Blank: true, CharStyle: &docir.CharStyle{SizePt: 20}}},
		{Paragraph: &docir.Paragraph{Runs: []docir.TextRun{
			{Text: "명령 "},
			{Text: "go test", CharStyle: code},
			{Text: " 결과는 ", CharStyle: &docir.CharStyle{Italic: true, Underline: true}},
			{Text: "통과"},
		}}},
		{Paragraph: &docir.Paragraph{Text: "제목 역할", Heading: 1}},
		{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{RowSpan: 1, ColSpan: 1,
			Paragraphs: []docir.Paragraph{{Text: "셀 글", CharStyle: &docir.CharStyle{SizePt: 9, Color: "#595959"}}}}}}},
	}}}}).Normalize()
	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}

	// A Hancom-like header: style 0 uses charPr 0, so its runs need no
	// CharStyle; charPr 1 differs only by size and bold.
	src := withSection(t, `<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>기본</hp:t></hp:run></hp:p>`+
		`<hp:p paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>앞 </hp:t></hp:run><hp:run charPrIDRef="0"><hp:t>이음 </hp:t></hp:run></hp:p>`)
	got, err := (Codec{}).Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range got.Sections[0].Blocks {
		if b.Paragraph.CharStyle != nil || len(b.Paragraph.Runs) != 0 {
			t.Fatalf("block %d in the style's own charPr got %+v runs=%d", i, b.Paragraph.CharStyle, len(b.Paragraph.Runs))
		}
	}
	if got.Sections[0].Blocks[1].Paragraph.Text != "앞 이음" {
		t.Fatalf("runs of one charPr joined as %q", got.Sections[0].Blocks[1].Paragraph.Text)
	}
}

// TestParaTextRuns checks how paragraph text is grouped by charPr.
func TestParaTextRuns(t *testing.T) {
	var pt paraText
	pt.startRun("1")
	pt.write("")
	pt.write("가")
	pt.write("나")
	pt.startRun("2")
	pt.write("다")
	if len(pt.segs) != 2 || pt.String() != "가나다" || pt.lastRun != "2" {
		t.Fatalf("segs = %+v", pt.segs)
	}
	pt.clearText()
	if pt.String() != "" || pt.charPr != "2" {
		t.Fatalf("clearText dropped the open run: %+v", pt)
	}
	pt.newParagraph()
	if pt.lastRun != "" || pt.charPr != "" {
		t.Fatalf("newParagraph kept %+v", pt)
	}
	refs := decodeRefs{styleChar: map[string]string{"0": "0"}, charStyles: map[string]docir.CharStyle{"0": {}, "1": {}, "2": {Bold: true}}}
	if refs.charStyleOf("", "0") != nil || refs.charStyleOf("0", "0") != nil || refs.charStyleOf("1", "0") != nil || refs.charStyleOf("9", "0") != nil {
		t.Fatal("default charPr gave a CharStyle")
	}
	if cs := refs.charStyleOf("2", "0"); cs == nil || !cs.Bold {
		t.Fatalf("charStyleOf(2) = %+v", cs)
	}
	if !sameCharStyle(nil, nil) || sameCharStyle(nil, &docir.CharStyle{}) || !sameCharStyle(&docir.CharStyle{Bold: true}, &docir.CharStyle{Bold: true}) {
		t.Fatal("sameCharStyle")
	}
}
