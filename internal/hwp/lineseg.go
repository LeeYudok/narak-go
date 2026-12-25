package hwp

import "encoding/binary"

// LineSeg represents one 36-byte entry in HWP PARA_LINE_SEG (TagParaLineSeg).
type LineSeg struct {
	TextStartPos uint32
	VertPos      int32
	LineHeight   int32
	TextHeight   int32
	Baseline     int32
	LineSpacing  int32
	HorzStart    int32
	SegWidth     int32
	Flags        uint32
}

// ParseLineSegs decodes 36-byte PARA_LINE_SEG entries from a TagParaLineSeg payload.
func ParseLineSegs(payload []byte) []LineSeg {
	const entrySize = 36
	if len(payload) < entrySize {
		return nil
	}
	n := len(payload) / entrySize
	out := make([]LineSeg, 0, n)
	for i := 0; i < n; i++ {
		off := i * entrySize
		b := payload[off : off+entrySize]
		out = append(out, LineSeg{
			TextStartPos: binary.LittleEndian.Uint32(b[0:4]),
			VertPos:      int32(binary.LittleEndian.Uint32(b[4:8])),
			LineHeight:   int32(binary.LittleEndian.Uint32(b[8:12])),
			TextHeight:   int32(binary.LittleEndian.Uint32(b[12:16])),
			Baseline:     int32(binary.LittleEndian.Uint32(b[16:20])),
			LineSpacing:  int32(binary.LittleEndian.Uint32(b[20:24])),
			HorzStart:    int32(binary.LittleEndian.Uint32(b[24:28])),
			SegWidth:     int32(binary.LittleEndian.Uint32(b[28:32])),
			Flags:        binary.LittleEndian.Uint32(b[32:36]),
		})
	}
	return out
}

// ValidLineSegs reports whether a PARA_LINE_SEG cache is consistent with textRunes
// and can be safely preserved in HWPX output.
func ValidLineSegs(segs []LineSeg, textRunes int) bool {
	if len(segs) == 0 || textRunes < 0 {
		return false
	}
	prevPos := uint32(0)
	prevVert := int32(-1 << 30)
	for i, s := range segs {
		if s.LineHeight <= 0 || s.SegWidth <= 0 {
			return false
		}
		if int(s.TextStartPos) > textRunes {
			return false
		}
		if i > 0 && s.TextStartPos <= prevPos {
			return false
		}
		if i > 0 && s.VertPos < prevVert && (s.Flags&0x3 == 0 || s.VertPos < 0) {
			return false
		}
		prevPos = s.TextStartPos
		prevVert = s.VertPos
	}
	return true
}
