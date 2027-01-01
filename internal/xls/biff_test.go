package xls

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
	"unicode/utf16"
)

func biffRecBytes(recType uint16, payload []byte) []byte {
	out := make([]byte, 4+len(payload))
	binary.LittleEndian.PutUint16(out[0:2], recType)
	binary.LittleEndian.PutUint16(out[2:4], uint16(len(payload)))
	copy(out[4:], payload)
	return out
}

func encodeXLUnicode(s string, highByte bool, richRuns [][]byte, ext []byte) []byte {
	var flags byte
	if highByte {
		flags |= 0x01
	}
	if len(ext) > 0 {
		flags |= 0x04
	}
	if len(richRuns) > 0 {
		flags |= 0x08
	}

	var buf bytes.Buffer
	var cch uint16
	if highByte {
		u16 := utf16.Encode([]rune(s))
		cch = uint16(len(u16))
		_ = binary.Write(&buf, binary.LittleEndian, cch)
		buf.WriteByte(flags)
		if len(richRuns) > 0 {
			_ = binary.Write(&buf, binary.LittleEndian, uint16(len(richRuns)))
		}
		if len(ext) > 0 {
			_ = binary.Write(&buf, binary.LittleEndian, uint32(len(ext)))
		}
		for _, u := range u16 {
			_ = binary.Write(&buf, binary.LittleEndian, u)
		}
	} else {
		cch = uint16(len(s))
		_ = binary.Write(&buf, binary.LittleEndian, cch)
		buf.WriteByte(flags)
		if len(richRuns) > 0 {
			_ = binary.Write(&buf, binary.LittleEndian, uint16(len(richRuns)))
		}
		if len(ext) > 0 {
			_ = binary.Write(&buf, binary.LittleEndian, uint32(len(ext)))
		}
		buf.WriteString(s)
	}
	for _, run := range richRuns {
		buf.Write(run)
	}
	buf.Write(ext)
	return buf.Bytes()
}

func TestRecordReaderNext(t *testing.T) {
	var stream bytes.Buffer
	stream.Write(biffRecBytes(recDATEMODE, []byte{0x01, 0x00}))
	stream.Write(biffRecBytes(recEOF, nil))
	stream.Write(biffRecBytes(recNUMBER, make([]byte, 14)))

	rr := &recordReader{r: &stream}

	r1, err := rr.next()
	if err != nil {
		t.Fatalf("first next failed: %v", err)
	}
	if r1.recType != recDATEMODE || !bytes.Equal(r1.data, []byte{0x01, 0x00}) {
		t.Fatalf("r1 = (%#x, %x), want (%#x, 0100)", r1.recType, r1.data, recDATEMODE)
	}

	r2, err := rr.next()
	if err != nil {
		t.Fatalf("second next failed: %v", err)
	}
	if r2.recType != recEOF || len(r2.data) != 0 {
		t.Fatalf("r2 = (%#x, len=%d), want (%#x, len=0)", r2.recType, len(r2.data), recEOF)
	}

	r3, err := rr.next()
	if err != nil {
		t.Fatalf("third next failed: %v", err)
	}
	if r3.recType != recNUMBER || len(r3.data) != 14 {
		t.Fatalf("r3 = (%#x, len=%d), want (%#x, len=14)", r3.recType, len(r3.data), recNUMBER)
	}

	if _, err := rr.next(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, got %v", err)
	}

	for _, data := range [][]byte{
		{0x0A, 0x00},
		{0x0A, 0x00, 0x08, 0x00, 1, 2, 3},
		{0x0A, 0x00, 0x08, 0x00},
	} {
		rr := &recordReader{r: bytes.NewReader(data)}
		_, err := rr.next()
		var parseErr *ParseError
		if !errors.As(err, &parseErr) || parseErr.Kind != TruncatedRecord || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("BIFF bytes %x: error = %v, want TruncatedRecord", data, err)
		}
	}
}

