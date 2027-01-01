package xls

import (
	"encoding/binary"
	"unicode/utf16"

	"narak/internal/textenc"
)

// biffVersion is the generation of the record format.
type biffVersion int

const (
	biffUnknown biffVersion = iota
	biff3                   // Excel 3.0
	biff4                   // Excel 4.0
	biff5                   // Excel 5.0 and 95
	biff8                   // Excel 97 and later
)

// Record types that only the older formats use.
const (
	recBOF       = 0x0809
	recBOF3      = 0x0209
	recBOF4      = 0x0409
	recFORMAT3   = 0x001E
	recXF3       = 0x0243
	recXF4       = 0x0443
	recFORMULA3  = 0x0206
	recFORMULA4  = 0x0406
	biff5Version = 0x0500
)

// versionOf reads the version from a record header. Only the formats that
// exist outside a compound file are recognised.
func versionOf(head []byte) biffVersion {
	if len(head) < 4 || head[3] != 0 || head[2] < 6 || head[2] > 8 {
		return biffUnknown
	}
	switch binary.LittleEndian.Uint16(head) {
	case recBOF3:
		return biff3
	case recBOF4:
		return biff4
	}
	return biffUnknown
}

func (rec biffRecord) version() biffVersion {
	switch rec.recType {
	case recBOF3:
		return biff3
	case recBOF4:
		return biff4
	case recBOF:
		if len(rec.data) >= 2 && binary.LittleEndian.Uint16(rec.data) == biff5Version {
			return biff5
		}
		return biff8
	}
	return biffUnknown
}

// normalize rewrites a record of an older format in the Excel 97 layout, so
// that one set of parsers reads them all. Records too short to rewrite are
// left for the parser to refuse.
func (f *File) normalize(rec biffRecord) biffRecord {
	if f.version == biff8 {
		return rec
	}
	d := rec.data
	switch rec.recType {
	case recFORMULA3, recFORMULA4:
		rec.recType = recFORMULA
	case recXF3, recXF4:
		rec.recType = recXF
		if len(d) >= 2 {
			rec.data = []byte{0, 0, d[1], 0}
		}
	case recBOUNDSHEET: // offset(4) type(2) length(1) name
		if len(d) >= 7 {
			rec.data = f.widen(d[:6], d[7:], int(d[6]), 1)
		}
	case recLABEL, recRSTRING: // row(2) col(2) xf(2) length(2) text
		if len(d) >= 8 {
			rec.data = f.widen(d[:6], d[8:], int(binary.LittleEndian.Uint16(d[6:])), 2)
		}
	case recSTRING: // length(2) text
		if len(d) >= 2 {
			rec.data = f.widen(nil, d[2:], int(binary.LittleEndian.Uint16(d)), 2)
		}
	case recFORMAT3, recFORMAT:
		rec.recType = recFORMAT
		if f.version < biff5 {
			// The index is the position in the file, so the built-in codes
			// that isDateXFECode knows apply.
			rec.recType = recFORMAT3
		} else if len(d) >= 3 {
			rec.data = f.widen(d[:2], d[3:], int(d[2]), 2)
		}
	case recNOTE, recOBJ, recTXO, recHLINK, recMERGEDCELLS, recSST:
		rec.recType = recFORMAT3 // laid out differently or unknown: skip
	}
	return rec
}

// widen returns prefix followed by the first n bytes of text as a counted
// UTF-16 string, with the count in lengthSize bytes.
func (f *File) widen(prefix, text []byte, n, lengthSize int) []byte {
	text = text[:min(n, len(text))]
	codepage := int(f.codepage)
	switch codepage {
	case 0, 0x8001:
		codepage = 1252
	case 0x8000:
		codepage = 10000
	}
	units := utf16.Encode([]rune(textenc.DecodeCodePage(text, codepage)))
	out := append([]byte(nil), prefix...)
	if lengthSize == 1 {
		out = append(out, byte(len(units)))
	} else {
		out = binary.LittleEndian.AppendUint16(out, uint16(len(units)))
	}
	out = append(out, 1) // two bytes per character
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}
