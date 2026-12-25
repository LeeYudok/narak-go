package hwp

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func TestSectionLayoutControls(t *testing.T) {
	columns := make([]byte, 16)
	copy(columns, "dloc")
	binary.LittleEndian.PutUint16(columns[4:], 2<<2)
	binary.LittleEndian.PutUint16(columns[10:], 320)
	binary.LittleEndian.PutUint16(columns[8:], 3000)
	binary.LittleEndian.PutUint16(columns[12:], 4800)

	records := []*Record{{Children: []*Record{
		{Tag: TagCtrlHeader, Data: []byte("dloc")},
		{Tag: TagCtrlHeader, Data: columns},
		{Tag: TagCtrlHeader, Data: []byte{'d', 'a', 'e', 'h', 1, 0, 0, 0}, Children: []*Record{testParagraph("Even header")}},
		{Tag: TagCtrlHeader, Data: []byte{'t', 'o', 'o', 'f', 2, 0, 0, 0}, Children: []*Record{testParagraph("Odd footer")}},
	}}}
	got, ok := SectionColDef(records)
	want := ColDef{Count: 2, Widths: []uint16{3000, 4800}, Gaps: []uint16{320, 0}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("columns = %+v, %v, want %+v", got, ok, want)
	}
	if _, ok := SectionColDef([]*Record{{Tag: TagCtrlHeader, Data: []byte("dloc")}}); ok {
		t.Error("incomplete column header accepted")
	}
	parts := SectionHeadersFooters(records)
	if len(parts) != 2 {
		t.Fatalf("header/footer count = %d", len(parts))
	}
	for i, text := range []string{"Even header", "Odd footer"} {
		p := parts[i]
		if p.IsFooter != (i == 1) || p.ApplyTo != uint8(i+1) || len(p.Paras) != 1 || p.Paras[0].Text != text {
			t.Errorf("header/footer %d = %+v, want %q", i, p, text)
		}
	}
}

func TestExtractNotesAndTextBoxes(t *testing.T) {
	box := make([]byte, 20)
	copy(box, " osg")
	binary.LittleEndian.PutUint32(box[12:], 1200)
	binary.LittleEndian.PutUint32(box[16:], 800)
	records := []*Record{{Children: []*Record{
		{Tag: TagCtrlHeader, Data: append([]byte("  nf"), 2, 0, 0, 0), Children: []*Record{testParagraph("Footnote")}},
		{Tag: TagCtrlHeader, Data: append([]byte("  ne"), 3, 0, 0, 0), Children: []*Record{testParagraph("Endnote")}},
		{Tag: TagCtrlHeader, Data: []byte(" osg")},
		{Tag: TagCtrlHeader, Data: box, Children: []*Record{testParagraph("Box text")}},
	}}}
	notes, boxes := ExtractNotesAndTextBoxes(records)
	if len(notes) != 2 || len(boxes) != 1 {
		t.Fatalf("notes = %+v, boxes = %+v", notes, boxes)
	}
	for i, text := range []string{"Footnote", "Endnote"} {
		n := notes[i]
		if n.IsEndNote != (i == 1) || n.Number != uint16(i+2) || len(n.Paras) != 1 || n.Paras[0].Text != text {
			t.Errorf("note %d = %+v, want %q", i, n, text)
		}
	}
	b := boxes[0]
	if b.Width != 1200 || b.Height != 800 || len(b.Paras) != 1 || b.Paras[0].Text != "Box text" {
		t.Errorf("box = %+v", b)
	}
}

func TestParseAndValidateLineSegs(t *testing.T) {
	flags := uint32(0x10000)
	words := [][9]uint32{{0, 10, 100, 80, 60, 20, 5, 1200, flags}, {5, 140, 100, 80, 60, 20, 5, 1000, 0}}
	var raw []byte
	for _, line := range words {
		for _, word := range line {
			raw = binary.LittleEndian.AppendUint32(raw, word)
		}
	}
	want := []LineSeg{
		{TextStartPos: 0, VertPos: 10, LineHeight: 100, TextHeight: 80, Baseline: 60, LineSpacing: 20, HorzStart: 5, SegWidth: 1200, Flags: flags},
		{TextStartPos: 5, VertPos: 140, LineHeight: 100, TextHeight: 80, Baseline: 60, LineSpacing: 20, HorzStart: 5, SegWidth: 1000},
	}
	got := ParseLineSegs(raw)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("line segments = %+v, want %+v", got, want)
	}
	if !ValidLineSegs(got, 8) || ValidLineSegs(got, 4) {
		t.Error("line-segment text bounds not enforced")
	}
	got[1].VertPos = -10
	if ValidLineSegs(got, 8) || len(ParseLineSegs(raw[:35])) != 0 {
		t.Error("invalid line-segment layout accepted")
	}
	// A page-start flag resets VertPos to 0 on a multi-page paragraph.
	got[1].VertPos = 0
	got[1].Flags = 1
	if !ValidLineSegs(got, 8) {
		t.Error("page-start VertPos reset rejected")
	}
}

