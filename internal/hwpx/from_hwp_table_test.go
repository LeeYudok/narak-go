package hwpx

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/hwp"
	"narak/internal/xls/cfb"
)

func TestPAE_HWP_to_HWPX_Table_Spec(t *testing.T) {
	for dir, side := range []string{"LEFT", "RIGHT", "TOP", "BOTTOM"} {
		t.Run(side, func(t *testing.T) {
			hwpxBytes, err := ConvertFromHWP(hwpTableFixture(t, uint32(dir)))
			if err != nil {
				t.Fatal(err)
			}
			type list struct {
				Direction string `xml:"textDirection,attr"`
				Wrap      string `xml:"lineWrap,attr"`
				Align     string `xml:"vertAlign,attr"`
				Paras     []struct {
					Runs []struct {
						Text   string    `xml:"t"`
						Tables []xmlNode `xml:"tbl"`
						Number xmlNode   `xml:"ctrl>autoNum"`
					} `xml:"run"`
				} `xml:"p"`
			}
			type cell struct {
				Attrs []xml.Attr `xml:",any,attr"`
				List  list       `xml:"subList"`
				Addr  xmlNode    `xml:"cellAddr"`
				Span  xmlNode    `xml:"cellSpan"`
				Size  xmlNode    `xml:"cellSz"`
				Pad   xmlNode    `xml:"cellMargin"`
			}
			type tableXML struct {
				Attrs   []xml.Attr `xml:",any,attr"`
				Size    xmlNode    `xml:"sz"`
				Pos     xmlNode    `xml:"pos"`
				Outer   xmlNode    `xml:"outMargin"`
				Inner   xmlNode    `xml:"inMargin"`
				Caption struct {
					Attrs []xml.Attr `xml:",any,attr"`
					List  list       `xml:"subList"`
				} `xml:"caption"`
				Rows []struct {
					Cells []cell `xml:"tc"`
				} `xml:"tr"`
			}
			section := zipEntry(t, hwpxBytes, "Contents/section0.xml")
			var body struct {
				Paras []struct {
					Runs []struct {
						Text string    `xml:"t"`
						Tbl  *tableXML `xml:"tbl"`
					} `xml:"run"`
				} `xml:"p"`
			}
			if err := xml.Unmarshal([]byte(section), &body); err != nil {
				t.Fatal(err)
			}
			if len(body.Paras) != 1 {
				t.Fatalf("body paragraphs = %d, want 1", len(body.Paras))
			}
			runs := body.Paras[0].Runs
			if len(runs) != 4 || runs[1].Text != "앞" || runs[2].Tbl == nil || runs[3].Text != "뒤" {
				t.Fatalf("table must stay between its text runs: %+v", runs)
			}
			table := runs[2].Tbl
			checkAttrs(t, table.Attrs, "textWrap", "SQUARE", "textFlow", "RIGHT_ONLY", "zOrder", "7", "rowCnt", "2", "colCnt", "3")
			checkAttrs(t, table.Size.Attrs, "width", "31111", "widthRelTo", "ABSOLUTE", "height", "5678", "heightRelTo", "ABSOLUTE", "protect", "1")
			checkAttrs(t, table.Pos.Attrs, "treatAsChar", "0", "affectLSpacing", "1", "flowWithText", "1", "allowOverlap", "1",
				"vertRelTo", "PARA", "horzRelTo", "PAGE", "vertAlign", "BOTTOM", "horzAlign", "CENTER", "vertOffset", "-385", "horzOffset", "800")
			checkAttrs(t, table.Inner.Attrs, "left", "51", "right", "52", "top", "53", "bottom", "54")
			checkAttrs(t, table.Outer.Attrs, "left", "21", "right", "22", "top", "23", "bottom", "24")
			checkAttrs(t, table.Caption.Attrs, "side", side, "fullSz", "1", "width", "5012", "gap", "603", "lastWidth", "31234")
			caption := table.Caption.List
			if len(caption.Paras) != 2 || len(caption.Paras[0].Runs) != 3 || len(caption.Paras[1].Runs) != 1 ||
				caption.Paras[0].Runs[0].Text != "표 " || caption.Paras[0].Runs[2].Text != "<제목>" ||
				caption.Paras[1].Runs[0].Text != "둘째 줄" {
				t.Fatalf("caption paragraphs = %+v", caption.Paras)
			}
			checkAttrs(t, caption.Paras[0].Runs[1].Number.Attrs, "num", "3", "numType", "TABLE")
			if len(table.Rows) != 2 || len(table.Rows[0].Cells) != 2 || len(table.Rows[1].Cells) != 1 {
				t.Fatalf("row/cell structure = %+v", table.Rows)
			}
			merged := table.Rows[0].Cells[0]
			checkAttrs(t, merged.Attrs, "hasMargin", "1", "header", "1")
			checkAttrs(t, merged.Addr.Attrs, "colAddr", "0", "rowAddr", "0")
			checkAttrs(t, merged.Span.Attrs, "colSpan", "2", "rowSpan", "2")
			checkAttrs(t, merged.Size.Attrs, "width", "20000", "height", "5678")
			checkAttrs(t, merged.Pad.Attrs, "left", "100", "right", "110", "top", "120", "bottom", "130")
			if merged.List.Align != "CENTER" || merged.List.Direction != "VERTICAL" || merged.List.Wrap != "SQUEEZE" {
				t.Errorf("merged cell formatting = %+v", merged.List)
			}
			empty := table.Rows[0].Cells[1]
			checkAttrs(t, empty.Attrs, "hasMargin", "0")
			checkAttrs(t, empty.Addr.Attrs, "colAddr", "2", "rowAddr", "0")
			checkAttrs(t, empty.Span.Attrs, "colSpan", "1", "rowSpan", "1")
			checkAttrs(t, empty.Size.Attrs, "width", "11111", "height", "0")
			if empty.List.Align != "BOTTOM" || len(empty.List.Paras) != 1 ||
				len(empty.List.Paras[0].Runs) != 1 || empty.List.Paras[0].Runs[0].Text != "" {
				t.Errorf("empty cell must contain one empty paragraph aligned to the bottom: %+v", empty.List)
			}
			nestedCell := table.Rows[1].Cells[0]
			checkAttrs(t, nestedCell.Addr.Attrs, "colAddr", "2", "rowAddr", "1")
			checkAttrs(t, nestedCell.Size.Attrs, "width", "11111", "height", "2678")
			// The nested table lives in this cell's first run, with its own row and text.
			paras := nestedCell.List.Paras
			if len(paras) != 1 || len(paras[0].Runs) != 1 || len(paras[0].Runs[0].Tables) != 1 {
				t.Fatalf("nested cell paragraphs = %+v", paras)
			}
			nested := paras[0].Runs[0].Tables[0]
			if !strings.Contains(nested.Source, "중첩 셀") || !strings.Contains(nested.Source, `treatAsChar="1"`) {
				t.Errorf("nested table missing inline placement or cell text: %s", nested.Source)
			}

			header := zipEntry(t, hwpxBytes, "Contents/header.xml")
			checkHWPTableBorders(t, header, table.Attrs, merged.Attrs)

			preview := zipEntry(t, hwpxBytes, "Preview/PrvText.txt")
			want := "앞뒤\r\n표 <제목>\r\n둘째 줄\r\n중첩 셀\r\n"
			if side == "RIGHT" || side == "BOTTOM" {
				want = "앞뒤\r\n중첩 셀\r\n표 <제목>\r\n둘째 줄\r\n"
			}
			if preview != want {
				t.Errorf("preview = %q, want %q", preview, want)
			}
		})
	}
}

