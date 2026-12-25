package hwp

import (
	"encoding/binary"
	"fmt"
)

// CtrlID returns the four-character control id of a CTRL_HEADER payload
// (spec 표 64), in reading order, e.g. "tbl ", "secd", "cold", "gso ".
// The file stores it as a little-endian MAKE_4CHID, so bytes are reversed.
func CtrlID(b []byte) string {
	if len(b) < 4 {
		return ""
	}
	return string([]byte{b[3], b[2], b[1], b[0]})
}

// Table is the fixed part of HWPTAG_TABLE (spec 표 75). Cells are filled in
// by Paragraphs from the LIST_HEADER records that follow it.
type Table struct {
	Attrs       uint32 // 표 76
	Rows        uint16
	Cols        uint16
	CellSpacing uint16    // HWPUNIT16; zero when the payload is too short
	Padding     [4]uint16 // inner margins left, right, top, bottom (HWPUNIT16)
	BorderFill  uint16    // 1-based BORDER_FILL ID of the table, 0 when absent
	OutMargin   [4]uint16 // outer margins left, right, top, bottom, from the CTRL_HEADER
	Placement   ObjectPlacement
	Cells       []*Cell
	Caption     Caption
}

// ObjectPlacement holds the common object geometry from the table CTRL_HEADER.
type ObjectPlacement struct {
	Present                bool
	Attrs                  uint32
	VertOffset, HorzOffset int32
	Width, Height          uint32
	ZOrder                 int32
}

// Caption is a table's caption list: the LIST_HEADER (spec 표 65 + 표 72)
// and paragraphs a 한글 writer puts between the tbl CTRL_HEADER and its
// TABLE record. Paragraphs is empty when the table has no caption.
type Caption struct {
	Dir              CaptionDir
	ListAttrs        uint32
	FullSize         uint32 // bit 2 of the caption attributes, normalized to 0 or 1
	Width, LastWidth uint32
	Gap              uint16
	Paragraphs       []*Paragraph
}

// CaptionDir is the caption side, bits 0-1 of the caption attributes (표 73).
type CaptionDir uint8

const (
	CaptionLeft CaptionDir = iota
	CaptionRight
	CaptionTop
	CaptionBottom
)

// Before reports whether the caption reads before the table body.
func (c Caption) Before() bool { return c.Dir == CaptionLeft || c.Dir == CaptionTop }

func decodeCaption(b []byte) Caption {
	c := Caption{Dir: CaptionBottom}
	if list, err := DecodeListHeader(b); err == nil {
		c.ListAttrs = list.Attrs
	}
	if len(b) >= 12 {
		attrs := binary.LittleEndian.Uint32(b[8:])
		c.Dir = CaptionDir(attrs & 3)
		c.FullSize = (attrs >> 2) & 1
	}
	if len(b) >= 22 {
		c.Width = binary.LittleEndian.Uint32(b[12:])
		c.Gap = binary.LittleEndian.Uint16(b[16:])
		c.LastWidth = binary.LittleEndian.Uint32(b[18:])
	}
	return c
}

// DecodeTable decodes the fixed leading fields of a TABLE payload.
func DecodeTable(b []byte) (Table, error) {
	if len(b) < 8 {
		return Table{}, fmt.Errorf("hwprec: TABLE is %d bytes, want >= 8", len(b))
	}
	t := Table{
		Attrs: binary.LittleEndian.Uint32(b[0:]),
		Rows:  binary.LittleEndian.Uint16(b[4:]),
		Cols:  binary.LittleEndian.Uint16(b[6:]),
	}
	if len(b) >= 10 {
		t.CellSpacing = binary.LittleEndian.Uint16(b[8:])
	}
	if len(b) >= 18 {
		for i := range t.Padding {
			t.Padding[i] = binary.LittleEndian.Uint16(b[10+2*i:])
		}
		// Cell counts (one UINT16 per row) come before the BORDER_FILL ID.
		if off := 18 + 2*int(t.Rows); len(b) >= off+2 {
			t.BorderFill = binary.LittleEndian.Uint16(b[off:])
		}
	}
	return t, nil
}