func TestParseBOUNDSHEET(t *testing.T) {
	// Compressed 8-bit name.
	p1 := make([]byte, 8+len("Sales"))
	binary.LittleEndian.PutUint32(p1[0:4], 0x1234)
	p1[4] = 0x00 // visible
	p1[5] = 0x00 // worksheet
	p1[6] = byte(len("Sales"))
	p1[7] = 0x00 // 8-bit
	copy(p1[8:], "Sales")

	off, stype, name, err := (biffRecord{recType: recBOUNDSHEET, data: p1}).parseBOUNDSHEET()
	if err != nil {
		t.Fatalf("parseBOUNDSHEET(8-bit): %v", err)
	}
	if off != 0x1234 || stype != 0x00 || name != "Sales" {
		t.Fatalf("got (%#x, %#x, %q), want (0x1234, 0x0, %q)", off, stype, name, "Sales")
	}

	// UTF-16LE Korean name + chart sheet type.
	u16 := utf16.Encode([]rune("매출표"))
	p2 := make([]byte, 8+len(u16)*2)
	binary.LittleEndian.PutUint32(p2[0:4], 0x5678)
	p2[5] = 0x02 // chart
	p2[6] = byte(len(u16))
	p2[7] = 0x01 // UTF-16LE
	for i, u := range u16 {
		binary.LittleEndian.PutUint16(p2[8+i*2:10+i*2], u)
	}

	off, stype, name, err = (biffRecord{recType: recBOUNDSHEET, data: p2}).parseBOUNDSHEET()
	if err != nil {
		t.Fatalf("parseBOUNDSHEET(UTF-16LE): %v", err)
	}
	if off != 0x5678 || stype != 0x02 || name != "매출표" {
		t.Fatalf("got (%#x, %#x, %q), want (0x5678, 0x2, %q)", off, stype, name, "매출표")
	}

	// Malformed (< 8 bytes).
	if _, _, _, err := (biffRecord{recType: recBOUNDSHEET, data: make([]byte, 7)}).parseBOUNDSHEET(); err == nil {
		t.Fatal("expected error for malformed BOUNDSHEET")
	}
}

func TestParseSSTAndContinue(t *testing.T) {
	// Entry 0: ASCII with rich run + ext data.
	// Entry 1: Korean UTF-16LE.
	// Entry 2: Split across CONTINUE with encoding change (ASCII "AB" -> CONTINUE UTF-16LE "가나").
	// Entry 3: Split header/trailer across CONTINUE (tests sstReader.readBytes spanning CONTINUE).
	e0 := encodeXLUnicode("Hello", false, [][]byte{{1, 0, 2, 0}}, []byte{0xAA, 0xBB, 0xCC})
	e1 := encodeXLUnicode("한글", true, nil, nil)

	// Build SST header (cstTotal=4, cstUnique=4) + e0 + e1 + partial e2 ("AB" in 8-bit, total cch=4).
	var sstBody bytes.Buffer
	_ = binary.Write(&sstBody, binary.LittleEndian, uint32(4))
	_ = binary.Write(&sstBody, binary.LittleEndian, uint32(4))
	sstBody.Write(e0)
	sstBody.Write(e1)
	// Entry 2 header: cch=4, flags=0x00 (8-bit), then first 2 chars "AB".
	_ = binary.Write(&sstBody, binary.LittleEndian, uint16(4))
	sstBody.WriteByte(0x00)
	sstBody.WriteString("AB")

	// CONTINUE #1: flag=0x01 (switch to UTF-16LE), remaining 2 chars "가나",
	// plus Entry 3 header (cch=2, flags=0x08 rich with 1 run, 2 ASCII chars "XY", and 2 of 4 rich-run trailer bytes).
	var cont1 bytes.Buffer
	cont1.WriteByte(0x01) // UTF-16LE continuation
	for _, u := range utf16.Encode([]rune("가나")) {
		_ = binary.Write(&cont1, binary.LittleEndian, u)
	}
	_ = binary.Write(&cont1, binary.LittleEndian, uint16(2)) // cch=2
	cont1.WriteByte(0x08)                                    // fRichSt
	_ = binary.Write(&cont1, binary.LittleEndian, uint16(1)) // crun=1 (4 bytes trailer)
	cont1.WriteString("XY")
	cont1.Write([]byte{0x01, 0x02}) // first half of rich-run trailer

	// CONTINUE #2: remaining 2 bytes of Entry 3's rich-run trailer.
	cont2 := []byte{0x03, 0x04}

	var nextRecs bytes.Buffer
	nextRecs.Write(biffRecBytes(recCONTINUE, cont1.Bytes()))
	nextRecs.Write(biffRecBytes(recCONTINUE, cont2))

	rr := &recordReader{r: &nextRecs}
	sst, err := (biffRecord{recType: recSST, data: sstBody.Bytes()}).parseSST(rr)
	if err != nil {
		t.Fatalf("parseSST failed: %v", err)
	}

	want := []string{"Hello", "한글", "AB가나", "XY"}
	if len(sst) != len(want) {
		t.Fatalf("len(sst) = %d, want %d (%v)", len(sst), len(want), sst)
	}
	for i := range want {
		if sst[i] != want[i] {
			t.Errorf("sst[%d] = %q, want %q", i, sst[i], want[i])
		}
	}
}