type xmlNode struct {
	Attrs  []xml.Attr `xml:",any,attr"`
	Source string     `xml:",innerxml"`
}

func checkAttrs(t *testing.T, attrs []xml.Attr, pairs ...string) {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if got := tableAttr(attrs, pairs[i]); got != pairs[i+1] {
			t.Errorf("%s = %q, want %q", pairs[i], got, pairs[i+1])
		}
	}
}

func tableAttr(attrs []xml.Attr, name string) string {
	for _, attr := range attrs {
		if attr.Name == (xml.Name{Space: attr.Name.Space, Local: name}) {
			return attr.Value
		}
	}
	return ""
}

func checkHWPTableBorders(t *testing.T, header string, table, cell []xml.Attr) {
	t.Helper()
	var doc struct {
		Fills []struct {
			ID     string  `xml:"id,attr"`
			Left   xmlNode `xml:"leftBorder"`
			Right  xmlNode `xml:"rightBorder"`
			Top    xmlNode `xml:"topBorder"`
			Bottom xmlNode `xml:"bottomBorder"`
			Brush  xmlNode `xml:"fillBrush>winBrush"`
		} `xml:"refList>borderFills>borderFill"`
	}
	if err := xml.Unmarshal([]byte(header), &doc); err != nil {
		t.Fatal(err)
	}
	tableID, cellID := tableAttr(table, "borderFillIDRef"), tableAttr(cell, "borderFillIDRef")
	if tableID == cellID {
		t.Fatal("table border and cell border must reference different styles")
	}
	found := 0
	for _, fill := range doc.Fills {
		switch fill.ID {
		case tableID:
			found++
			checkAttrs(t, fill.Left.Attrs, "type", "DASH", "width", "0.12 mm", "color", "#112233")
			checkAttrs(t, fill.Right.Attrs, "type", "DOT")
			checkAttrs(t, fill.Top.Attrs, "type", "DOUBLE_SLIM")
			checkAttrs(t, fill.Bottom.Attrs, "type", "DASH_DOT")
			checkAttrs(t, fill.Brush.Attrs, "faceColor", "#AABBCC")
		case cellID:
			found++
			checkAttrs(t, fill.Left.Attrs, "type", "SLIM_THICK")
			checkAttrs(t, fill.Right.Attrs, "type", "THICK_SLIM")
			checkAttrs(t, fill.Top.Attrs, "type", "SLIM_THICK_SLIM")
			checkAttrs(t, fill.Bottom.Attrs, "type", "LONG_DASH")
			checkAttrs(t, fill.Brush.Attrs, "faceColor", "#AABBCC", "hatchColor", "#112233", "hatchStyle", "CROSS")
		}
	}
	if found != 2 {
		t.Errorf("found %d styles for table border %q and cell border %q", found, tableID, cellID)
	}
}

