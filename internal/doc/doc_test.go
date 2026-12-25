package doc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/xls/cfb"
)

// enc renders UTF-16LE bytes for the given code units.
func enc(u []uint16) []byte {
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return b
}

// units renders the UTF-16 code units of a rune string.
func units(s string) []uint16 { return utf16.Encode([]rune(s)) }

// nulls returns n zero code units.
func nulls(n int) []uint16 { return make([]uint16, n) }

func TestExtractParagraphs(t *testing.T) {
	// Metadata junk with no paragraph mark, then null padding, then a body
	// whose first paragraph begins with Hangul.
	var u []uint16
	u = append(u, units("ABCD\uFFF0\u1111")...)
	u = append(u, nulls(8)...)
	u = append(u, units("안녕 세계")...)
	u = append(u, 0x0D)
	u = append(u, units("둘째 문단")...)
	u = append(u, 0x0D)
	got := extract(enc(u))
	if got != "안녕 세계\n둘째 문단\n" {
		t.Fatalf("got %q", got)
	}
}

func TestHyperlinkField(t *testing.T) {
	var u []uint16
	u = append(u, units("가")...)
	u = append(u, 0x0D) // body starts with Hangul paragraph
	u = append(u, 0x13) // field begin
	u = append(u, units("HYPERLINK \"http://x.test/\"")...)
	u = append(u, 0x14) // separator
	u = append(u, units("link")...)
	u = append(u, 0x15) // field end
	u = append(u, 0x0D)
	got := extract(enc(u))
	if got != "가\nlink (http://x.test/)\n" {
		t.Fatalf("got %q", got)
	}
}

func TestTableFlatten(t *testing.T) {
	var u []uint16
	u = append(u, units("가")...)
	u = append(u, 0x0D) // body start: 가\r
	u = append(u, units("a")...)
	u = append(u, 0x07)
	u = append(u, units("b")...)
	u = append(u, 0x07)
	u = append(u, units("c")...)
	u = append(u, 0x0D)
	got := extract(enc(u))
	if got != "가\na b c\n" {
		t.Fatalf("got %q", got)
	}
}

func buildSyntheticDOC(t *testing.T, encrypted bool) []byte {
	t.Helper()
	// Piece 1 (compressed CP1252, stored AFTER piece 2 in WordDocument to test reassembly):
	// "Hello \r" (7 chars)
	// Piece 2 (UTF-16LE Korean + table + hyperlink + footnote + header):
	bodyPiece2 := append(units("한글 본문 "), 0x13)
	bodyPiece2 = append(bodyPiece2, units(`HYPERLINK "https://example.com/doc"`)...)
	bodyPiece2 = append(bodyPiece2, 0x14)
	bodyPiece2 = append(bodyPiece2, units("링크")...)
	bodyPiece2 = append(bodyPiece2, 0x15, 0x0D)
	// 2x2 table: col1\x07col2\x07\x07val1\x07val2\x07\x07
	bodyPiece2 = append(bodyPiece2, units("항목")...)
	bodyPiece2 = append(bodyPiece2, 0x07)
	bodyPiece2 = append(bodyPiece2, units("값")...)
	bodyPiece2 = append(bodyPiece2, 0x07, 0x07)
	bodyPiece2 = append(bodyPiece2, units("A")...)
	bodyPiece2 = append(bodyPiece2, 0x07)
	bodyPiece2 = append(bodyPiece2, units("10")...)
	bodyPiece2 = append(bodyPiece2, 0x07, 0x07)

	ftnUnits := append(units("각주 설명"), 0x0D)
	hddUnits := append(units("문서 머리말"), 0x0D)

	p1Bytes := []byte("Hello\r")
	p2Units := append(append([]uint16(nil), bodyPiece2...), ftnUnits...)
	p2Units = append(p2Units, hddUnits...)
	p2Bytes := enc(p2Units)

	// Build WordDocument: 512-byte FIB header, then p2Bytes at offset 512, then p1Bytes after it.
	wd := make([]byte, 512)
	binary.LittleEndian.PutUint16(wd[0:2], 0xA5EC) // wIdent
	flags := uint16(0x0200)                        // fWhichTblStm = 1Table
	if encrypted {
		flags |= 0x0100
	}
	binary.LittleEndian.PutUint16(wd[10:12], flags)
	// csw = 0 at offset 32 -> pos=34
	binary.LittleEndian.PutUint16(wd[32:34], 0)
	// cslw = 12 at offset 34 -> fibRgLw starts at 36, ends at 84
	binary.LittleEndian.PutUint16(wd[34:36], 12)
	ccpText := uint32(len(p1Bytes) + len(bodyPiece2))
	binary.LittleEndian.PutUint32(wd[36+12:36+16], ccpText)
	binary.LittleEndian.PutUint32(wd[36+16:36+20], uint32(len(ftnUnits)))
	binary.LittleEndian.PutUint32(wd[36+20:36+24], uint32(len(hddUnits)))
	// cbRgFcLcb = 35 at offset 84 -> fcLcb starts at 86
	binary.LittleEndian.PutUint16(wd[84:86], 35)
	fcClxOff := 86 + 33*8

	p2Off := uint32(len(wd))
	wd = append(wd, p2Bytes...)
	p1Off := uint32(len(wd))
	wd = append(wd, p1Bytes...)

	// Build Clx in 1Table: Pcdt (0x02) + lcb + 3 CPs + 2 Pcds
	cp0 := uint32(0)
	cp1 := uint32(len(p1Bytes))
	cp2 := cp1 + uint32(len(p2Units))

	var plc bytes.Buffer
	_ = binary.Write(&plc, binary.LittleEndian, cp0)
	_ = binary.Write(&plc, binary.LittleEndian, cp1)
	_ = binary.Write(&plc, binary.LittleEndian, cp2)
	// Pcd 0: compressed CP1252 piece -> fc = (p1Off * 2) | 0x40000000
	var pcd0 [8]byte
	binary.LittleEndian.PutUint32(pcd0[2:6], (p1Off*2)|0x40000000)
	plc.Write(pcd0[:])
	// Pcd 1: UTF-16LE piece -> fc = p2Off
	var pcd1 [8]byte
	binary.LittleEndian.PutUint32(pcd1[2:6], p2Off)
	plc.Write(pcd1[:])

	var clx bytes.Buffer
	clx.WriteByte(0x02)
	_ = binary.Write(&clx, binary.LittleEndian, uint32(plc.Len()))
	clx.Write(plc.Bytes())

	binary.LittleEndian.PutUint32(wd[fcClxOff:fcClxOff+4], 0)
	binary.LittleEndian.PutUint32(wd[fcClxOff+4:fcClxOff+8], uint32(clx.Len()))

	w := cfb.NewWriter()
	if err := w.AddStream("WordDocument", wd); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("1Table", clx.Bytes()); err != nil {
		t.Fatal(err)
	}
	out, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExtractDocument_CFBPieceTable(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.doc")
	if err := os.WriteFile(src, buildSyntheticDOC(t, false), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(dir, "sample.doc.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{
		"> 문서 머리말",
		"Hello",
		"한글 본문 [링크](https://example.com/doc)",
		"|항목|값|",
		"|---|---|",
		"|A|10|",
		"[^1]: 각주 설명",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
}

func TestExtractDocument_EncryptedRejected(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "enc.doc")
	if err := os.WriteFile(src, buildSyntheticDOC(t, true), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, dir); !errors.Is(err, ErrEncrypted) {
		t.Fatalf("ConvertFile(encrypted) = %v, want ErrEncrypted", err)
	}
}
