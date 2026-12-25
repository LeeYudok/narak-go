package hwp

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// ParaHeader is HWPTAG_PARA_HEADER (spec 표 58).
type ParaHeader struct {
	NChars         uint32 // text length in UTF-16 code units, controls included
	ControlMask    uint32
	ParaShapeID    uint16
	StyleID        uint8
	BreakType      uint8 // 표 59: 1 section, 2 multi-column, 4 page, 8 column
	CharShapeCount uint16
	RangeTagCount  uint16
	LineSegCount   uint16
	InstanceID     uint32
	MergedTrack    uint16 // 5.0.3.2+, zero when absent
}

// DecodeParaHeader decodes a PARA_HEADER payload.
func DecodeParaHeader(b []byte) (ParaHeader, error) {
	if len(b) < 22 {
		return ParaHeader{}, fmt.Errorf("hwprec: PARA_HEADER is %d bytes, want >= 22", len(b))
	}
	h := ParaHeader{
		NChars:         binary.LittleEndian.Uint32(b[0:]) & 0x7FFFFFFF,
		ControlMask:    binary.LittleEndian.Uint32(b[4:]),
		ParaShapeID:    binary.LittleEndian.Uint16(b[8:]),
		StyleID:        b[10],
		BreakType:      b[11],
		CharShapeCount: binary.LittleEndian.Uint16(b[12:]),
		RangeTagCount:  binary.LittleEndian.Uint16(b[14:]),
		LineSegCount:   binary.LittleEndian.Uint16(b[16:]),
		InstanceID:     binary.LittleEndian.Uint32(b[18:]),
	}
	if len(b) >= 24 {
		h.MergedTrack = binary.LittleEndian.Uint16(b[22:])
	}
	return h, nil
}

// Control is one control character found in paragraph text (spec 표 6).
// Char controls occupy one UTF-16 unit; inline and extended controls occupy
// eight: the code, six units of info (inline) or an object pointer
// (extended), and the code again.
type Control struct {
	Code uint16    // 0–31
	Pos  int       // offset in UTF-16 units, the unit PARA_CHAR_SHAPE positions use
	Info [6]uint16 // zero for char controls
}

// Control codes from 표 6.
const (
	CtrlSectionColumnDef = 2  // extended: 구역 정의 / 단 정의
	CtrlFieldStart       = 3  // extended
	CtrlFieldEnd         = 4  // inline
	CtrlTitleMark        = 8  // inline
	CtrlTab              = 9  // inline
	CtrlLineBreak        = 10 // char
	CtrlObject           = 11 // extended: 그리기 개체 / 표
	CtrlParaBreak        = 13 // char
	CtrlHiddenComment    = 15 // extended
	CtrlHeaderFooter     = 16 // extended
	CtrlFootnote         = 17 // extended
	CtrlAutoNumber       = 18 // extended
	CtrlPageControl      = 21 // extended
	CtrlBookmark         = 22 // extended
	CtrlOverlap          = 23 // extended
	CtrlHyphen           = 24 // char
	CtrlNBSP             = 30 // char: 묶음 빈칸
	CtrlFixedSpace       = 31 // char: 고정폭 빈칸
)

// Extended reports whether the code is an extended control (one that points
// at a CTRL_HEADER object). Codes 4–9 and 19–20 are inline; the rest of 1–23
// are extended; 0, 10, 13 and 24–31 are single-unit char controls.
func (c Control) Extended() bool { return ctrlWidth(c.Code) == 8 && !ctrlInline(c.Code) }

func ctrlInline(code uint16) bool { return code >= 4 && code <= 9 || code == 19 || code == 20 }

func ctrlWidth(code uint16) int {
	switch {
	case code == 0, code == 10, code == 13, code >= 24:
		return 1
	default:
		return 8
	}
}

// TextPos maps a raw PARA_TEXT offset (the UTF-16 unit PARA_CHAR_SHAPE uses)
// to the matching UTF-16 offset in Text.Text, which keeps one unit for a
// line break, tab, hyphen or space control and drops every other control.
func TextPos(ctrls []Control, raw int) int {
	shift := 0
	for _, c := range ctrls {
		if c.Pos >= raw {
			break
		}
		kept := 0
		switch c.Code {
		case CtrlLineBreak, CtrlTab, CtrlHyphen, CtrlNBSP, CtrlFixedSpace:
			kept = 1
		}
		shift += ctrlWidth(c.Code) - kept
	}
	return raw - shift
}

// Text is a decoded HWPTAG_PARA_TEXT.
type Text struct {
	Text     string    // characters only; line break → '\n', tab → '\t', 묶음 빈칸 → U+00A0
	Controls []Control // every control, in order, with its UTF-16 offset
}

// DecodeParaText decodes a PARA_TEXT payload. It fails if an eight-unit
// control does not end with its own code again, which is how a wrong-width
// walk shows up (the payload would otherwise desynchronise silently).
func DecodeParaText(b []byte) (Text, error) {
	if len(b)%2 != 0 {
		return Text{}, fmt.Errorf("hwprec: PARA_TEXT has odd length %d", len(b))
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	var t Text
	var run []uint16
	for i := 0; i < len(units); {
		c := units[i]
		if c >= 32 {
			run = append(run, c)
			i++
			continue
		}
		ctl := Control{Code: c, Pos: i}
		switch w := ctrlWidth(c); w {
		case 8:
			if i+8 > len(units) {
				return Text{}, fmt.Errorf("hwprec: control %d at unit %d needs 8 units, %d remain", c, i, len(units)-i)
			}
			if units[i+7] != c {
				return Text{}, fmt.Errorf("hwprec: control %d at unit %d is not closed by itself (got %d)", c, i, units[i+7])
			}
			copy(ctl.Info[:], units[i+1:i+7])
			i += 8
		default:
			i++
		}
		switch c {
		case CtrlLineBreak:
			run = append(run, '\n')
		case CtrlTab:
			run = append(run, '\t')
		case CtrlHyphen:
			run = append(run, '-')
		case CtrlNBSP:
			run = append(run, 0xA0)
		case CtrlFixedSpace:
			run = append(run, ' ')
		}
		t.Controls = append(t.Controls, ctl)
	}
	t.Text = string(utf16.Decode(run))
	return t, nil
}

// CharShapeRun is one entry of HWPTAG_PARA_CHAR_SHAPE (spec 표 61): the
// character shape (a DocInfo CHAR_SHAPE index) that applies from Pos onward.
type CharShapeRun struct {
	Pos     uint32 // UTF-16 offset
	ShapeID uint32
}

// DecodeParaCharShape decodes a PARA_CHAR_SHAPE payload.
func DecodeParaCharShape(b []byte) ([]CharShapeRun, error) {
	if len(b)%8 != 0 {
		return nil, fmt.Errorf("hwprec: PARA_CHAR_SHAPE length %d is not a multiple of 8", len(b))
	}
	runs := make([]CharShapeRun, len(b)/8)
	for i := range runs {
		runs[i] = CharShapeRun{binary.LittleEndian.Uint32(b[8*i:]), binary.LittleEndian.Uint32(b[8*i+4:])}
	}
	return runs, nil
}
