package hwpx

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/hwp"
)

func TestPAE_HWP_to_HWPX_SectionControls_Spec(t *testing.T) {
	payload := make([]byte, 20)
	copy(payload[0:4], "dloc")
	binary.LittleEndian.PutUint16(payload[4:6], 2<<2) // 2 columns, non-uniform
	binary.LittleEndian.PutUint16(payload[10:12], 400)
	binary.LittleEndian.PutUint16(payload[8:10], 18000)
	binary.LittleEndian.PutUint16(payload[12:14], 20000)

	cd, ok := hwp.ParseColDef(payload)
	if !ok || cd.Count != 2 || cd.Gaps[0] != 400 || len(cd.Widths) != 2 {
		t.Fatalf("ParseColDef = %+v, ok=%v", cd, ok)
	}
	colXML := buildColPrXML(cd, 1)
	if !strings.Contains(colXML, `colCount="2"`) || !strings.Contains(colXML, `width="18000"`) {
		t.Fatalf("unexpected colPr XML: %s", colXML)
	}

	reg := newStyleRegistry()
	var binItems []binItem
	nextID := 10
	hfXML := buildHeaderFooterXML(hwp.HeaderFooter{
		IsFooter: true,
		ApplyTo:  2,
		Paras:    []*hwp.Paragraph{{Text: "footer text"}},
	}, 1, hwp.DocStyles{}, nil, false, reg, &binItems, &nextID, nil)
	if !strings.Contains(hfXML, `<hp:footer`) || !strings.Contains(hfXML, `applyPageType="ODD"`) || !strings.Contains(hfXML, "footer text") {
		t.Fatalf("unexpected footer XML: %s", hfXML)
	}
}

func TestPAE_HWP_to_HWPX_NotesAndTextBox_Spec(t *testing.T) {
	reg := newStyleRegistry()
	var binItems []binItem
	nextID := 20

	fnXML := buildNoteXML(hwp.Note{
		IsEndNote: false,
		Number:    3,
		Paras:     []*hwp.Paragraph{{Text: "footnote body"}},
	}, 1, hwp.DocStyles{}, nil, false, reg, &binItems, &nextID, nil)
	if !strings.Contains(fnXML, `<hp:footNote`) || !strings.Contains(fnXML, `number="3"`) || !strings.Contains(fnXML, "footnote body") {
		t.Fatalf("unexpected footNote XML: %s", fnXML)
	}

	tbXML := buildTextBoxXML(hwp.TextBox{
		Width:  12000,
		Height: 4000,
		Paras:  []*hwp.Paragraph{{Text: "textbox body"}},
	}, 2, hwp.DocStyles{}, nil, false, reg, &binItems, &nextID, nil)
	if !strings.Contains(tbXML, `<hp:rect`) || !strings.Contains(tbXML, `<hp:drawText`) || !strings.Contains(tbXML, "textbox body") {
		t.Fatalf("unexpected textBox XML: %s", tbXML)
	}
}

func TestPAE_HWP_to_HWPX_PictureLayout_Spec(t *testing.T) {
	xmlStr := buildPicLayoutXML(PictureLayout{
		OrgW: 10000, OrgH: 8000,
		CurW: 5000, CurH: 4000,
		FlipH: true, FlipV: false,
		Angle:    90,
		ClipLeft: 100, ClipRight: 200, ClipTop: 50, ClipBottom: 60,
	})
	for _, want := range []string{
		`<hp:orgSz width="10000" height="8000"/>`,
		`<hp:curSz width="5000" height="4000"/>`,
		`<hp:flip horizontal="1" vertical="0"/>`,
		`<hp:rotationInfo angle="90"`,
		`<hp:imgClip left="100" right="200" top="50" bottom="60"/>`,
	} {
		if !strings.Contains(xmlStr, want) {
			t.Fatalf("missing %q in %s", want, xmlStr)
		}
	}
}

