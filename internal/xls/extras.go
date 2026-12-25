package xls

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode/utf16"

	"narak/internal/textenc"
)

type xlsHyperlink struct {
	r0, r1 int
	c0, c1 int
	url    string
}

type xlsRawNote struct {
	row    int
	col    int
	objID  uint16
	author string
}

type sheetExtras struct {
	lastObjID uint16
	hasObjID  bool
	txoText   map[uint16]string
	notes     []xlsRawNote
	links     []xlsHyperlink
}

// decodeLegacyString decodes an 8-bit compressed BIFF8 string using CP949 when
// the workbook codepage is 949/51949 and high-bit bytes are present; otherwise
// it falls back to Latin-1.
func decodeLegacyString(raw []byte, codepage uint16) string {
	if codepage == 949 || codepage == 51949 {
		for _, b := range raw {
			if b >= 0x80 {
				return string(textenc.ToUTF8(raw))
			}
		}
	}
	u16 := make([]uint16, len(raw))
	for i, b := range raw {
		u16[i] = uint16(b)
	}
	return string(utf16.Decode(u16))
}

func decodeXLUnicode(data []byte, cch int, highByte bool, codepage uint16) string {
	if cch <= 0 || len(data) == 0 {
		return ""
	}
	if highByte {
		if cch*2 < len(data) {
			data = data[:cch*2]
		}
		u16 := make([]uint16, 0, len(data)/2)
		for i := 0; i+1 < len(data); i += 2 {
			u16 = append(u16, binary.LittleEndian.Uint16(data[i:i+2]))
		}
		return string(utf16.Decode(u16))
	}
	if cch < len(data) {
		data = data[:cch]
	}
	return decodeLegacyString(data, codepage)
}

// parseOBJID extracts the object ID (idObj) from a BIFF8 OBJ record's ftCmo
// subrecord (0x0015).
func parseOBJID(data []byte) (uint16, bool) {
	if len(data) < 8 {
		return 0, false
	}
	ft := binary.LittleEndian.Uint16(data[0:2])
	if ft != 0x0015 {
		return 0, false
	}
	return binary.LittleEndian.Uint16(data[6:8]), true
}

// parseTXOText reads the comment text following a BIFF8 TXO record from its
// immediately following CONTINUE record.
func parseTXOText(data []byte, rr *recordReader, codepage uint16) (string, bool) {
	if len(data) < 12 {
		return "", false
	}
	cchText := int(binary.LittleEndian.Uint16(data[10:12]))
	if cchText == 0 {
		return "", false
	}
	cont, err := rr.next()
	if err != nil || cont.recType != recCONTINUE || len(cont.data) < 1 {
		return "", false
	}
	highByte := cont.data[0]&0x01 != 0
	txt := decodeXLUnicode(cont.data[1:], cchText, highByte, codepage)
	txt = strings.TrimSpace(txt)
	return txt, txt != ""
}

// parseNOTE decodes a BIFF8 NOTE record (cell coordinates, linked OBJ id, and
// author name).
func parseNOTE(data []byte, codepage uint16) (xlsRawNote, bool) {
	if len(data) < 11 {
		return xlsRawNote{}, false
	}
	rw := int(binary.LittleEndian.Uint16(data[0:2]))
	col := int(binary.LittleEndian.Uint16(data[2:4]))
	objID := binary.LittleEndian.Uint16(data[6:8])
	cch := int(binary.LittleEndian.Uint16(data[8:10]))
	highByte := data[10]&0x01 != 0
	author := strings.TrimSpace(decodeXLUnicode(data[11:], cch, highByte, codepage))
	return xlsRawNote{row: rw, col: col, objID: objID, author: author}, true
}

var urlMonikerGUID = []byte{
	0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11,
	0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B,
}

// parseHLINK decodes a BIFF8 HLINK record containing a URL moniker.
func parseHLINK(data []byte) (xlsHyperlink, bool) {
	if len(data) < 32 {
		return xlsHyperlink{}, false
	}
	r0 := int(binary.LittleEndian.Uint16(data[0:2]))
	r1 := int(binary.LittleEndian.Uint16(data[2:4]))
	c0 := int(binary.LittleEndian.Uint16(data[4:6]))
	c1 := int(binary.LittleEndian.Uint16(data[6:8]))
	grbit := binary.LittleEndian.Uint32(data[28:32])

	off := 32
	// Optional display description (grbit & 0x14 == 0x14)
	if grbit&0x14 == 0x14 {
		next, ok := skipHLINKUTF16(data, off)
		if !ok {
			return xlsHyperlink{}, false
		}
		off = next
	}
	// Optional target frame (grbit & 0x80)
	if grbit&0x80 != 0 {
		next, ok := skipHLINKUTF16(data, off)
		if !ok {
			return xlsHyperlink{}, false
		}
		off = next
	}
	// Check for URL moniker GUID + byte length + UTF-16LE URL
	if off+20 > len(data) || !bytes.Equal(data[off:off+16], urlMonikerGUID) {
		return xlsHyperlink{}, false
	}
	off += 16
	byteLen := int(binary.LittleEndian.Uint32(data[off : off+4]))
	off += 4
	if byteLen <= 0 || off+byteLen > len(data) {
		return xlsHyperlink{}, false
	}
	raw := data[off : off+byteLen]
	u16 := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		v := binary.LittleEndian.Uint16(raw[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	url := strings.TrimSpace(string(utf16.Decode(u16)))
	if url == "" {
		return xlsHyperlink{}, false
	}
	return xlsHyperlink{r0: r0, r1: r1, c0: c0, c1: c1, url: url}, true
}

func skipHLINKUTF16(data []byte, off int) (int, bool) {
	if off+4 > len(data) {
		return 0, false
	}
	cch := int(binary.LittleEndian.Uint32(data[off : off+4]))
	next := off + 4 + cch*2
	if cch < 0 || next > len(data) {
		return 0, false
	}
	return next, true
}

func colRowRef(col, row int) string {
	var letters []byte
	c := col
	for {
		letters = append(letters, byte('A'+c%26))
		c = c/26 - 1
		if c < 0 {
			break
		}
	}
	for i, j := 0, len(letters)-1; i < j; i, j = i+1, j-1 {
		letters[i], letters[j] = letters[j], letters[i]
	}
	return string(letters) + strconv.Itoa(row+1)
}
