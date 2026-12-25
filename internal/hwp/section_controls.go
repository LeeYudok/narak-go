package hwp

import "encoding/binary"

// ColDef holds section column layout parsed from a HWP "cold" control header.
type ColDef struct {
	Count     uint16
	Kind      uint16
	Direction uint16
	Gap       int32
	SameSize  bool
	Widths    []uint16
	Gaps      []uint16
}

// HeaderFooter holds a parsed HWP header ("head") or footer ("foot") control.
type HeaderFooter struct {
	IsFooter   bool
	ApplyTo    uint8 // 0: BOTH, 1: EVEN, 2: ODD
	Paras      []*Paragraph
	ListAttrs  uint32
	TextWidth  uint32
	TextHeight uint32
	TextRef    uint8
	NumRef     uint8
}

// ParseColDef decodes a HWP "cold" ctrl header payload into ColDef.
func ParseColDef(payload []byte) (ColDef, bool) {
	if len(payload) < 10 || CtrlID(payload) != "cold" {
		return ColDef{}, false
	}
	attr := binary.LittleEndian.Uint16(payload[4:6])
	count := max((attr>>2)&0xFF, 1)
	cd := ColDef{
		Count: count, Kind: attr & 3, Direction: (attr >> 10) & 3,
		SameSize: count == 1 || attr&0x1000 != 0,
	}
	if cd.SameSize {
		cd.Gap = int32(int16(binary.LittleEndian.Uint16(payload[6:8])))
	} else {
		if len(payload) < 8+int(count)*4 {
			return ColDef{}, false
		}
		for i := range int(count) {
			off := 8 + i*4
			cd.Widths = append(cd.Widths, binary.LittleEndian.Uint16(payload[off:]))
			cd.Gaps = append(cd.Gaps, binary.LittleEndian.Uint16(payload[off+2:]))
		}
	}
	return cd, true
}

// SectionColDef scans section records for the first "cold" column definition.
func SectionColDef(records []*Record) (ColDef, bool) {
	for _, r := range records {
		if r.Tag == TagCtrlHeader && len(r.Data) >= 4 && string(r.Data[:4]) == "dloc" {
			if cd, ok := ParseColDef(r.Data); ok {
				return cd, true
			}
		}
		if len(r.Children) > 0 {
			if cd, ok := SectionColDef(r.Children); ok {
				return cd, true
			}
		}
	}
	return ColDef{}, false
}

// SectionHeadersFooters extracts header and footer controls from section records.
func SectionHeadersFooters(records []*Record) []HeaderFooter {
	var out []HeaderFooter
	for _, r := range records {
		if part, ok := DecodeHeaderFooter(r); ok {
			out = append(out, part)
			continue
		}
		if len(r.Children) > 0 {
			out = append(out, SectionHeadersFooters(r.Children)...)
		}
	}
	return out
}

// DecodeHeaderFooter reads a header or footer control and its paragraph list.
func DecodeHeaderFooter(r *Record) (HeaderFooter, bool) {
	id := CtrlID(r.Data)
	if r.Tag != TagCtrlHeader || len(r.Data) < 8 || id != "head" && id != "foot" {
		return HeaderFooter{}, false
	}
	paras, err := listParagraphs(r.Children, nil)
	part := HeaderFooter{IsFooter: id == "foot", ApplyTo: r.Data[4] & 3, Paras: paras}
	if list := r.Find(TagListHeader); list != nil && len(list.Data) >= 18 {
		part.ListAttrs = binary.LittleEndian.Uint32(list.Data[2:])
		part.TextWidth = binary.LittleEndian.Uint32(list.Data[8:])
		part.TextHeight = binary.LittleEndian.Uint32(list.Data[12:])
		part.TextRef, part.NumRef = list.Data[16], list.Data[17]
	}
	return part, err == nil
}