func TestParseSSTErrors(t *testing.T) {
	makeSST := func(unique uint32, body []byte) biffRecord {
		buf := make([]byte, 8+len(body))
		binary.LittleEndian.PutUint32(buf[0:4], unique)
		binary.LittleEndian.PutUint32(buf[4:8], unique)
		copy(buf[8:], body)
		return biffRecord{recType: recSST, data: buf}
	}

	cases := []struct {
		name string
		rec  biffRecord
		next []byte
	}{
		{"short sst", biffRecord{recType: recSST, data: make([]byte, 7)}, nil},
		{"truncated string header", makeSST(1, []byte{0x01, 0x00}), nil},
		{"truncated rich header", makeSST(1, []byte{0x01, 0x00, 0x08, 0x00}), nil},
		{"truncated ext header", makeSST(1, []byte{0x01, 0x00, 0x04, 0x01, 0x02}), nil},
		{"truncated char data", makeSST(1, []byte{0x03, 0x00, 0x00, 'A'}), nil},
		{"truncated utf16 char byte", makeSST(1, []byte{0x01, 0x00, 0x01, 0x41}), nil},
		{"truncated trailer", makeSST(1, []byte{0x01, 0x00, 0x08, 0x01, 0x00, 'A', 0x00}), nil},
		{"non-continue record in readBytes", makeSST(1, []byte{0x01, 0x00, 0x08, 0x01, 0x00, 'A'}), biffRecBytes(recEOF, nil)},
		{"non-continue record in readChars", makeSST(1, []byte{0x02, 0x00, 0x00, 'A'}), biffRecBytes(recEOF, nil)},
		{"empty continue record in readChars", makeSST(1, []byte{0x02, 0x00, 0x00, 'A'}), biffRecBytes(recCONTINUE, nil)},
		{"readBytes spanning missing continue", makeSST(1, []byte{0x01, 0x00, 0x08, 0x01, 0x00, 'A', 0x00}), biffRecBytes(recEOF, nil)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := &recordReader{r: bytes.NewReader(tc.next)}
			if _, err := tc.rec.parseSST(rr); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
}

func TestParseNumericAndCellRecords(t *testing.T) {
	// RK
	rkData := make([]byte, 10)
	binary.LittleEndian.PutUint16(rkData[0:2], 3)
	binary.LittleEndian.PutUint16(rkData[2:4], 4)
	binary.LittleEndian.PutUint16(rkData[4:6], 2)
	binary.LittleEndian.PutUint32(rkData[6:10], encodeRKInt(250, true))
	rw, col, ixfe, val, err := (biffRecord{recType: recRK, data: rkData}).parseRK()
	if err != nil || rw != 3 || col != 4 || ixfe != 2 || val != 2.5 {
		t.Fatalf("parseRK = (%d,%d,%d,%v,%v), want (3,4,2,2.5,nil)", rw, col, ixfe, val, err)
	}
	if _, _, _, _, err := (biffRecord{recType: recRK, data: make([]byte, 9)}).parseRK(); err == nil {
		t.Fatal("expected error for malformed RK")
	}

	// NUMBER
	numData := make([]byte, 14)
	binary.LittleEndian.PutUint16(numData[0:2], 1)
	binary.LittleEndian.PutUint16(numData[2:4], 2)
	binary.LittleEndian.PutUint16(numData[4:6], 5)
	binary.LittleEndian.PutUint64(numData[6:14], math.Float64bits(-123.75))
	rw, col, ixfe, val, err = (biffRecord{recType: recNUMBER, data: numData}).parseNUMBER()
	if err != nil || rw != 1 || col != 2 || ixfe != 5 || val != -123.75 {
		t.Fatalf("parseNUMBER = (%d,%d,%d,%v,%v)", rw, col, ixfe, val, err)
	}
	if _, _, _, _, err := (biffRecord{recType: recNUMBER, data: make([]byte, 13)}).parseNUMBER(); err == nil {
		t.Fatal("expected error for malformed NUMBER")
	}

	// MULRK
	mulrk := make([]byte, 4+2*6+2)
	binary.LittleEndian.PutUint16(mulrk[0:2], 5) // row
	binary.LittleEndian.PutUint16(mulrk[2:4], 2) // colFirst
	binary.LittleEndian.PutUint16(mulrk[4:6], 1)
	binary.LittleEndian.PutUint32(mulrk[6:10], encodeRKInt(10, false))
	binary.LittleEndian.PutUint16(mulrk[10:12], 3)
	binary.LittleEndian.PutUint32(mulrk[12:16], encodeRKFloat(4.5, false))
	binary.LittleEndian.PutUint16(mulrk[16:18], 3) // colLast
	rw, cols, ixfes, vals, err := (biffRecord{recType: recMULRK, data: mulrk}).parseMULRK()
	if err != nil || rw != 5 || len(cols) != 2 || cols[0] != 2 || cols[1] != 3 ||
		ixfes[0] != 1 || ixfes[1] != 3 || vals[0] != 10 || vals[1] != 4.5 {
		t.Fatalf("parseMULRK = (%d, %v, %v, %v, %v)", rw, cols, ixfes, vals, err)
	}
	if _, _, _, _, err := (biffRecord{recType: recMULRK, data: make([]byte, 5)}).parseMULRK(); err == nil {
		t.Fatal("expected error for malformed MULRK")
	}

	// LABELSST (valid + out-of-range + malformed)
	lsst := make([]byte, 10)
	binary.LittleEndian.PutUint16(lsst[0:2], 2)
	binary.LittleEndian.PutUint16(lsst[2:4], 1)
	binary.LittleEndian.PutUint32(lsst[6:10], 1)
	rw, col, s, err := (biffRecord{recType: recLABELSST, data: lsst}).parseLABELSST([]string{"A", "항목"})
	if err != nil || rw != 2 || col != 1 || s != "항목" {
		t.Fatalf("parseLABELSST = (%d,%d,%q,%v)", rw, col, s, err)
	}
	binary.LittleEndian.PutUint32(lsst[6:10], 99)
	_, _, s, err = (biffRecord{recType: recLABELSST, data: lsst}).parseLABELSST([]string{"A"})
	var parseErr *ParseError
	if !errors.As(err, &parseErr) || parseErr.Kind != InvalidSharedStringIndex || s != "" {
		t.Fatalf("parseLABELSST out-of-range = (%q,%v), want InvalidSharedStringIndex", s, err)
	}
	if _, _, _, err := (biffRecord{recType: recLABELSST, data: make([]byte, 9)}).parseLABELSST(nil); err == nil {
		t.Fatal("expected error for malformed LABELSST")
	}

	// BOOLERR
	beTrue := []byte{1, 0, 2, 0, 0, 0, 1, 0}
	rw, col, v, isBool, err := (biffRecord{recType: recBOOLERR, data: beTrue}).parseBOOLERR()
	if err != nil || rw != 1 || col != 2 || !isBool || !v.Boolean {
		t.Fatalf("parseBOOLERR(true) = (%d,%d,%v,%v,%v)", rw, col, v, isBool, err)
	}
	beErr := []byte{1, 0, 3, 0, 0, 0, 0x07, 1}
	rw, col, v, isBool, err = (biffRecord{recType: recBOOLERR, data: beErr}).parseBOOLERR()
	if err != nil || rw != 1 || col != 3 || isBool || v.Text != "#DIV/0!" {
		t.Fatalf("parseBOOLERR(err) = (%d,%d,%v,%v,%v)", rw, col, v, isBool, err)
	}
	if _, _, _, _, err := (biffRecord{recType: recBOOLERR, data: make([]byte, 7)}).parseBOOLERR(); err == nil {
		t.Fatal("expected error for malformed BOOLERR")
	}

	// ROW
	rowData := []byte{4, 0, 1, 0, 6, 0}
	rw, firstCol, lastCol, err := (biffRecord{recType: recROW, data: rowData}).parseROW()
	if err != nil || rw != 4 || firstCol != 1 || lastCol != 5 {
		t.Fatalf("parseROW = (%d,%d,%d,%v), want (4,1,5,nil)", rw, firstCol, lastCol, err)
	}
	if _, _, _, err := (biffRecord{recType: recROW, data: make([]byte, 5)}).parseROW(); err == nil {
		t.Fatal("expected error for malformed ROW")
	}

	// BLANK & MULBLANK
	rw, col, err = (biffRecord{recType: recBLANK, data: []byte{2, 0, 5, 0, 0, 0}}).parseBLANK()
	if err != nil || rw != 2 || col != 5 {
		t.Fatalf("parseBLANK = (%d,%d,%v)", rw, col, err)
	}
	if _, _, err := (biffRecord{recType: recBLANK, data: make([]byte, 3)}).parseBLANK(); err == nil {
		t.Fatal("expected error for malformed BLANK")
	}

	mbData := make([]byte, 4+3*2+2)
	binary.LittleEndian.PutUint16(mbData[0:2], 7)
	binary.LittleEndian.PutUint16(mbData[2:4], 1)
	binary.LittleEndian.PutUint16(mbData[10:12], 3)
	rw, cols, err = (biffRecord{recType: recMULBLANK, data: mbData}).parseMULBLANK()
	if err != nil || rw != 7 || len(cols) != 3 || cols[0] != 1 || cols[1] != 2 || cols[2] != 3 {
		t.Fatalf("parseMULBLANK = (%d,%v,%v)", rw, cols, err)
	}
	if _, _, err := (biffRecord{recType: recMULBLANK, data: make([]byte, 5)}).parseMULBLANK(); err == nil {
		t.Fatal("expected error for malformed MULBLANK")
	}
}

func TestParseFormatXFDateMode(t *testing.T) {
	// FORMAT 8-bit
	fmt8 := append([]byte{0xA4, 0x00, 10, 0, 0x00}, []byte("yyyy-mm-dd")...)
	ifmt, code, err := (biffRecord{recType: recFORMAT, data: fmt8}).parseFORMAT()
	if err != nil || ifmt != 164 || code != "yyyy-mm-dd" {
		t.Fatalf("parseFORMAT(8-bit) = (%d,%q,%v)", ifmt, code, err)
	}

	// FORMAT UTF-16LE
	u16 := utf16.Encode([]rune(`yyyy"년"mm"월"`))
	fmt16 := make([]byte, 5+len(u16)*2)
	binary.LittleEndian.PutUint16(fmt16[0:2], 165)
	binary.LittleEndian.PutUint16(fmt16[2:4], uint16(len(u16)))
	fmt16[4] = 0x01
	for i, u := range u16 {
		binary.LittleEndian.PutUint16(fmt16[5+i*2:7+i*2], u)
	}
	ifmt, code, err = (biffRecord{recType: recFORMAT, data: fmt16}).parseFORMAT()
	if err != nil || ifmt != 165 || code != `yyyy"년"mm"월"` {
		t.Fatalf("parseFORMAT(UTF-16LE) = (%d,%q,%v)", ifmt, code, err)
	}

	// FORMAT errors
	if _, _, err := (biffRecord{recType: recFORMAT, data: make([]byte, 4)}).parseFORMAT(); err == nil {
		t.Fatal("expected error for short FORMAT")
	}
	if _, _, err := (biffRecord{recType: recFORMAT, data: []byte{0xA4, 0x00, 5, 0, 0x00, 'a', 'b'}}).parseFORMAT(); err == nil {
		t.Fatal("expected error for truncated FORMAT string")
	}

	// XF
	xf := make([]byte, 20)
	binary.LittleEndian.PutUint16(xf[2:4], 14)
	ifmt, err = (biffRecord{recType: recXF, data: xf}).parseXF()
	if err != nil || ifmt != 14 {
		t.Fatalf("parseXF = (%d,%v), want (14,nil)", ifmt, err)
	}
	if _, err := (biffRecord{recType: recXF, data: make([]byte, 3)}).parseXF(); err == nil {
		t.Fatal("expected error for malformed XF")
	}

	// DATEMODE
	is1904, err := (biffRecord{recType: recDATEMODE, data: []byte{0, 0}}).parseDATEMODE()
	if err != nil || is1904 {
		t.Fatalf("parseDATEMODE(0) = (%v,%v)", is1904, err)
	}
	is1904, err = (biffRecord{recType: recDATEMODE, data: []byte{1, 0}}).parseDATEMODE()
	if err != nil || !is1904 {
		t.Fatalf("parseDATEMODE(1) = (%v,%v)", is1904, err)
	}
	if _, err := (biffRecord{recType: recDATEMODE, data: []byte{1}}).parseDATEMODE(); err == nil {
		t.Fatal("expected error for malformed DATEMODE")
	}
}

func TestParseLabelRStringAndXLUnicodeString(t *testing.T) {
	// LABEL (8-bit)
	labelPayload := append([]byte{1, 0, 2, 0, 0, 0}, encodeXLUnicode("Plain", false, nil, nil)...)
	rw, col, val, err := (biffRecord{recType: recLABEL, data: labelPayload}).parseLABEL()
	if err != nil || rw != 1 || col != 2 || val != "Plain" {
		t.Fatalf("parseLABEL = (%d,%d,%q,%v)", rw, col, val, err)
	}

	// RSTRING (UTF-16LE + rich + ext)
	rstrPayload := append([]byte{3, 0, 4, 0, 0, 0}, encodeXLUnicode("서식텍스트", true, [][]byte{{0, 0, 1, 0}}, []byte{9, 8})...)
	rw, col, val, err = (biffRecord{recType: recRSTRING, data: rstrPayload}).parseRSTRING()
	if err != nil || rw != 3 || col != 4 || val != "서식텍스트" {
		t.Fatalf("parseRSTRING = (%d,%d,%q,%v)", rw, col, val, err)
	}

	// Malformed LABEL & RSTRING
	if _, _, _, err := (biffRecord{recType: recLABEL, data: make([]byte, 7)}).parseLABEL(); err == nil {
		t.Fatal("expected error for short LABEL")
	}
	if _, _, _, err := (biffRecord{recType: recLABEL, data: []byte{0, 0, 0, 0, 0, 0, 5, 0, 0}}).parseLABEL(); err == nil {
		t.Fatal("expected error for truncated LABEL string")
	}
	if _, _, _, err := (biffRecord{recType: recRSTRING, data: make([]byte, 7)}).parseRSTRING(); err == nil {
		t.Fatal("expected error for short RSTRING")
	}
	if _, _, _, err := (biffRecord{recType: recRSTRING, data: []byte{0, 0, 0, 0, 0, 0, 5, 0, 0}}).parseRSTRING(); err == nil {
		t.Fatal("expected error for truncated RSTRING string")
	}

	// parseXLUnicodeString error paths
	errCases := []struct {
		name string
		data []byte
	}{
		{"truncated header", []byte{1, 0}},
		{"invalid flags", []byte{1, 0, 0x02, 'A'}},
		{"truncated rich header", []byte{1, 0, 0x08, 0}},
		{"truncated ext header", []byte{1, 0, 0x04, 1, 2}},
		{"ext size exceeds remaining", []byte{1, 0, 0x04, 99, 0, 0, 0, 'A'}},
		{"truncated char data", []byte{4, 0, 0x00, 'A', 'B'}},
		{"truncated formatting trailer", []byte{1, 0, 0x08, 1, 0, 'A', 1, 2}},
	}
	for _, tc := range errCases {
		if _, err := parseXLUnicodeString(tc.data); err == nil {
			t.Errorf("parseXLUnicodeString(%s): expected error, got nil", tc.name)
		}
	}
}

func TestParseFormulaAndString(t *testing.T) {
	makeFormula := func(rw, col, ixfe uint16, result [8]byte) biffRecord {
		buf := make([]byte, 22)
		binary.LittleEndian.PutUint16(buf[0:2], rw)
		binary.LittleEndian.PutUint16(buf[2:4], col)
		binary.LittleEndian.PutUint16(buf[4:6], ixfe)
		copy(buf[6:14], result[:])
		return biffRecord{recType: recFORMULA, data: buf}
	}

	// Numeric
	var numRes [8]byte
	binary.LittleEndian.PutUint64(numRes[:], math.Float64bits(99.25))
	rw, col, ixfe, v, kind, err := makeFormula(1, 0, 2, numRes).parseFORMULA()
	if err != nil || rw != 1 || col != 0 || ixfe != 2 || kind != formulaNumeric || v.Number != 99.25 {
		t.Fatalf("formulaNumeric = (%d,%d,%d,%v,%v,%v)", rw, col, ixfe, v, kind, err)
	}

	// String pending
	_, _, _, v, kind, err = makeFormula(1, 1, 0, [8]byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}).parseFORMULA()
	if err != nil || kind != formulaStringPending || v != (CellValue{}) {
		t.Fatalf("formulaStringPending = (%v,%v,%v)", v, kind, err)
	}

	// Boolean
	_, _, _, v, kind, err = makeFormula(1, 2, 0, [8]byte{1, 0, 1, 0, 0, 0, 0xFF, 0xFF}).parseFORMULA()
	if err != nil || kind != formulaBoolean || !v.Boolean {
		t.Fatalf("formulaBoolean = (%v,%v,%v)", v, kind, err)
	}

	// Error
	_, _, _, v, kind, err = makeFormula(1, 3, 0, [8]byte{2, 0, 0x2A, 0, 0, 0, 0xFF, 0xFF}).parseFORMULA()
	if err != nil || kind != formulaErrorValue || v.Text != "#N/A" {
		t.Fatalf("formulaErrorValue = (%v,%v,%v)", v, kind, err)
	}

	// Blank
	_, _, _, v, kind, err = makeFormula(1, 4, 0, [8]byte{3, 0, 0, 0, 0, 0, 0xFF, 0xFF}).parseFORMULA()
	if err != nil || kind != formulaBlank || v != (CellValue{}) {
		t.Fatalf("formulaBlank = (%v,%v,%v)", v, kind, err)
	}

	// Unknown special type
	if _, _, _, _, _, err := makeFormula(1, 5, 0, [8]byte{4, 0, 0, 0, 0, 0, 0xFF, 0xFF}).parseFORMULA(); err == nil {
		t.Fatal("expected error for unknown formula result type")
	}

	// Malformed FORMULA (< 14 bytes)
	if _, _, _, _, _, err := (biffRecord{recType: recFORMULA, data: make([]byte, 13)}).parseFORMULA(); err == nil {
		t.Fatal("expected error for malformed FORMULA")
	}

	// parseSTRING (rich + ext + UTF-16LE)
	strRec := biffRecord{
		recType: recSTRING,
		data:    encodeXLUnicode("수식결과", true, [][]byte{{0, 0, 1, 0}}, []byte{0x10, 0x20}),
	}
	gotStr, err := strRec.parseSTRING(&recordReader{r: bytes.NewReader(nil)})
	if err != nil || gotStr != "수식결과" {
		t.Fatalf("parseSTRING = (%q, %v), want (%q, nil)", gotStr, err, "수식결과")
	}

	// parseSTRING error paths
	strErrCases := []struct {
		name string
		data []byte
	}{
		{"truncated header", []byte{1, 0}},
		{"truncated rich header", []byte{1, 0, 0x08, 0}},
		{"truncated ext header", []byte{1, 0, 0x04, 1, 2}},
		{"truncated char data", []byte{3, 0, 0x00, 'A'}},
		{"truncated trailer", []byte{1, 0, 0x08, 1, 0, 'A', 1}},
	}
	for _, tc := range strErrCases {
		if _, err := (biffRecord{recType: recSTRING, data: tc.data}).parseSTRING(&recordReader{r: bytes.NewReader(nil)}); err == nil {
			t.Errorf("parseSTRING(%s): expected error, got nil", tc.name)
		}
	}
}
