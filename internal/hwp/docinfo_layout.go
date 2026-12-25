package hwp

import (
	"encoding/binary"
	"unicode/utf16"
)

// TabDef holds the paragraph's automatic and explicit tab stops.
type TabDef struct {
	AutoLeft, AutoRight bool
	Stops               []TabStop
}

type TabStop struct {
	Position     uint32
	Type, Leader uint8
}

func decodeTabDef(b []byte) TabDef {
	if len(b) < 8 {
		return TabDef{}
	}
	count := binary.LittleEndian.Uint32(b[4:8])
	if count > uint32((len(b)-8)/8) {
		return TabDef{}
	}
	tab := TabDef{AutoLeft: b[0]&1 != 0, AutoRight: b[0]&2 != 0}
	for i := range int(count) {
		s := b[8+i*8:]
		tab.Stops = append(tab.Stops, TabStop{binary.LittleEndian.Uint32(s), s[4], s[5]})
	}
	return tab
}

type Numbering struct {
	Start  uint16
	Levels []NumberingLevel
}

type NumberingLevel struct {
	Attr                    uint32
	WidthAdjust, TextOffset int16
	CharShapeID, Start      uint32
	Format                  string
}

func decodeNumbering(b []byte) Numbering {
	var n Numbering
	for range 7 {
		level, used := decodeNumberingLevel(b)
		if used == 0 {
			return Numbering{}
		}
		n.Levels = append(n.Levels, level)
		b = b[used:]
	}
	if len(b) < 2 {
		return Numbering{}
	}
	n.Start = binary.LittleEndian.Uint16(b)
	b = b[2:]
	if len(b) < 7*4 {
		return n
	}
	for i := range n.Levels {
		n.Levels[i].Start = binary.LittleEndian.Uint32(b[4*i:])
	}
	b = b[7*4:]
	// HWP 5.1 adds three levels, followed by their start numbers.
	var extended [3]NumberingLevel
	for i := range extended {
		level, used := decodeNumberingLevel(b)
		if used == 0 {
			return n
		}
		extended[i] = level
		b = b[used:]
	}
	if len(b) >= 3*4 {
		for i := range extended {
			extended[i].Start = binary.LittleEndian.Uint32(b[4*i:])
		}
		n.Levels = append(n.Levels, extended[:]...)
	}
	return n
}

func decodeNumberingLevel(b []byte) (NumberingLevel, int) {
	if len(b) < 12 {
		return NumberingLevel{}, 0
	}
	format, used := docInfoString(b[12:])
	if used == 0 {
		return NumberingLevel{}, 0
	}
	return NumberingLevel{
		Attr:        binary.LittleEndian.Uint32(b),
		WidthAdjust: int16(binary.LittleEndian.Uint16(b[4:])),
		TextOffset:  int16(binary.LittleEndian.Uint16(b[6:])),
		CharShapeID: binary.LittleEndian.Uint32(b[8:]),
		Start:       1,
		Format:      format,
	}, 12 + used
}

type NamedStyle struct {
	Name, EnglishName        string
	IsChar                   bool
	NextStyleID              uint8
	LanguageID               int16
	ParaShapeID, CharShapeID uint16
	Valid                    bool
}

func decodeNamedStyle(b []byte) NamedStyle {
	name, used := docInfoString(b)
	if used == 0 {
		return NamedStyle{}
	}
	b = b[used:]
	english, used := docInfoString(b)
	if used == 0 || len(b)-used < 8 {
		return NamedStyle{}
	}
	b = b[used:]
	return NamedStyle{
		Name: name, EnglishName: english,
		IsChar: b[0]&7 == 1, NextStyleID: b[1],
		LanguageID:  int16(binary.LittleEndian.Uint16(b[2:])),
		ParaShapeID: binary.LittleEndian.Uint16(b[4:]),
		CharShapeID: binary.LittleEndian.Uint16(b[6:]),
		Valid:       true,
	}
}

// docInfoString reads a length-prefixed UTF-16LE string; zero bytes
// consumed means the field is missing or truncated.
func docInfoString(b []byte) (string, int) {
	if len(b) < 2 {
		return "", 0
	}
	n := int(binary.LittleEndian.Uint16(b))
	end := 2 + 2*n
	if len(b) < end {
		return "", 0
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2+2*i:])
	}
	return string(utf16.Decode(units)), end
}

// SectionTextLayout reads the default tab stop and outline numbering ID
// from the section definition control (secd).
func SectionTextLayout(records []*Record) (tabStop uint32, outlineID uint16) {
	found := false
	Walk(records, func(r *Record) {
		if !found && r.Tag == TagCtrlHeader && len(r.Data) >= 20 && CtrlID(r.Data) == "secd" {
			found = true
			tabStop = binary.LittleEndian.Uint32(r.Data[14:18])
			outlineID = binary.LittleEndian.Uint16(r.Data[18:20])
		}
	})
	return tabStop, outlineID
}