func TestPAE_HWP_to_HWPX_LineSegCache_Spec(t *testing.T) {
	valid := []hwp.LineSeg{
		{TextStartPos: 0, VertPos: 0, LineHeight: 1000, TextHeight: 1000, Baseline: 850, LineSpacing: 600, SegWidth: 42520},
		{TextStartPos: 12, VertPos: 1600, LineHeight: 1000, TextHeight: 1000, Baseline: 850, LineSpacing: 600, SegWidth: 42520},
	}
	if got := buildLineSegArrayXML(valid, 20); !strings.Contains(got, `<hp:linesegarray>`) || !strings.Contains(got, `textpos="12"`) {
		t.Fatalf("expected valid linesegarray, got %q", got)
	}

	// Stale cache (TextStartPos exceeds textRunes) must be rejected.
	if got := buildLineSegArrayXML(valid, 5); got != "" {
		t.Fatalf("expected empty string for stale lineseg cache, got %q", got)
	}
}

func TestPAE_HWP_to_HWPX_AnchoredLayoutControls_Spec(t *testing.T) {
	makeControl := func(id string, length int, children ...*hwp.Record) *hwp.Record {
		b := make([]byte, length)
		copy(b, id)
		return &hwp.Record{Tag: hwp.TagCtrlHeader, Data: b, Children: children}
	}
	paragraph := func(text string, children ...*hwp.Record) *hwp.Record {
		header := make([]byte, 22)
		var data []byte
		for _, unit := range utf16.Encode([]rune(text)) {
			data = binary.LittleEndian.AppendUint16(data, unit)
		}
		return &hwp.Record{Tag: hwp.TagParaHeader, Data: header, Children: append(
			[]*hwp.Record{{Tag: hwp.TagParaText, Data: data}}, children...)}
	}

	start := makeControl("dloc", 16)
	binary.LittleEndian.PutUint16(start.Data[4:], 0x1000|1<<2)
	column := makeControl("dloc", 16)
	binary.LittleEndian.PutUint16(column.Data[4:], 0x1000|1<<10|2<<2|1)
	binary.LittleEndian.PutUint16(column.Data[6:], 400)
	headerList := make([]byte, 18)
	binary.LittleEndian.PutUint32(headerList[2:], 2<<21)
	binary.LittleEndian.PutUint32(headerList[8:], 41000)
	binary.LittleEndian.PutUint32(headerList[12:], 2100)
	header := makeControl("daeh", 8, &hwp.Record{Tag: hwp.TagListHeader, Data: headerList, Children: []*hwp.Record{paragraph("Even header text")}})
	header.Data[4] = 1
	footer := makeControl("toof", 8, paragraph("Odd footer text"))
	footer.Data[4] = 2

	auto := makeControl("onta", 16)
	binary.LittleEndian.PutUint32(auto.Data[4:], 1)
	binary.LittleEndian.PutUint16(auto.Data[8:], 7)
	note := makeControl("  nf", 20, paragraph("Footnote text", auto))
	binary.LittleEndian.PutUint32(note.Data[4:], 7)
	binary.LittleEndian.PutUint16(note.Data[10:], ')')
	endnote := makeControl("  ne", 8, paragraph("Endnote text"))
	binary.LittleEndian.PutUint32(endnote.Data[4:], 2)

	list := &hwp.Record{Tag: hwp.TagListHeader, Data: make([]byte, 16)}
	binary.LittleEndian.PutUint32(list.Data[2:], 1<<21)
	binary.LittleEndian.PutUint16(list.Data[8:], 283)
	shape := &hwp.Record{Tag: hwp.TagShapeComponent, Children: []*hwp.Record{
		list, paragraph("Text box content", note), {Tag: hwp.TagShapeRectangle},
	}}
	box := makeControl(" osg", 36, shape)
	binary.LittleEndian.PutUint32(box.Data[8:], 12485)
	binary.LittleEndian.PutUint32(box.Data[12:], 9291)
	binary.LittleEndian.PutUint32(box.Data[16:], 12522)
	binary.LittleEndian.PutUint32(box.Data[20:], 5385)

	paras, err := hwp.Paragraphs([]*hwp.Record{
		paragraph("", start, header, footer), paragraph("Column boundary", column), paragraph("Body", box, endnote),
	})
	if err != nil {
		t.Fatal(err)
	}
	// These positions use offsets in the original paragraph text, before
	// removing the extended drawing and note markers.
	paras[2].Controls = []hwp.Control{{Code: 11, Pos: 1}, {Code: 17, Pos: 10}}
	var bins []binItem
	got := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	for _, want := range []string{
		`type="BalancedNewspaper" layout="RIGHT" colCount="2" sameSz="1" sameGap="400"`,
		"<hp:header ", `applyPageType="EVEN"`, "Even header text",
		`vertAlign="BOTTOM"`, `textWidth="41000" textHeight="2100"`,
		"<hp:footer ", `applyPageType="ODD"`, "Odd footer text",
		`<hp:drawText lastWidth="12522"`, `vertAlign="CENTER"`,
		`<hp:textMargin left="283"`, `vertOffset="12485" horzOffset="9291"`,
		`number="7" suffixChar="41"`, `<hp:autoNum num="7" numType="FOOTNOTE"`,
		"Footnote text", "Text box content", "<hp:endNote ", "Endnote text",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("section missing %s", want)
		}
	}
	if strings.Count(got, `colCount="1"`) != 1 {
		t.Error("initial default column control was duplicated")
	}
	rect, footnote, end := strings.Index(got, "<hp:rect "), strings.Index(got, "<hp:footNote "), strings.Index(got, "</hp:rect>")
	if rect < 0 || footnote < rect || end < footnote {
		t.Error("footnote was detached from its text box")
	}
}