// ListHeader is the leading part of every HWPTAG_LIST_HEADER (spec 표 65).
type ListHeader struct {
	ParaCount int16
	Attrs     uint32
}

// DecodeListHeader decodes the six bytes every LIST_HEADER starts with.
func DecodeListHeader(b []byte) (ListHeader, error) {
	if len(b) < 6 {
		return ListHeader{}, fmt.Errorf("hwprec: LIST_HEADER is %d bytes, want >= 6", len(b))
	}
	return ListHeader{int16(binary.LittleEndian.Uint16(b[0:])), binary.LittleEndian.Uint32(b[2:])}, nil
}

// Cell is a table cell: the LIST_HEADER of a table's cell list plus the
// 26-byte 셀 속성 (spec 표 80).
//
// The cell attributes start at byte 8 of the payload, not at byte 6 as a
// literal reading of 표 79 (표 65 + 표 80) gives: two bytes the specification
// does not list sit between them. At offset 6, 406 of the 822 cells in the
// bundled fixture land outside their tables; at 8, all 822 tile their tables
// exactly. Producers seen so far: 한글 5.0.5.0.
type Cell struct {
	ListHeader
	Col, Row         uint16
	ColSpan, RowSpan uint16
	Width, Height    uint32 // HWPUNIT (1/7200 inch)
	Margins          [4]uint16
	Flags            uint16 // extended list attributes at bytes 6–7
	BorderFillID     uint16
	Paragraphs       []*Paragraph
}

const cellSize = 8 + 26

// DecodeCell decodes a LIST_HEADER payload that belongs to a table.
func DecodeCell(b []byte) (Cell, error) {
	if len(b) < cellSize {
		return Cell{}, fmt.Errorf("hwprec: cell LIST_HEADER is %d bytes, want >= %d", len(b), cellSize)
	}
	lh, _ := DecodeListHeader(b)
	c := Cell{
		ListHeader:   lh,
		Flags:        binary.LittleEndian.Uint16(b[6:]),
		Col:          binary.LittleEndian.Uint16(b[8:]),
		Row:          binary.LittleEndian.Uint16(b[10:]),
		ColSpan:      binary.LittleEndian.Uint16(b[12:]),
		RowSpan:      binary.LittleEndian.Uint16(b[14:]),
		Width:        binary.LittleEndian.Uint32(b[16:]),
		Height:       binary.LittleEndian.Uint32(b[20:]),
		BorderFillID: binary.LittleEndian.Uint16(b[32:]),
	}
	for i := range c.Margins {
		c.Margins[i] = binary.LittleEndian.Uint16(b[24+2*i:])
	}
	return c, nil
}

// Paragraph is a PARA_HEADER record with its text, character-shape runs and
// the tables anchored in it, decoded. Record keeps the raw subtree, so
// controls this package does not model (shapes, footnotes, fields) stay
// reachable.
type Paragraph struct {
	Header     ParaHeader
	Text       string
	Controls   []Control
	CharShapes []CharShapeRun
	LineSegs   []LineSeg
	Tables     []*Table
	Nested     []*Paragraph // paragraphs of text boxes, headers/footers, footnotes, comments… anchored here
	Record     *Record
}

// Tables returns every table reachable from ps in reading order: a
// paragraph's own tables come first, each followed by the tables nested in
// its cells, then the tables of the paragraph's Nested lists. Paragraph.Tables
// alone misses tables inside cells, text boxes, headers and footnotes.
func Tables(ps []*Paragraph) []*Table {
	var out []*Table
	var walk func([]*Paragraph)
	walk = func(ps []*Paragraph) {
		for _, p := range ps {
			for _, t := range p.Tables {
				out = append(out, t)
				for _, c := range t.Cells {
					walk(c.Paragraphs)
				}
			}
			walk(p.Nested)
		}
	}
	walk(ps)
	return out
}