func hwpTableFixture(t *testing.T, side uint32) []byte {
	t.Helper()
	var section bytes.Buffer
	emit := func(tag, level uint16, data []byte) {
		section.Write(hwp.EncodeRecord(tag, level, data))
	}
	para := func(level uint16, before string, control uint16, id string, after string) {
		units := utf16.Encode([]rune(before))
		if control != 0 {
			units = append(units, control, uint16(id[3])|uint16(id[2])<<8, uint16(id[1])|uint16(id[0])<<8, 0, 0, 0, 0, control)
		}
		units = append(units, utf16.Encode([]rune(after))...)
		units = append(units, hwp.CtrlParaBreak)
		hdr := make([]byte, 22)
		binary.LittleEndian.PutUint32(hdr, uint32(len(units)))
		emit(hwp.TagParaHeader, level, hdr)
		var text []byte
		for _, u := range units {
			text = binary.LittleEndian.AppendUint16(text, u)
		}
		emit(hwp.TagParaText, level+1, text)
	}
	ctrl := func(level uint16, attrs uint32, y, x int32, width, height, z uint32) {
		data := make([]byte, 46)
		copy(data, " lbt")
		for i, value := range []uint32{attrs, uint32(y), uint32(x), width, height, z} {
			binary.LittleEndian.PutUint32(data[4+4*i:], value)
		}
		for i := range 4 {
			binary.LittleEndian.PutUint16(data[28+2*i:], uint16(21+i))
		}
		emit(hwp.TagCtrlHeader, level, data)
	}
	table := func(level, cols uint16, rowCellCounts ...uint16) {
		data := make([]byte, 22+2*len(rowCellCounts))
		binary.LittleEndian.PutUint16(data[4:], uint16(len(rowCellCounts)))
		binary.LittleEndian.PutUint16(data[6:], cols)
		for i := range 4 {
			binary.LittleEndian.PutUint16(data[10+2*i:], uint16(51+i))
		}
		for i, count := range rowCellCounts {
			binary.LittleEndian.PutUint16(data[18+2*i:], count)
		}
		binary.LittleEndian.PutUint16(data[18+2*len(rowCellCounts):], 1)
		emit(hwp.TagTable, level, data)
	}
	cell := func(level, count, opts, flags, col, row, colSpan, rowSpan uint16, w, h uint32, border uint16) {
		data := make([]byte, 47)
		binary.LittleEndian.PutUint16(data, count)
		for i, value := range []uint16{opts, flags, col, row, colSpan, rowSpan} {
			binary.LittleEndian.PutUint16(data[4+2*i:], value)
		}
		binary.LittleEndian.PutUint32(data[16:], w)
		binary.LittleEndian.PutUint32(data[20:], h)
		for i := range 4 {
			binary.LittleEndian.PutUint16(data[24+2*i:], uint16(100+10*i))
		}
		binary.LittleEndian.PutUint16(data[32:], border)
		emit(hwp.TagListHeader, level, data)
	}
	para(0, "앞", hwp.CtrlObject, "tbl ", "뒤")
	ctrl(1, 1<<2|2<<3|2<<5|1<<8|1<<10|1<<13|1<<14|4<<15|2<<18|1<<20|2<<24, -385, 800, 31111, 5678, 7)
	caption := make([]byte, 30)
	binary.LittleEndian.PutUint16(caption, 2)
	binary.LittleEndian.PutUint32(caption[8:], side|4)
	binary.LittleEndian.PutUint32(caption[12:], 5012)
	binary.LittleEndian.PutUint16(caption[16:], 603)
	binary.LittleEndian.PutUint32(caption[18:], 31234)
	emit(hwp.TagListHeader, 2, caption)
	para(2, "표 ", hwp.CtrlAutoNumber, "atno", "<제목>")
	number := make([]byte, 16)
	copy(number, "onta")
	binary.LittleEndian.PutUint32(number[4:], 4)
	binary.LittleEndian.PutUint16(number[8:], 3)
	emit(hwp.TagCtrlHeader, 3, number)
	para(2, "둘째 줄", 0, "", "")
	table(2, 3, 2, 1)
	cell(2, 0, 1|1<<3|1<<5, 5, 0, 0, 2, 2, 20000, 5678, 2)
	// A zero cell height is an explicit value found in HWP forms.
	cell(2, 0, 2<<5, 0, 2, 0, 1, 1, 11111, 0, 2)
	cell(2, 1, 0, 0, 2, 1, 1, 1, 11111, 2678, 2)
	para(2, "", hwp.CtrlObject, "tbl ", "")
	ctrl(3, 1|2<<3|2<<8|4<<15|2<<18|1<<21, 0, 0, 4000, 1000, 0)
	table(4, 1, 1)
	cell(4, 1, 0, 0, 0, 0, 1, 1, 4000, 1000, 1)
	para(4, "중첩 셀", 0, "", "")

	var docInfo bytes.Buffer
	for i, types := range [][4]byte{{2, 3, 8, 4}, {9, 10, 11, 6}} {
		data := make([]byte, 53)
		for j, typ := range types {
			data[2+6*j], data[3+6*j] = typ, 1
			binary.LittleEndian.PutUint32(data[4+6*j:], 0x332211)
		}
		binary.LittleEndian.PutUint32(data[32:], 1)
		binary.LittleEndian.PutUint32(data[36:], 0xCCBBAA)
		binary.LittleEndian.PutUint32(data[40:], 0x332211)
		pattern := uint32(0xFFFFFFFF)
		if i == 1 {
			pattern = 4
		}
		binary.LittleEndian.PutUint32(data[44:], pattern)
		docInfo.Write(hwp.EncodeRecord(hwp.TagBorderFill, 0, data))
	}
	fileHeader := make([]byte, 256)
	copy(fileHeader, "HWP Document File")
	binary.LittleEndian.PutUint32(fileHeader[32:], 0x05000500)
	w := cfb.NewWriter()
	for _, stream := range []struct {
		name string
		data []byte
	}{{"FileHeader", fileHeader}, {"DocInfo", docInfo.Bytes()}, {"BodyText/Section0", section.Bytes()}} {
		if err := w.AddStream(stream.name, stream.data); err != nil {
			t.Fatalf("fixture stream %s: %v", stream.name, err)
		}
	}
	data, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return data
}
