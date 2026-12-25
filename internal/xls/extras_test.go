package xls

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func biffBytes(recType uint16, payload []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, recType)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}

func TestDecodeLegacyCP949(t *testing.T) {
	// "한글" in CP949/EUC-KR: C7 D1 B1 DB
	raw := []byte{0xC7, 0xD1, 0xB1, 0xDB}
	got := decodeLegacyString(raw, 949)
	if got != "한글" {
		t.Fatalf("decodeLegacyString(cp949) = %q, want 한글", got)
	}
	if gotLatin := decodeLegacyString([]byte("ABC"), 1252); gotLatin != "ABC" {
		t.Fatalf("decodeLegacyString(1252) = %q, want ABC", gotLatin)
	}
}

func TestParseOBJTXONOTE(t *testing.T) {
	objData := make([]byte, 8)
	binary.LittleEndian.PutUint16(objData[0:2], 0x0015) // ftCmo
	binary.LittleEndian.PutUint16(objData[6:8], 42)     // idObj
	id, ok := parseOBJID(objData)
	if !ok || id != 42 {
		t.Fatalf("parseOBJID = (%d, %v), want (42, true)", id, ok)
	}

	txoData := make([]byte, 18)
	binary.LittleEndian.PutUint16(txoData[10:12], 5) // cchText = 5 ("hello")
	contPayload := append([]byte{0x00}, []byte("hello")...)
	rr := &recordReader{r: bytes.NewReader(biffBytes(recCONTINUE, contPayload))}
	txt, ok := parseTXOText(txoData, rr, 1252)
	if !ok || txt != "hello" {
		t.Fatalf("parseTXOText = (%q, %v), want (hello, true)", txt, ok)
	}

	var noteBuf bytes.Buffer
	_ = binary.Write(&noteBuf, binary.LittleEndian, uint16(1)) // row 1 (2nd row)
	_ = binary.Write(&noteBuf, binary.LittleEndian, uint16(2)) // col 2 (C)
	_ = binary.Write(&noteBuf, binary.LittleEndian, uint16(0)) // flags
	_ = binary.Write(&noteBuf, binary.LittleEndian, uint16(42))
	_ = binary.Write(&noteBuf, binary.LittleEndian, uint16(3)) // cch author
	noteBuf.WriteByte(0x00)
	noteBuf.WriteString("Kim")
	note, ok := parseNOTE(noteBuf.Bytes(), 1252)
	if !ok || note.row != 1 || note.col != 2 || note.objID != 42 || note.author != "Kim" {
		t.Fatalf("parseNOTE = (%+v, %v)", note, ok)
	}
	if ref := colRowRef(note.col, note.row); ref != "C2" {
		t.Fatalf("colRowRef = %q, want C2", ref)
	}
}

func TestParseHLINK(t *testing.T) {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // rwFirst
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // rwLast
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // colFirst
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // colLast
	buf.Write(make([]byte, 16))                            // stdLink GUID
	_ = binary.Write(&buf, binary.LittleEndian, uint32(2)) // dwVer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(3)) // grbit: has moniker + abs
	buf.Write(urlMonikerGUID)
	urlU16 := utf16.Encode([]rune("https://example.com/xls\x00"))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(urlU16)*2))
	for _, u := range urlU16 {
		_ = binary.Write(&buf, binary.LittleEndian, u)
	}

	lk, ok := parseHLINK(buf.Bytes())
	if !ok || lk.r0 != 0 || lk.c0 != 1 || lk.url != "https://example.com/xls" {
		t.Fatalf("parseHLINK = (%+v, %v)", lk, ok)
	}
}