func TestDecodeLineShape(t *testing.T) {
	ctrl := make([]byte, 36)
	copy(ctrl, " osg")
	binary.LittleEndian.PutUint32(ctrl[4:], 1|(3<<21)) // treatAsChar + IN_FRONT_OF_TEXT
	binary.LittleEndian.PutUint32(ctrl[16:], 48240)
	binary.LittleEndian.PutUint32(ctrl[20:], 1)
	binary.LittleEndian.PutUint32(ctrl[24:], 2)

	sc := make([]byte, 8+42+2+48+96+13)
	copy(sc[0:4], "nil$")
	copy(sc[4:8], "nil$")
	binary.LittleEndian.PutUint32(sc[8+12:], 100)
	binary.LittleEndian.PutUint32(sc[8+16:], 100)
	binary.LittleEndian.PutUint32(sc[8+20:], 48240)
	binary.LittleEndian.PutUint32(sc[8+24:], 0)
	binary.LittleEndian.PutUint16(sc[8+42:], 1) // 1 scale/rot pair
	putIdentityMatrix(sc[8+42+2:])
	putIdentityMatrix(sc[8+42+2+48:])
	binary.LittleEndian.PutUint64(sc[8+42+2+48:], 0x407e266666666666) // 482.4
	putIdentityMatrix(sc[8+42+2+48+48:])
	border := sc[8+42+2+48+96:]
	binary.LittleEndian.PutUint32(border[0:], 0x00999999)
	binary.LittleEndian.PutUint32(border[4:], 141)
	binary.LittleEndian.PutUint32(border[8:], 1) // SOLID

	lineData := make([]byte, 18)
	binary.LittleEndian.PutUint32(lineData[8:], 100)
	binary.LittleEndian.PutUint32(lineData[12:], 100)
	binary.LittleEndian.PutUint16(lineData[16:], 1)

	rec := &Record{
		Tag:  TagCtrlHeader,
		Data: ctrl,
		Children: []*Record{{
			Tag:      TagShapeComponent,
			Data:     sc,
			Children: []*Record{{Tag: TagShapeLine, Data: lineData}},
		}},
	}
	ln, ok := DecodeLineShape(rec)
	if !ok {
		t.Fatal("DecodeLineShape returned false")
	}
	if ln.LineColor != "#999999" || ln.LineWidth != 141 || ln.LineStyle != 1 || ln.EndX != 100 || !ln.IsReverseHV || ln.Placement.Width != 48240 {
		t.Fatalf("unexpected LineShape: %+v", ln)
	}
	if _, ok := DecodeLineShape(&Record{Tag: TagCtrlHeader, Data: make([]byte, 4)}); ok {
		t.Error("short ctrl header should fail DecodeLineShape")
	}
	if _, ok := DecodeLineShape(&Record{Tag: TagCtrlHeader, Data: ctrl}); ok {
		t.Error("missing SHAPE_COMPONENT should fail DecodeLineShape")
	}
}

func TestPageDisplayControls(t *testing.T) {
	num := make([]byte, 16)
	copy(num, "pngp")
	binary.LittleEndian.PutUint32(num[4:], 2|6<<8)
	binary.LittleEndian.PutUint16(num[14:], '-')
	got, ok := DecodePageNum(num)
	if !ok || got.Format != 2 || got.Pos != 6 || got.Side != '-' {
		t.Errorf("page number = %+v, present %v", got, ok)
	}
	if _, ok := DecodePageNum(num[:6]); ok {
		t.Error("short page-number control accepted")
	}
	hide := []byte{'d', 'h', 'g', 'p', 1 | 4 | 32, 0, 0, 0}
	hiding, ok := DecodePageHiding(hide)
	if !ok || hiding != (PageHiding{Header: true, MasterPage: true, PageNum: true}) {
		t.Errorf("page hiding = %+v, present %v", hiding, ok)
	}
	if _, ok := DecodePageHiding(num); ok {
		t.Error("non-hiding control accepted")
	}
	renum := []byte{'o', 'n', 'w', 'n', 0xF0 | 4, 0, 0, 0, 3, 0}
	nn, ok := DecodeNewNumber(renum)
	if !ok || nn != (NewNumber{Kind: 4, Number: 3}) {
		t.Errorf("new number = %+v, present %v", nn, ok)
	}
	if _, ok := DecodeNewNumber(renum[:9]); ok {
		t.Error("short new-number control accepted")
	}
	if _, ok := DecodeNewNumber(hide); ok {
		t.Error("non-new-number control accepted")
	}
}
