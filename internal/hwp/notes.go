package hwp

import "encoding/binary"

// Note represents a HWP footnote ("fn  ") or endnote ("en  ").
type Note struct {
	IsEndNote bool
	Number    uint16
	Suffix    uint16
	Paras     []*Paragraph
}

// TextBox represents a HWP drawing textbox ("gso ") with its inner paragraphs.
type TextBox struct {
	Width     int32
	Height    int32
	Paras     []*Paragraph
	Placement ObjectPlacement
	Margins   [4]uint16
	ListAttrs uint32
}

// ExtractNotesAndTextBoxes scans section records for footnotes, endnotes, and textboxes.
func ExtractNotesAndTextBoxes(records []*Record) ([]Note, []TextBox) {
	var notes []Note
	var boxes []TextBox
	for _, r := range records {
		if r.Tag == TagCtrlHeader && len(r.Data) >= 4 {
			id := string(r.Data[:4])
			switch id {
			case "  nf", "  ne":
				var num uint16
				if len(r.Data) >= 6 {
					num = binary.LittleEndian.Uint16(r.Data[4:6])
				}
				paras, _ := Paragraphs(r.Children)
				notes = append(notes, Note{IsEndNote: id == "  ne", Number: num, Paras: paras})
				continue
			case " osg":
				var w, h int32
				if len(r.Data) >= 20 {
					w = int32(binary.LittleEndian.Uint32(r.Data[12:16]))
					h = int32(binary.LittleEndian.Uint32(r.Data[16:20]))
				}
				paras, _ := Paragraphs(r.Children)
				if len(paras) > 0 {
					boxes = append(boxes, TextBox{
						Width:  w,
						Height: h,
						Paras:  paras,
					})
				}
				continue
			}
		}
		if len(r.Children) > 0 {
			cn, cb := ExtractNotesAndTextBoxes(r.Children)
			notes = append(notes, cn...)
			boxes = append(boxes, cb...)
		}
	}
	return notes, boxes
}

// DecodeNote reads a footnote or endnote and its paragraph list.
func DecodeNote(r *Record) (Note, bool) {
	id := CtrlID(r.Data)
	if len(r.Data) < 8 || id != "fn  " && id != "en  " {
		return Note{}, false
	}
	paras, err := listParagraphs(r.Children, nil)
	if err != nil || len(paras) == 0 {
		return Note{}, false
	}
	n := Note{IsEndNote: id == "en  ", Number: binary.LittleEndian.Uint16(r.Data[4:]), Paras: paras}
	if len(r.Data) >= 12 {
		n.Suffix = binary.LittleEndian.Uint16(r.Data[10:])
	}
	return n, true
}

// DecodeRectTextBox reads the text list of an ungrouped rectangular shape.
func DecodeRectTextBox(r *Record) (TextBox, bool) {
	if len(r.Data) < 36 || CtrlID(r.Data) != "gso " {
		return TextBox{}, false
	}
	shape := r.Find(TagShapeComponent)
	if shape == nil || shape.Find(TagShapeRectangle) == nil {
		return TextBox{}, false
	}
	lh := shape.Find(TagListHeader)
	if lh == nil || len(lh.Data) < 16 {
		return TextBox{}, false
	}
	paras, err := listParagraphs(shape.Children, nil)
	if err != nil || len(paras) == 0 {
		return TextBox{}, false
	}
	placement := ObjectPlacement{
		Present: true, Attrs: binary.LittleEndian.Uint32(r.Data[4:]),
		VertOffset: int32(binary.LittleEndian.Uint32(r.Data[8:])),
		HorzOffset: int32(binary.LittleEndian.Uint32(r.Data[12:])),
		Width:      binary.LittleEndian.Uint32(r.Data[16:]), Height: binary.LittleEndian.Uint32(r.Data[20:]),
		ZOrder: int32(binary.LittleEndian.Uint32(r.Data[24:])),
	}
	listHeader, _ := DecodeListHeader(lh.Data)
	box := TextBox{Width: int32(placement.Width), Height: int32(placement.Height), Placement: placement, Paras: paras, ListAttrs: listHeader.Attrs}
	for i := range box.Margins {
		box.Margins[i] = binary.LittleEndian.Uint16(lh.Data[8+2*i:])
	}
	return box, box.Width > 0 && box.Height > 0
}