// 표지 쪽은 번호를 감추고 다음 쪽에서 쪽 번호를 1로 다시 시작하는 보고서에서
// 새 번호 지정(nwno)이 빠지면 본문 쪽 번호가 한 쪽씩 밀린다 (#114).
func TestPAE_HWP_to_HWPX_NewPageNumber_Spec(t *testing.T) {
	control := func(data ...byte) *hwp.Record {
		return &hwp.Record{Tag: hwp.TagCtrlHeader, Data: data}
	}
	paragraph := func(text string, children ...*hwp.Record) *hwp.Record {
		var data []byte
		for _, unit := range utf16.Encode([]rune(text)) {
			data = binary.LittleEndian.AppendUint16(data, unit)
		}
		return &hwp.Record{Tag: hwp.TagParaHeader, Data: make([]byte, 22), Children: append(
			[]*hwp.Record{{Tag: hwp.TagParaText, Data: data}}, children...)}
	}
	cover := paragraph("Cover",
		control('d', 'h', 'g', 'p', 32, 0, 0, 0),
		control('p', 'n', 'g', 'p', 0, 5, 0, 0, 0, 0, 0, 0, 0, 0, '-', 0))
	body := paragraph("Body",
		control('o', 'n', 'w', 'n', 0, 0, 0, 0, 1, 0),
		control('o', 'n', 'w', 'n', 4, 0, 0, 0, 7, 0),
		control('o', 'n', 'w', 'n', 9, 0, 0, 0, 2, 0))
	paras, err := hwp.Paragraphs([]*hwp.Record{cover, body})
	if err != nil {
		t.Fatal(err)
	}
	var bins []binItem
	got := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	for _, want := range []string{
		`<hp:pageHiding hideHeader="0" hideFooter="0" hideMasterPage="0" hideBorder="0" hideFill="0" hidePageNum="1"/>`,
		`<hp:pageNum pos="BOTTOM_CENTER" formatType="DIGIT" sideChar="-"/>`,
		`<hp:ctrl><hp:newNum num="1" numType="PAGE"/></hp:ctrl>`,
		`<hp:newNum num="7" numType="TABLE"/>`,
		`<hp:newNum num="2" numType="PAGE"/>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("section missing %s", want)
		}
	}
	if hide, renum := strings.Index(got, "<hp:pageHiding "), strings.Index(got, "<hp:newNum "); hide < 0 || renum < hide {
		t.Error("new page number must follow the cover page controls")
	}
}

func TestPAE_HWP_to_HWPX_LineSegPreserved_Spec(t *testing.T) {
	makeSegs := func(rows [][9]uint32) *hwp.Record {
		var raw []byte
		for _, row := range rows {
			for _, w := range row {
				raw = binary.LittleEndian.AppendUint32(raw, w)
			}
		}
		return &hwp.Record{Tag: hwp.TagParaLineSeg, Data: raw}
	}
	makePara := func(text string, children ...*hwp.Record) *hwp.Record {
		var data []byte
		for _, u := range utf16.Encode([]rune(text)) {
			data = binary.LittleEndian.AppendUint16(data, u)
		}
		data = binary.LittleEndian.AppendUint16(data, hwp.CtrlParaBreak)
		return &hwp.Record{
			Tag:  hwp.TagParaHeader,
			Data: make([]byte, 22),
			Children: append([]*hwp.Record{
				{Tag: hwp.TagParaText, Data: data},
			}, children...),
		}
	}

	p1 := makePara("한 줄 헤더 박스", makeSegs([][9]uint32{{0, 0, 1600, 1600, 1360, 800, 0, 15604, 393216}}))
	p2 := makePara("첫 줄 내용과 둘째 줄 내용", makeSegs([][9]uint32{
		{0, 0, 1000, 1000, 850, 500, 0, 38388, 393216},
		{6, 1500, 1000, 1000, 850, 500, 0, 38388, 393216},
	}))
	paras, err := hwp.Paragraphs([]*hwp.Record{p1, p2})
	if err != nil {
		t.Fatal(err)
	}
	var bins []binItem
	got := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	for _, want := range []string{
		`<hp:linesegarray><hp:lineseg textpos="0" vertpos="0" vertsize="1600" textheight="1600" baseline="1360" spacing="800" horzpos="0" horzsize="15604" flags="393216"/></hp:linesegarray>`,
		`<hp:lineseg textpos="6" vertpos="1500" vertsize="1000" textheight="1000" baseline="850" spacing="500" horzpos="0" horzsize="38388" flags="393216"/>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("section missing %s", want)
		}
	}

	// When an unhandled 8-unit control shifts the text axis on a multi-line
	// paragraph, linesegarray must be omitted so Hancom never sees out-of-range textpos.
	paras[1].Controls = append([]hwp.Control{{Code: hwp.CtrlBookmark, Pos: 0}}, paras[1].Controls...)
	gotDropped := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	if strings.Contains(gotDropped, `textpos="6"`) {
		t.Error("multi-line linesegarray must be omitted when an unhandled control shifts axis")
	}
}