// Paragraphs decodes the paragraphs of a section record tree. Table cells
// are decoded recursively into Cell.Paragraphs.
func Paragraphs(section []*Record) ([]*Paragraph, error) {
	var out []*Paragraph
	for _, r := range section {
		if r.Tag != TagParaHeader {
			continue
		}
		p, err := decodeParagraph(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func decodeParagraph(r *Record) (*Paragraph, error) {
	p := &Paragraph{Record: r}
	var err error
	if p.Header, err = DecodeParaHeader(r.Data); err != nil {
		return nil, err
	}
	for _, c := range r.Children {
		switch c.Tag {
		case TagParaText:
			t, err := DecodeParaText(c.Data)
			if err != nil {
				return nil, err
			}
			p.Text, p.Controls = t.Text, t.Controls
		case TagParaCharShape:
			if p.CharShapes, err = DecodeParaCharShape(c.Data); err != nil {
				return nil, err
			}
		case TagParaLineSeg:
			p.LineSegs = ParseLineSegs(c.Data)
		case TagCtrlHeader:
			if CtrlID(c.Data) == "tbl " {
				t, err := decodeTable(c)
				if err != nil {
					return nil, err
				}
				p.Tables = append(p.Tables, t)
				continue
			}
			// Any other control (shape with a text box, header/footer, footnote,
			// hidden comment…) carries its paragraphs as LIST_HEADER siblings
			// somewhere in its subtree; collect them so no text is lost.
			var err error
			if p.Nested, err = listParagraphs(c.Children, p.Nested); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func listParagraphs(recs []*Record, out []*Paragraph) ([]*Paragraph, error) {
	for _, r := range recs {
		if r.Tag == TagParaHeader {
			p, err := decodeParagraph(r)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
			continue
		}
		var err error
		if out, err = listParagraphs(r.Children, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeTable(ctrl *Record) (*Table, error) {
	tr := ctrl.Find(TagTable)
	if tr == nil {
		return nil, fmt.Errorf("hwprec: tbl control without a TABLE record")
	}
	t, err := DecodeTable(tr.Data)
	if err != nil {
		return nil, err
	}
	// The common object attributes of the CTRL_HEADER (spec 표 69) end with
	// the four outer margins at bytes 28..35.
	if len(ctrl.Data) >= 36 {
		t.Placement = ObjectPlacement{
			Present:    true,
			Attrs:      binary.LittleEndian.Uint32(ctrl.Data[4:]),
			VertOffset: int32(binary.LittleEndian.Uint32(ctrl.Data[8:])),
			HorzOffset: int32(binary.LittleEndian.Uint32(ctrl.Data[12:])),
			Width:      binary.LittleEndian.Uint32(ctrl.Data[16:]),
			Height:     binary.LittleEndian.Uint32(ctrl.Data[20:]),
			ZOrder:     int32(binary.LittleEndian.Uint32(ctrl.Data[24:])),
		}
		for i := range t.OutMargin {
			t.OutMargin[i] = binary.LittleEndian.Uint16(ctrl.Data[28+2*i:])
		}
	}
	// A cell's paragraphs are written at the SAME level as its LIST_HEADER,
	// not one deeper (the spec's 표 79 lists them after the header without
	// saying so), so in the level tree they are the LIST_HEADER's following
	// siblings rather than its children. The same holds for the text box of
	// a SHAPE_COMPONENT. Each LIST_HEADER therefore owns the PARA_HEADERs up
	// to the next LIST_HEADER; ParaCount in the header says how many to expect.
	// LIST_HEADERs before the TABLE record belong to the caption, not to a
	// cell: 한글 writes the caption list (표 65 + 표 72, 30 bytes in 한글 2018+)
	// between the tbl CTRL_HEADER and the TABLE record.
	var cur *Cell
	inCaption, seenTable := false, false
	for _, c := range ctrl.Children {
		switch c.Tag {
		case TagTable:
			seenTable, inCaption = true, false
		case TagListHeader:
			if !seenTable {
				inCaption = true
				t.Caption = decodeCaption(c.Data)
				continue
			}
			cell, err := DecodeCell(c.Data)
			if err != nil {
				return nil, err
			}
			cur = &cell
			t.Cells = append(t.Cells, cur)
		case TagParaHeader:
			p, err := decodeParagraph(c)
			if err != nil {
				return nil, err
			}
			if inCaption {
				t.Caption.Paragraphs = append(t.Caption.Paragraphs, p)
				continue
			}
			if cur == nil {
				return nil, fmt.Errorf("hwprec: paragraph in table before any cell")
			}
			cur.Paragraphs = append(cur.Paragraphs, p)
		}
	}
	return &t, nil
}

// AutoNumber represents a footnote, endnote or table number control.
type AutoNumber struct {
	Number                    uint16
	Kind, Format, Superscript uint32
	User, Prefix, Suffix      rune
}

// DecodeAutoNumber reads automatic footnote, endnote and table numbering.
func DecodeAutoNumber(b []byte) (AutoNumber, bool) {
	if len(b) < 16 || CtrlID(b) != "atno" {
		return AutoNumber{}, false
	}
	attrs := binary.LittleEndian.Uint32(b[4:])
	kind := attrs & 15
	if kind != 1 && kind != 2 && kind != 4 {
		return AutoNumber{}, false
	}
	return AutoNumber{
		Kind:        kind,
		Number:      binary.LittleEndian.Uint16(b[8:]),
		Format:      (attrs >> 4) & 255,
		Superscript: (attrs >> 12) & 1,
		User:        rune(binary.LittleEndian.Uint16(b[10:])),
		Prefix:      rune(binary.LittleEndian.Uint16(b[12:])),
		Suffix:      rune(binary.LittleEndian.Uint16(b[14:])),
	}, true
}

// NewNumber is a decoded new-number control ("nwno", spec 표 147): numbering
// of Kind restarts at Number from the page or object that holds it.
type NewNumber struct {
	Kind   uint32 // 0 page, 1 footnote, 2 endnote, 3 picture, 4 table, 5 equation
	Number uint16
}

// DecodeNewNumber decodes a "nwno" CTRL_HEADER payload.
func DecodeNewNumber(b []byte) (NewNumber, bool) {
	if len(b) < 10 || CtrlID(b) != "nwno" {
		return NewNumber{}, false
	}
	return NewNumber{
		Kind:   binary.LittleEndian.Uint32(b[4:]) & 15,
		Number: binary.LittleEndian.Uint16(b[8:]),
	}, true
}

// PageNum is a decoded page number position control ("pgnp", spec 표 149).
type PageNum struct {
	Format uint8 // number shape: 0 digit, 1 circled digit, 2 upper roman, 3 lower roman, 4 upper latin, 5 lower latin
	Pos    uint8 // 0 none, 1-3 top left/center/right, 4-6 bottom left/center/right, 7-10 outside/inside top/bottom
	Side   rune  // decoration written on both sides of the number, 0 for none
}

// DecodePageNum decodes a "pgnp" CTRL_HEADER payload.
func DecodePageNum(b []byte) (PageNum, bool) {
	if len(b) < 8 || CtrlID(b) != "pgnp" {
		return PageNum{}, false
	}
	attr := binary.LittleEndian.Uint32(b[4:])
	pn := PageNum{Format: uint8(attr & 0xFF), Pos: uint8((attr >> 8) & 0xF)}
	if len(b) >= 16 {
		pn.Side = rune(binary.LittleEndian.Uint16(b[14:]))
	}
	return pn, true
}

// PageHiding is a decoded hide control ("pghd", spec 표 150): what the page
// that holds it does not show.
type PageHiding struct {
	Header, Footer, MasterPage, Border, Fill, PageNum bool
}

// DecodePageHiding decodes a "pghd" CTRL_HEADER payload.
func DecodePageHiding(b []byte) (PageHiding, bool) {
	if len(b) < 8 || CtrlID(b) != "pghd" {
		return PageHiding{}, false
	}
	a := binary.LittleEndian.Uint32(b[4:])
	return PageHiding{
		Header:     a&1 != 0,
		Footer:     a&2 != 0,
		MasterPage: a&4 != 0,
		Border:     a&8 != 0,
		Fill:       a&16 != 0,
		PageNum:    a&32 != 0,
	}, true
}
