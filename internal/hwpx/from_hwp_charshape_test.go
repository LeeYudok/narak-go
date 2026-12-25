package hwpx

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/hwp"
	"narak/internal/xls/cfb"
)

func TestPAE_HWP_to_HWPX_CharShape_Spec(t *testing.T) {
	out, err := ConvertFromHWP(charShapeSpecHWP(t))
	if err != nil {
		t.Fatal(err)
	}
	header := zipEntry(t, out, "Contents/header.xml")
	section := zipEntry(t, out, "Contents/section0.xml")

	charID := charCode + 1
	fontID := fontCode + 1
	styleID := styleCode + 1
	paraID := paraCode + 1
	assertXML := func(part string, matches ...string) {
		t.Helper()
		for _, want := range matches {
			if !strings.Contains(part, want) {
				t.Errorf("missing %s", want)
			}
		}
	}

	for i, lang := range [...]string{"HANGUL", "LATIN", "HANJA", "JAPANESE", "OTHER", "SYMBOL", "USER"} {
		start := strings.Index(header, `<hh:fontface lang="`+lang+`"`)
		if start < 0 {
			t.Fatalf("missing font group %s", lang)
		}
		fontGroup, _, _ := strings.Cut(header[start:], "</hh:fontface>")
		assertXML(fontGroup, fmt.Sprintf(`<hh:font id="%d" face="Face-%s"`, fontID+i, lang))
	}
	assertXML(header,
		fmt.Sprintf(`<hh:charPr id="%d" height="1001"`, charID),
		fmt.Sprintf(`<hh:fontRef hangul="%d" latin="%d" hanja="%d" japanese="%d" other="%d" symbol="%d" user="%d"/>`,
			fontID, fontID+1, fontID+2, fontID+3, fontID+4, fontID+5, fontID+6),
		`<hh:ratio hangul="80" latin="81" hanja="82" japanese="83" other="84" symbol="85" user="86"/>`,
		`<hh:spacing hangul="-8" latin="-7" hanja="-6" japanese="-5" other="-4" symbol="-3" user="-2"/>`,
		`<hh:relSz hangul="90" latin="91" hanja="92" japanese="93" other="94" symbol="95" user="96"/>`,
		`<hh:offset hangul="2" latin="1" hanja="0" japanese="-1" other="-2" symbol="-3" user="-4"/>`,
		`<hh:ratio hangul="80" latin="110" hanja="82" japanese="83" other="84" symbol="85" user="86"/>`,
		fmt.Sprintf(`<hh:style id="%d" type="PARA" name="번호 &amp; 본문" engName="Numbered" paraPrIDRef="%d" charPrIDRef="%d" nextStyleIDRef="%d" langID="1042"`,
			styleID+1, paraID, charID, styleID+2),
		fmt.Sprintf(`<hh:style id="%d" type="CHAR" name="강조" engName="Emphasis" paraPrIDRef="%d" charPrIDRef="%d" nextStyleIDRef="%d"`,
			styleID+2, paraID+1, charID+1, styleID+1),
		`<hh:tabProperties itemCnt="2">`,
		`<hh:tabPr id="1" autoTabLeft="1" autoTabRight="1">`,
		`<hh:tabItem pos="3600" type="RIGHT" leader="DASH" unit="HWPUNIT"/>`,
		`<hh:tabItem pos="7200" type="RIGHT" leader="DASH"/>`,
		`<hh:numberings itemCnt="2"><hh:numbering id="1" start="3">`,
		`<hh:numbering id="2" start="4">`,
		fmt.Sprintf(`<hh:paraHead start="5" level="1" align="RIGHT" useInstWidth="1" autoIndent="1" widthAdjust="-10" textOffsetType="HWPUNIT" textOffset="50" numFormat="ROMAN_CAPITAL" charPrIDRef="%d" checkable="0">^1.&amp;</hh:paraHead>`, charID),
		`<hh:paraHead start="8" level="8"`,
		fmt.Sprintf(`<hh:paraPr id="%d" tabPrIDRef="1"`, paraID),
		`<hh:heading type="NUMBER" idRef="2" level="1"/><hh:breakSetting breakLatinWord="HYPHENATION" breakNonLatinWord="KEEP_WORD"`,
		`<hh:heading type="OUTLINE" idRef="0" level="7"/>`,
		`<hh:breakSetting breakLatinWord="BREAK_WORD" breakNonLatinWord="BREAK_WORD"`,
		`lineWrap="SQUEEZE"`,
	)
	assertXML(section,
		`tabStop="9600" tabStopVal="4800" tabStopUnit="HWPUNIT" outlineShapeIDRef="1"`,
		fmt.Sprintf(`paraPrIDRef="%d" styleIDRef="%d"`, paraID, styleID+1),
		fmt.Sprintf(`<hp:run charPrIDRef="%d"><hp:t>가 </hp:t></hp:run>`, charID),
		fmt.Sprintf(`<hp:run charPrIDRef="%d"><hp:t> A<hp:tab width="72000" leader="3" type="2"/>한<hp:lineBreak/>B</hp:t></hp:run>`, charID+1),
	)
}