func TestPAE_HWP_to_HWPX_LineShape_Spec(t *testing.T) {
	ctrl := make([]byte, 36)
	copy(ctrl, " osg")
	binary.LittleEndian.PutUint32(ctrl[4:], 1|(3<<21))
	binary.LittleEndian.PutUint32(ctrl[16:], 48240)
	binary.LittleEndian.PutUint32(ctrl[20:], 1)
	binary.LittleEndian.PutUint32(ctrl[24:], 1)

	sc := make([]byte, 8+42+2+48+96+13)
	copy(sc[0:4], "nil$")
	copy(sc[4:8], "nil$")
	binary.LittleEndian.PutUint32(sc[8+12:], 100)
	binary.LittleEndian.PutUint32(sc[8+16:], 100)
	binary.LittleEndian.PutUint32(sc[8+20:], 48240)
	binary.LittleEndian.PutUint16(sc[8+42:], 1)
	// Identity trans, scale(482.4, 0), identity rot
	binary.LittleEndian.PutUint64(sc[8+42+2:], 0x3ff0000000000000)
	binary.LittleEndian.PutUint64(sc[8+42+2+32:], 0x3ff0000000000000)
	binary.LittleEndian.PutUint64(sc[8+42+2+48:], 0x407e266666666666)
	binary.LittleEndian.PutUint64(sc[8+42+2+48+48:], 0x3ff0000000000000)
	binary.LittleEndian.PutUint64(sc[8+42+2+48+48+32:], 0x3ff0000000000000)
	border := sc[8+42+2+48+96:]
	binary.LittleEndian.PutUint32(border[0:], 0x00999999)
	binary.LittleEndian.PutUint32(border[4:], 141)
	binary.LittleEndian.PutUint32(border[8:], 1)

	lineData := make([]byte, 16)
	binary.LittleEndian.PutUint32(lineData[8:], 100)
	binary.LittleEndian.PutUint32(lineData[12:], 100)

	lineCtrl := &hwp.Record{
		Tag:  hwp.TagCtrlHeader,
		Data: ctrl,
		Children: []*hwp.Record{{
			Tag:      hwp.TagShapeComponent,
			Data:     sc,
			Children: []*hwp.Record{{Tag: hwp.TagShapeLine, Data: lineData}},
		}},
	}
	footerPara := &hwp.Record{
		Tag:      hwp.TagParaHeader,
		Data:     make([]byte, 22),
		Children: []*hwp.Record{{Tag: hwp.TagParaText, Data: nil}, lineCtrl},
	}
	footer := &hwp.Record{Tag: hwp.TagCtrlHeader, Data: []byte("toof\x00\x00\x00\x00"), Children: []*hwp.Record{footerPara}}
	body := &hwp.Record{Tag: hwp.TagParaHeader, Data: make([]byte, 22), Children: []*hwp.Record{{Tag: hwp.TagParaText, Data: nil}, footer}}

	paras, err := hwp.Paragraphs([]*hwp.Record{body})
	if err != nil {
		t.Fatal(err)
	}
	var bins []binItem
	got := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	for _, want := range []string{
		"<hp:footer ",
		"<hp:line ",
		`color="#999999" width="141" style="SOLID"`,
		`<hc:scaMatrix e1="482.4"`,
		`<hc:startPt x="0" y="0"/><hc:endPt x="100" y="100"/>`,
		`<hp:sz width="48240" widthRelTo="PAPER" height="1" heightRelTo="PAPER"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("footer line missing %s in:\n%s", want, got)
		}
	}
}

func TestPAE_HWP_to_HWPX_PicturePlacement_Spec(t *testing.T) {
	ctrl := make([]byte, 36)
	copy(ctrl[0:4], " osg")
	// treatAsChar=0, vertRelTo=PAGE (1<<3), horzRelTo=COLUMN (2<<8), flowWithText=1 (1<<13), textWrap=SQUARE (0<<21)
	attrs := uint32((1 << 3) | (2 << 8) | (1 << 13))
	binary.LittleEndian.PutUint32(ctrl[4:8], attrs)
	binary.LittleEndian.PutUint32(ctrl[8:12], 1400)
	binary.LittleEndian.PutUint32(ctrl[12:16], 2800)
	binary.LittleEndian.PutUint32(ctrl[16:20], 15000)
	binary.LittleEndian.PutUint32(ctrl[20:24], 10000)
	binary.LittleEndian.PutUint32(ctrl[24:28], 4)
	binary.LittleEndian.PutUint16(ctrl[28:30], 120)
	binary.LittleEndian.PutUint16(ctrl[30:32], 130)
	binary.LittleEndian.PutUint16(ctrl[32:34], 140)
	binary.LittleEndian.PutUint16(ctrl[34:36], 150)

	sc := make([]byte, 196)
	copy(sc[0:4], "$pic")
	copy(sc[4:8], "$pic")
	binary.LittleEndian.PutUint32(sc[20:24], 20000)
	binary.LittleEndian.PutUint32(sc[24:28], 16000)
	binary.LittleEndian.PutUint32(sc[28:32], 15000)
	binary.LittleEndian.PutUint32(sc[32:36], 10000)
	binary.LittleEndian.PutUint32(sc[36:40], 1) // FlipH
	binary.LittleEndian.PutUint16(sc[40:42], 90)
	binary.LittleEndian.PutUint32(sc[42:46], 7500)
	binary.LittleEndian.PutUint32(sc[46:50], 5000)
	binary.LittleEndian.PutUint16(sc[50:52], 1)
	one := uint64(0x3ff0000000000000)
	for k := range 3 {
		binary.LittleEndian.PutUint64(sc[52+48*k:], one)
		binary.LittleEndian.PutUint64(sc[52+48*k+32:], one)
	}

	picData := make([]byte, 90)
	binary.LittleEndian.PutUint32(picData[44:48], 50)
	binary.LittleEndian.PutUint32(picData[48:52], 60)
	binary.LittleEndian.PutUint32(picData[52:56], 19000)
	binary.LittleEndian.PutUint32(picData[56:60], 15000)
	binary.LittleEndian.PutUint16(picData[60:62], 10)
	binary.LittleEndian.PutUint16(picData[62:64], 20)
	binary.LittleEndian.PutUint16(picData[64:66], 30)
	binary.LittleEndian.PutUint16(picData[66:68], 40)
	picData[70] = 1 // GRAY_SCALE
	binary.LittleEndian.PutUint16(picData[71:73], 1)
	binary.LittleEndian.PutUint32(picData[82:86], 20000)
	binary.LittleEndian.PutUint32(picData[86:90], 16000)

	picCtrl := &hwp.Record{
		Tag:  hwp.TagCtrlHeader,
		Data: ctrl,
		Children: []*hwp.Record{{
			Tag:      hwp.TagShapeComponent,
			Data:     sc,
			Children: []*hwp.Record{{Tag: hwp.TagShapePicture, Data: picData}},
		}},
	}
	paraRec := &hwp.Record{
		Tag:      hwp.TagParaHeader,
		Data:     make([]byte, 22),
		Children: []*hwp.Record{{Tag: hwp.TagParaText, Data: nil}, picCtrl},
	}
	paras, err := hwp.Paragraphs([]*hwp.Record{paraRec})
	if err != nil {
		t.Fatal(err)
	}
	styles := hwp.DocStyles{
		BinData: []hwp.BinDataEntry{{StorageID: 1, Extension: "png", Compress: 2}},
	}
	binMap := map[string][]byte{
		"BIN0001.png": {0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
	}
	var bins []binItem
	var warnings []string
	got := buildHWPToHWPXSection(paras, buildPagePrXML(nil), styles, binMap, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, &warnings)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(bins) != 1 || bins[0].id != "image1" {
		t.Fatalf("unexpected binItems: %+v", bins)
	}
	for _, want := range []string{
		`zOrder="4" numberingType="PICTURE" textWrap="SQUARE" textFlow="BOTH_SIDES"`,
		`<hp:orgSz width="20000" height="16000"/>`,
		`<hp:curSz width="15000" height="10000"/>`,
		`<hp:flip horizontal="1" vertical="0"/>`,
		`<hp:rotationInfo angle="90" centerX="7500" centerY="5000" rotateimage="1"/>`,
		`<hc:img binaryItemIDRef="image1" bright="0" contrast="0" effect="GRAY_SCALE" alpha="0"/>`,
		`<hp:imgClip left="50" right="19000" top="60" bottom="15000"/>`,
		`<hp:inMargin left="10" right="20" top="30" bottom="40"/>`,
		`<hp:imgDim dimwidth="20000" dimheight="16000"/>`,
		`<hp:pos treatAsChar="0" affectLSpacing="0" flowWithText="1" allowOverlap="0" holdAnchorAndSO="0" vertRelTo="PAGE" horzRelTo="COLUMN" vertAlign="TOP" horzAlign="LEFT" vertOffset="1400" horzOffset="2800"/>`,
		`<hp:outMargin left="120" right="130" top="140" bottom="150"/>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("picture XML missing %s in:\n%s", want, got)
		}
	}
}

func TestPAE_HWP_to_HWPX_UnsupportedObjectsWarn_Spec(t *testing.T) {
	makeGSO := func(childTag uint16) *hwp.Record {
		ctrl := make([]byte, 36)
		copy(ctrl[0:4], " osg")
		return &hwp.Record{
			Tag:  hwp.TagCtrlHeader,
			Data: ctrl,
			Children: []*hwp.Record{{
				Tag:      hwp.TagShapeComponent,
				Children: []*hwp.Record{{Tag: childTag}},
			}},
		}
	}
	eqCtrl := &hwp.Record{Tag: hwp.TagCtrlHeader, Data: []byte("deqe")}
	paraRec := &hwp.Record{
		Tag:  hwp.TagParaHeader,
		Data: make([]byte, 22),
		Children: []*hwp.Record{
			{Tag: hwp.TagParaText, Data: nil},
			makeGSO(hwp.TagShapeContainer),
			makeGSO(hwp.TagShapeEllipse),
			makeGSO(hwp.TagShapePicture),
			eqCtrl,
		},
	}
	paras, err := hwp.Paragraphs([]*hwp.Record{paraRec})
	if err != nil {
		t.Fatal(err)
	}
	var bins []binItem
	var warnings []string
	_ = buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, &warnings)

	want := []string{
		"hwpx: skipped grouped shape container (SHAPE_COMPONENT_CONTAINER)",
		"hwpx: skipped unsupported drawing shape (SHAPE_COMPONENT_ELLIPSE)",
		"hwpx: skipped picture with unresolved BinData",
		"hwpx: skipped unsupported control (eqed)",
	}
	if len(warnings) != len(want) {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}
	for i := range want {
		if warnings[i] != want[i] {
			t.Errorf("warning[%d] = %q, want %q", i, warnings[i], want[i])
		}
	}
}