// Build an uncompressed HWP from record payloads so the test exercises the
// binary reader and public conversion path without committing an opaque file.
func charShapeSpecHWP(t *testing.T) []byte {
	t.Helper()
	le := binary.LittleEndian
	encodeString := func(s string) []byte {
		units := utf16.Encode([]rune(s))
		b := le.AppendUint16(nil, uint16(len(units)))
		for _, u := range units {
			b = le.AppendUint16(b, u)
		}
		return b
	}
	idMappings := make([]byte, 18*4)
	le.PutUint32(idMappings[4:], 2)
	for i := 2; i <= 7; i++ {
		le.PutUint32(idMappings[i*4:], 1)
	}
	docInfo := hwp.EncodeRecord(hwp.TagIDMappings, 0, idMappings)
	add := func(tag uint16, b []byte) {
		docInfo = append(docInfo, hwp.EncodeRecord(tag, 0, b)...)
	}
	add(hwp.TagFaceName, []byte{0}) // Invalid entry must still occupy Hangul ID 0.
	for _, lang := range [...]string{"HANGUL", "LATIN", "HANJA", "JAPANESE", "OTHER", "SYMBOL", "USER"} {
		add(hwp.TagFaceName, append([]byte{0}, encodeString("Face-"+lang)...))
	}
	charShape := make([]byte, 56)
	le.PutUint16(charShape, 1) // The other languages all reference their local ID 0.
	le.PutUint32(charShape[42:], 1001)
	for i := range 7 {
		charShape[14+i] = byte(80 + i)
		charShape[21+i] = byte(i - 8)
		charShape[28+i] = byte(90 + i)
		charShape[35+i] = byte(2 - i)
	}
	add(hwp.TagCharShape, charShape)
	charShape[15] = 110 // Only a non-Hangul metric changes.
	add(hwp.TagCharShape, charShape)

	tab := make([]byte, 16)
	le.PutUint32(tab, 3)
	le.PutUint32(tab[4:], 1)
	le.PutUint32(tab[8:], 7200)
	tab[12], tab[13] = 1, 2
	add(hwp.TagTabDef, tab)

	head := make([]byte, 12)
	le.PutUint32(head, 2|4|8|16|(2<<5))
	le.PutUint16(head[4:], 65526) // -10
	le.PutUint16(head[6:], 50)
	firstLevel := append(head, encodeString("^1.&")...)
	numbering := append([]byte{}, firstLevel...)
	for range 6 {
		numbering = append(numbering, make([]byte, 14)...)
	}
	start := len(numbering)
	numbering = le.AppendUint16(numbering, 3)
	for range 7 {
		numbering = le.AppendUint32(numbering, 5)
	}
	numbering = append(numbering, make([]byte, 12)...)
	numbering = append(numbering, encodeString("^8.")...)
	numbering = append(numbering, make([]byte, 2*14)...)
	for range 3 {
		numbering = le.AppendUint32(numbering, 8)
	}
	add(hwp.TagNumbering, numbering)
	le.PutUint16(numbering[start:], 4)
	add(hwp.TagNumbering, numbering)

	paraShape := make([]byte, 58)
	le.PutUint32(paraShape, 1<<5|1<<7|2<<23|1<<25)
	le.PutUint32(paraShape[24:], 160)
	le.PutUint16(paraShape[30:], 2)
	add(hwp.TagParaShape, paraShape)
	le.PutUint32(paraShape, 2<<5|1<<23|6<<25)
	le.PutUint16(paraShape[30:], 0)
	le.PutUint32(paraShape[42:], 1)
	le.PutUint32(paraShape[54:], 7)
	add(hwp.TagParaShape, paraShape)
	add(hwp.TagStyle, append(append(encodeString("바탕글"), encodeString("Normal")...), 0, 0, 18, 4, 0, 0, 0, 0))
	add(hwp.TagStyle, append(append(encodeString("번호 & 본문"), encodeString("Numbered")...), 0, 2, 18, 4, 0, 0, 0, 0))
	add(hwp.TagStyle, append(append(encodeString("강조"), encodeString("Emphasis")...), 1, 1, 18, 4, 1, 0, 1, 0))

	// Raw UTF-16 positions include the section control and the eight-unit
	// inline tab. Put a space on either side of the shape boundary.
	text := []uint16{2, 0, 0, 0, 0, 0, 0, 2, '가', ' ', ' ', 'A',
		hwp.CtrlTab, 6464, 1, 0x0203, 0, 0, 0, hwp.CtrlTab, '한', hwp.CtrlLineBreak, 'B', hwp.CtrlParaBreak}
	var paraText []byte
	for _, u := range text {
		paraText = le.AppendUint16(paraText, u)
	}
	paraHeader := make([]byte, 24)
	le.PutUint32(paraHeader, uint32(len(text)))
	paraHeader[10] = 1
	le.PutUint16(paraHeader[12:], 2)
	section := hwp.EncodeRecord(hwp.TagParaHeader, 0, paraHeader)
	section = append(section, hwp.EncodeRecord(hwp.TagParaText, 1, paraText)...)
	shapes := make([]byte, 16)
	le.PutUint32(shapes[8:], 10)
	le.PutUint32(shapes[12:], 1)
	section = append(section, hwp.EncodeRecord(hwp.TagParaCharShape, 1, shapes)...)
	secDef := make([]byte, 30)
	copy(secDef, "dces")
	le.PutUint32(secDef[14:], 9600)
	le.PutUint16(secDef[18:], 1)
	section = append(section, hwp.EncodeRecord(hwp.TagCtrlHeader, 1, secDef)...)

	fileHeader := make([]byte, 256)
	copy(fileHeader, "HWP Document File")
	le.PutUint32(fileHeader[32:], 0x05010000)
	w := cfb.NewWriter()
	for _, stream := range []struct {
		path string
		data []byte
	}{{"FileHeader", fileHeader}, {"DocInfo", docInfo}, {"BodyText/Section0", section}} {
		if err := w.AddStream(stream.path, stream.data); err != nil {
			t.Fatal(err)
		}
	}
	b, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
