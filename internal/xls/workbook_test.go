package xls

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"narak/internal/xls/cfb"
)

const recBOF = 0x0809

func biffBOF(substreamType uint16) []byte {
	payload := make([]byte, 16)
	binary.LittleEndian.PutUint16(payload[0:2], 0x0600) // BIFF8
	binary.LittleEndian.PutUint16(payload[2:4], substreamType)
	return biffRecBytes(recBOF, payload)
}

func biffBOUNDSHEET(offset uint32, sheetType byte, name string, highByte bool) []byte {
	var body bytes.Buffer
	_ = binary.Write(&body, binary.LittleEndian, offset)
	body.WriteByte(0x00) // hsState = visible
	body.WriteByte(sheetType)
	if highByte {
		u16 := utf16.Encode([]rune(name))
		body.WriteByte(byte(len(u16)))
		body.WriteByte(0x01)
		for _, u := range u16 {
			_ = binary.Write(&body, binary.LittleEndian, u)
		}
	} else {
		body.WriteByte(byte(len(name)))
		body.WriteByte(0x00)
		body.WriteString(name)
	}
	return biffRecBytes(recBOUNDSHEET, body.Bytes())
}

func biffFORMAT(ifmt uint16, code string, highByte bool) []byte {
	var body bytes.Buffer
	_ = binary.Write(&body, binary.LittleEndian, ifmt)
	if highByte {
		u16 := utf16.Encode([]rune(code))
		_ = binary.Write(&body, binary.LittleEndian, uint16(len(u16)))
		body.WriteByte(0x01)
		for _, u := range u16 {
			_ = binary.Write(&body, binary.LittleEndian, u)
		}
	} else {
		_ = binary.Write(&body, binary.LittleEndian, uint16(len(code)))
		body.WriteByte(0x00)
		body.WriteString(code)
	}
	return biffRecBytes(recFORMAT, body.Bytes())
}

func biffXF(ifmt uint16) []byte {
	payload := make([]byte, 20)
	binary.LittleEndian.PutUint16(payload[2:4], ifmt)
	return biffRecBytes(recXF, payload)
}

func biffROW(rw, firstCol, lastColExclusive uint16) []byte {
	payload := make([]byte, 16)
	binary.LittleEndian.PutUint16(payload[0:2], rw)
	binary.LittleEndian.PutUint16(payload[2:4], firstCol)
	binary.LittleEndian.PutUint16(payload[4:6], lastColExclusive)
	return biffRecBytes(recROW, payload)
}

func biffRK(rw, col, ixfe uint16, rk uint32) []byte {
	payload := make([]byte, 10)
	binary.LittleEndian.PutUint16(payload[0:2], rw)
	binary.LittleEndian.PutUint16(payload[2:4], col)
	binary.LittleEndian.PutUint16(payload[4:6], ixfe)
	binary.LittleEndian.PutUint32(payload[6:10], rk)
	return biffRecBytes(recRK, payload)
}

func biffNUMBER(rw, col, ixfe uint16, v float64) []byte {
	payload := make([]byte, 14)
	binary.LittleEndian.PutUint16(payload[0:2], rw)
	binary.LittleEndian.PutUint16(payload[2:4], col)
	binary.LittleEndian.PutUint16(payload[4:6], ixfe)
	binary.LittleEndian.PutUint64(payload[6:14], math.Float64bits(v))
	return biffRecBytes(recNUMBER, payload)
}

func biffLABELSST(rw, col, ixfe uint16, sstIdx uint32) []byte {
	payload := make([]byte, 10)
	binary.LittleEndian.PutUint16(payload[0:2], rw)
	binary.LittleEndian.PutUint16(payload[2:4], col)
	binary.LittleEndian.PutUint16(payload[4:6], ixfe)
	binary.LittleEndian.PutUint32(payload[6:10], sstIdx)
	return biffRecBytes(recLABELSST, payload)
}

func biffFORMULA(rw, col, ixfe uint16, result [8]byte) []byte {
	payload := make([]byte, 22)
	binary.LittleEndian.PutUint16(payload[0:2], rw)
	binary.LittleEndian.PutUint16(payload[2:4], col)
	binary.LittleEndian.PutUint16(payload[4:6], ixfe)
	copy(payload[6:14], result[:])
	return biffRecBytes(recFORMULA, payload)
}

func wrapCFBWorkbook(t *testing.T, workbookStream []byte) []byte {
	t.Helper()
	w := cfb.NewWriter()
	if err := w.AddStream("Workbook", workbookStream); err != nil {
		t.Fatalf("cfb AddStream: %v", err)
	}
	raw, err := w.Bytes()
	if err != nil {
		t.Fatalf("cfb Bytes: %v", err)
	}
	return raw
}

type sheetSpec struct {
	name      string
	sheetType byte
	highByte  bool
	stream    []byte
}

func buildMinimalBIFF8Workbook(t *testing.T, date1904 bool, globalsExtra []byte, sheets []sheetSpec) []byte {
	t.Helper()

	var prefix bytes.Buffer
	prefix.Write(biffBOF(0x0005)) // workbook globals
	if date1904 {
		prefix.Write(biffRecBytes(recDATEMODE, []byte{1, 0}))
	} else {
		prefix.Write(biffRecBytes(recDATEMODE, []byte{0, 0}))
	}
	prefix.Write(globalsExtra)

	// Calculate total size of BOUNDSHEET records + EOF to know exact sheet offsets.
	bsSize := 0
	for _, s := range sheets {
		bsSize += len(biffBOUNDSHEET(0, s.sheetType, s.name, s.highByte))
	}
	eofRec := biffRecBytes(recEOF, nil)

	var globals bytes.Buffer
	globals.Write(prefix.Bytes())
	nextOffset := uint32(prefix.Len() + bsSize + len(eofRec))
	for _, s := range sheets {
		globals.Write(biffBOUNDSHEET(nextOffset, s.sheetType, s.name, s.highByte))
		nextOffset += uint32(len(s.stream))
	}
	globals.Write(eofRec)

	for _, s := range sheets {
		globals.Write(s.stream)
	}
	return wrapCFBWorkbook(t, globals.Bytes())
}

func TestWorkbookFullBIFF8Regression(t *testing.T) {
	// Globals: FORMAT (164 custom date, 165 custom numeric), XF 0..3, SST + CONTINUE.
	var globals bytes.Buffer
	globals.Write(biffFORMAT(164, `yyyy"년" mm"월" dd"일"`, true))
	globals.Write(biffFORMAT(165, `#,##0"원";-#,##0"원"`, true))
	globals.Write(biffXF(0))   // ixfe 0: General (numeric)
	globals.Write(biffXF(14))  // ixfe 1: builtin date
	globals.Write(biffXF(164)) // ixfe 2: custom date
	globals.Write(biffXF(165)) // ixfe 3: custom numeric

	// SST with 3 strings; third string splits across CONTINUE.
	var sstBody bytes.Buffer
	_ = binary.Write(&sstBody, binary.LittleEndian, uint32(3))
	_ = binary.Write(&sstBody, binary.LittleEndian, uint32(3))
	sstBody.Write(encodeXLUnicode("품목", true, nil, nil))
	sstBody.Write(encodeXLUnicode("매출", true, [][]byte{{0, 0, 1, 0}}, nil))
	// Entry 2: cch=6, 8-bit "Q1-" then CONTINUE UTF-16LE "보고서"
	_ = binary.Write(&sstBody, binary.LittleEndian, uint16(6))
	sstBody.WriteByte(0x00)
	sstBody.WriteString("Q1-")

	var cont bytes.Buffer
	cont.WriteByte(0x01)
	for _, u := range utf16.Encode([]rune("보고서")) {
		_ = binary.Write(&cont, binary.LittleEndian, u)
	}
	globals.Write(biffRecBytes(recSST, sstBody.Bytes()))
	globals.Write(biffRecBytes(recCONTINUE, cont.Bytes()))

	// Sheet 1 ("매출현황"): exercises every supported cell record type.
	var s1 bytes.Buffer
	s1.Write(biffBOF(0x0010))
	s1.Write(biffROW(0, 0, 4)) // pending span for row 0 (cols 0..3)
	s1.Write(biffROW(1, 0, 7)) // pending span for row 1 (cols 0..6)

	// Row 0: LABELSST, LABEL, RSTRING, LABELSST(continued)
	s1.Write(biffLABELSST(0, 0, 0, 0)) // "품목"
	s1.Write(biffRecBytes(recLABEL, append([]byte{0, 0, 1, 0, 0, 0}, encodeXLUnicode("LabelASCII", false, nil, nil)...)))
	s1.Write(biffRecBytes(recRSTRING, append([]byte{0, 0, 2, 0, 0, 0}, encodeXLUnicode("서식셀", true, [][]byte{{0, 0, 2, 0}}, nil)...)))
	s1.Write(biffLABELSST(0, 3, 0, 2)) // "Q1-보고서"
	// ROW record arriving while row 0 is already current (updates FirstCol/LastCol directly).
	s1.Write(biffROW(0, 0, 4))

	// Row 1: RK(numeric), RK(date XF=1), MULRK(numeric XF=3 + date XF=2), NUMBER(numeric), NUMBER(date XF=1 with time), BLANK
	s1.Write(biffRK(1, 0, 0, encodeRKInt(1500, false)))  // 1500
	s1.Write(biffRK(1, 1, 1, encodeRKInt(46099, false))) // 2026-03-18
	mulrk := make([]byte, 4+2*6+2)
	binary.LittleEndian.PutUint16(mulrk[0:2], 1)
	binary.LittleEndian.PutUint16(mulrk[2:4], 2)                           // colFirst=2
	binary.LittleEndian.PutUint16(mulrk[4:6], 3)                           // ixfe=3 (custom numeric)
	binary.LittleEndian.PutUint32(mulrk[6:10], encodeRKInt(1250, true))    // 12.5
	binary.LittleEndian.PutUint16(mulrk[10:12], 2)                         // ixfe=2 (custom date)
	binary.LittleEndian.PutUint32(mulrk[12:16], encodeRKInt(46100, false)) // 2026-03-19
	binary.LittleEndian.PutUint16(mulrk[16:18], 3)                         // colLast=3
	s1.Write(biffRecBytes(recMULRK, mulrk))
	s1.Write(biffNUMBER(1, 4, 99, 3.1415)) // ixfe out-of-range -> numeric 3.1415
	s1.Write(biffNUMBER(1, 5, 1, 46099.5)) // 2026-03-18 12:00:00
	s1.Write(biffRecBytes(recBLANK, []byte{1, 0, 6, 0, 0, 0}))

	// Row 2: MULBLANK (cols 0..1), BOOLERR (true, false, #DIV/0!), unknown record (skipped)
	mulblank := make([]byte, 4+2*2+2)
	binary.LittleEndian.PutUint16(mulblank[0:2], 2)
	binary.LittleEndian.PutUint16(mulblank[2:4], 0)
	binary.LittleEndian.PutUint16(mulblank[8:10], 1)
	s1.Write(biffRecBytes(recMULBLANK, mulblank))
	s1.Write(biffRecBytes(recBOOLERR, []byte{2, 0, 2, 0, 0, 0, 1, 0}))    // TRUE
	s1.Write(biffRecBytes(recBOOLERR, []byte{2, 0, 3, 0, 0, 0, 0, 0}))    // FALSE
	s1.Write(biffRecBytes(recBOOLERR, []byte{2, 0, 4, 0, 0, 0, 0x07, 1})) // #DIV/0!
	s1.Write(biffRecBytes(0x00FF, []byte{1, 2, 3, 4}))                    // unknown record ignored

	// Row 3: FORMULA (numeric, date XF, bool, error, blank, string-pending + STRING) + orphan STRING
	var fNum [8]byte
	binary.LittleEndian.PutUint64(fNum[:], math.Float64bits(42.5))
	var fDate [8]byte
	binary.LittleEndian.PutUint64(fDate[:], math.Float64bits(46101))
	s1.Write(biffFORMULA(3, 0, 0, fNum))                                          // 42.5
	s1.Write(biffFORMULA(3, 1, 1, fDate))                                         // 2026-03-20
	s1.Write(biffFORMULA(3, 2, 0, [8]byte{1, 0, 1, 0, 0, 0, 0xFF, 0xFF}))         // true
	s1.Write(biffFORMULA(3, 3, 0, [8]byte{2, 0, 0x2A, 0, 0, 0, 0xFF, 0xFF}))      // #N/A
	s1.Write(biffFORMULA(3, 4, 0, [8]byte{3, 0, 0, 0, 0, 0, 0xFF, 0xFF}))         // blank
	s1.Write(biffFORMULA(3, 5, 0, [8]byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}))         // string pending
	s1.Write(biffRecBytes(recSTRING, encodeXLUnicode("합계완료", true, nil, nil)))    // resolves col 5
	s1.Write(biffRecBytes(recSTRING, encodeXLUnicode("orphan", false, nil, nil))) // ignored
	s1.Write(biffRecBytes(recEOF, nil))

	// Sheet 2 (Chart, sheetType=0x02): must be filtered out of SheetNames().
	var sChart bytes.Buffer
	sChart.Write(biffBOF(0x0020))
	sChart.Write(biffRecBytes(recEOF, nil))

	// Sheet 3 ("Summary"): high column index (>= 256) and ends at io.EOF without recEOF.
	var s3 bytes.Buffer
	s3.Write(biffBOF(0x0010))
	s3.Write(biffLABELSST(0, 260, 0, 1)) // col 260 -> "JA", value "매출"

	rawXLS := buildMinimalBIFF8Workbook(t, false, globals.Bytes(), []sheetSpec{
		{name: "매출현황", sheetType: 0x00, highByte: true, stream: s1.Bytes()},
		{name: "Chart1", sheetType: 0x02, highByte: false, stream: sChart.Bytes()},
		{name: "Summary", sheetType: 0x00, highByte: false, stream: s3.Bytes()},
	})

	// 1. OpenReader + SheetNames
	f, err := OpenReader(bytes.NewReader(rawXLS))
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}
	gotNames := f.SheetNames()
	wantNames := []string{"매출현황", "Summary"}
	if len(gotNames) != len(wantNames) || gotNames[0] != wantNames[0] || gotNames[1] != wantNames[1] {
		t.Fatalf("SheetNames = %v, want %v", gotNames, wantNames)
	}

	// Non-existent sheet yields zero rows.
	for row := range f.ReadRows("NoSuchSheet") {
		t.Fatalf("unexpected row from missing sheet: %+v", row)
	}

	// Collect all rows from "매출현황".
	var rows []Row
	for row := range f.ReadRows("매출현황") {
		if row.Error != nil {
			t.Fatalf("unexpected row error: %v", row.Error)
		}
		rows = append(rows, row)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(rows))
	}

	// Verify Row 0
	if rows[0].Index != 0 || rows[0].FirstCol != 0 || rows[0].LastCol != 3 {
		t.Errorf("row 0 meta = (%d, %d..%d), want (0, 0..3)", rows[0].Index, rows[0].FirstCol, rows[0].LastCol)
	}
	wantR0 := []Cell{
		{Column: "A", Index: 0, Type: TypeString, Value: CellValue{Text: "품목"}},
		{Column: "B", Index: 1, Type: TypeString, Value: CellValue{Text: "LabelASCII"}},
		{Column: "C", Index: 2, Type: TypeString, Value: CellValue{Text: "서식셀"}},
		{Column: "D", Index: 3, Type: TypeString, Value: CellValue{Text: "Q1-보고서"}},
	}
	assertCellsEqual(t, "row 0", rows[0].Cells, wantR0)

	// Verify Row 1
	if rows[1].Index != 1 || rows[1].FirstCol != 0 || rows[1].LastCol != 6 {
		t.Errorf("row 1 meta = (%d, %d..%d), want (1, 0..6)", rows[1].Index, rows[1].FirstCol, rows[1].LastCol)
	}
	wantR1 := []Cell{
		{Column: "A", Index: 0, Type: TypeNumeric, Value: CellValue{Number: float64(1500)}},
		{Column: "B", Index: 1, Type: TypeDate, Value: CellValue{Date: time.Date(2026, 3, 18, 0, 0, 0, 0, time.UTC)}},
		{Column: "C", Index: 2, Type: TypeNumeric, Value: CellValue{Number: float64(12.5)}},
		{Column: "D", Index: 3, Type: TypeDate, Value: CellValue{Date: time.Date(2026, 3, 19, 0, 0, 0, 0, time.UTC)}},
		{Column: "E", Index: 4, Type: TypeNumeric, Value: CellValue{Number: float64(3.1415)}},
		{Column: "F", Index: 5, Type: TypeDate, Value: CellValue{Date: time.Date(2026, 3, 18, 12, 0, 0, 0, time.UTC)}},
		{Column: "G", Index: 6, Type: TypeBlank, Value: CellValue{}},
	}
	assertCellsEqual(t, "row 1", rows[1].Cells, wantR1)

	// Verify Row 2
	wantR2 := []Cell{
		{Column: "A", Index: 0, Type: TypeBlank, Value: CellValue{}},
		{Column: "B", Index: 1, Type: TypeBlank, Value: CellValue{}},
		{Column: "C", Index: 2, Type: TypeBoolean, Value: CellValue{Boolean: true}},
		{Column: "D", Index: 3, Type: TypeBoolean, Value: CellValue{Boolean: false}},
		{Column: "E", Index: 4, Type: TypeError, Value: CellValue{Text: "#DIV/0!"}},
	}
	assertCellsEqual(t, "row 2", rows[2].Cells, wantR2)

	// Verify Row 3
	wantR3 := []Cell{
		{Column: "A", Index: 0, Type: TypeNumeric, Value: CellValue{Number: float64(42.5)}},
		{Column: "B", Index: 1, Type: TypeDate, Value: CellValue{Date: time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)}},
		{Column: "C", Index: 2, Type: TypeBoolean, Value: CellValue{Boolean: true}},
		{Column: "D", Index: 3, Type: TypeError, Value: CellValue{Text: "#N/A"}},
		{Column: "E", Index: 4, Type: TypeBlank, Value: CellValue{}},
		{Column: "F", Index: 5, Type: TypeString, Value: CellValue{Text: "합계완료"}},
	}
	assertCellsEqual(t, "row 3", rows[3].Cells, wantR3)

	// Early stop during ReadRows iteration.
	seen := 0
	for range f.ReadRows("매출현황") {
		seen++
		if seen == 2 {
			break
		}
	}
	if seen != 2 {
		t.Fatalf("early break saw %d rows, want 2", seen)
	}

	// Sheet 3 ("Summary") with col 260 ("JA") and EOF flush without recEOF.
	var s3Rows []Row
	for row := range f.ReadRows("Summary") {
		if row.Error != nil {
			t.Fatalf("Summary row error: %v", row.Error)
		}
		s3Rows = append(s3Rows, row)
	}
	if len(s3Rows) != 1 {
		t.Fatalf("Summary rows = %d, want 1", len(s3Rows))
	}
	assertCellsEqual(t, "Summary row 0", s3Rows[0].Cells, []Cell{
		{Column: "JA", Index: 260, Type: TypeString, Value: CellValue{Text: "매출"}},
	})

	// 2. OpenFile & Open (model.Workbook conversion)
	xlsPath := filepath.Join(t.TempDir(), "sample.xls")
	if err := os.WriteFile(xlsPath, rawXLS, 0o600); err != nil {
		t.Fatalf("write temp xls: %v", err)
	}

	f2, err := OpenFile(xlsPath)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	if len(f2.SheetNames()) != 2 {
		t.Fatalf("OpenFile SheetNames = %v", f2.SheetNames())
	}

	wb, err := Open(xlsPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[0].Name != "매출현황" || wb.Sheets[1].Name != "Summary" {
		t.Fatalf("wb.Sheets = %+v", wb.Sheets)
	}
	// Verify rendered cell text values in model.Workbook.
	gotRow1Texts := make([]string, len(wb.Sheets[0].Rows[1]))
	for i, c := range wb.Sheets[0].Rows[1] {
		gotRow1Texts[i] = c.Text
	}
	wantRow1Texts := []string{"1500", "2026-03-18", "12.5", "2026-03-19", "3.1415", "2026-03-18", ""}
	for i := range wantRow1Texts {
		if gotRow1Texts[i] != wantRow1Texts[i] {
			t.Errorf("wb sheet0 row1[%d] = %q, want %q", i, gotRow1Texts[i], wantRow1Texts[i])
		}
	}
	gotRow3Texts := make([]string, len(wb.Sheets[0].Rows[3]))
	for i, c := range wb.Sheets[0].Rows[3] {
		gotRow3Texts[i] = c.Text
	}
	wantRow3Texts := []string{"42.5", "2026-03-20", "TRUE", "#N/A", "", "합계완료"}
	for i := range wantRow3Texts {
		if gotRow3Texts[i] != wantRow3Texts[i] {
			t.Errorf("wb sheet0 row3[%d] = %q, want %q", i, gotRow3Texts[i], wantRow3Texts[i])
		}
	}
}

func TestWorkbook1904DateSystem(t *testing.T) {
	var globals bytes.Buffer
	globals.Write(biffXF(14)) // ixfe 0: builtin date

	var sheet bytes.Buffer
	sheet.Write(biffBOF(0x0010))
	sheet.Write(biffNUMBER(0, 0, 0, 1.5)) // 1904-01-02 12:00:00 UTC
	sheet.Write(biffRecBytes(recEOF, nil))

	raw := buildMinimalBIFF8Workbook(t, true, globals.Bytes(), []sheetSpec{
		{name: "Dates", sheetType: 0x00, highByte: false, stream: sheet.Bytes()},
	})

	xlsPath := filepath.Join(t.TempDir(), "date1904.xls")
	if err := os.WriteFile(xlsPath, raw, 0o600); err != nil {
		t.Fatalf("write temp xls: %v", err)
	}

	wb, err := Open(xlsPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if len(wb.Sheets) != 1 || len(wb.Sheets[0].Rows) != 1 || len(wb.Sheets[0].Rows[0]) != 1 {
		t.Fatalf("unexpected workbook shape: %+v", wb)
	}
	if got := wb.Sheets[0].Rows[0][0].Text; got != "1904-01-02" {
		t.Errorf("1904 date cell text = %q, want %q", got, "1904-01-02")
	}
}

type readerAtOnly struct {
	r io.ReaderAt
}

func (ro readerAtOnly) ReadAt(p []byte, off int64) (int, error) {
	return ro.r.ReadAt(p, off)
}

type readerAtSeeker struct {
	r *bytes.Reader
}

func (rs readerAtSeeker) ReadAt(p []byte, off int64) (int, error) {
	return rs.r.ReadAt(p, off)
}

func (rs readerAtSeeker) Seek(offset int64, whence int) (int64, error) {
	return rs.r.Seek(offset, whence)
}

type failingSeeker struct {
	failOnWhence int
	err          error
}

func (fs failingSeeker) ReadAt(p []byte, off int64) (int, error) { return 0, io.EOF }
func (fs failingSeeker) Seek(offset int64, whence int) (int64, error) {
	if whence == fs.failOnWhence {
		return 0, fs.err
	}
	return 16, nil
}

func TestOpenAndReaderSizeValidation(t *testing.T) {
	// Valid workbook opened via ReaderAt+Seeker (without Size() method).
	var sheet bytes.Buffer
	sheet.Write(biffBOF(0x0010))
	sheet.Write(biffRecBytes(recEOF, nil))
	raw := buildMinimalBIFF8Workbook(t, false, nil, []sheetSpec{
		{name: "S1", sheetType: 0x00, highByte: false, stream: sheet.Bytes()},
	})

	f, err := OpenReader(readerAtSeeker{r: bytes.NewReader(raw)})
	if err != nil {
		t.Fatalf("OpenReader(readerAtSeeker) failed: %v", err)
	}
	if names := f.SheetNames(); len(names) != 1 || names[0] != "S1" {
		t.Fatalf("SheetNames = %v, want [S1]", names)
	}

	// ReaderAt without Size() or Seeker.
	if _, err := OpenReader(readerAtOnly{r: bytes.NewReader(raw)}); err == nil {
		t.Fatal("expected error for ReaderAt without Size or Seeker")
	}

	// Seeker failing on SeekEnd and SeekStart.
	seekErr := errors.New("seek failure")
	if _, err := readerSize(failingSeeker{failOnWhence: io.SeekEnd, err: seekErr}); !errors.Is(err, seekErr) {
		t.Fatalf("expected SeekEnd error, got %v", err)
	}
	if _, err := readerSize(failingSeeker{failOnWhence: io.SeekStart, err: seekErr}); !errors.Is(err, seekErr) {
		t.Fatalf("expected SeekStart error, got %v", err)
	}

	// Missing file.
	missingPath := filepath.Join(t.TempDir(), "missing.xls")
	if _, err := OpenFile(missingPath); err == nil {
		t.Fatal("expected error for missing file in OpenFile")
	}
	if _, err := Open(missingPath); err == nil {
		t.Fatal("expected error for missing file in Open")
	}

	// Non-CFB bytes.
	if _, err := OpenReader(bytes.NewReader([]byte("not an xls file"))); err == nil {
		t.Fatal("expected error for non-CFB input")
	}

	// Valid CFB container missing "Workbook" stream.
	w := cfb.NewWriter()
	if err := w.AddStream("OtherStream", []byte("hello")); err != nil {
		t.Fatalf("AddStream: %v", err)
	}
	noWorkbook, err := w.Bytes()
	if err != nil {
		t.Fatalf("cfb Bytes: %v", err)
	}
	if _, err := OpenReader(bytes.NewReader(noWorkbook)); err == nil {
		t.Fatal("expected error when Workbook stream is absent")
	}

	// Workbook without recEOF (ends cleanly at io.EOF).
	wbNoEOF := wrapCFBWorkbook(t, biffBOF(0x0005))
	fNoEOF, err := OpenReader(bytes.NewReader(wbNoEOF))
	if err != nil {
		t.Fatalf("OpenReader(no EOF) failed: %v", err)
	}
	if len(fNoEOF.SheetNames()) != 0 {
		t.Fatalf("expected 0 sheets, got %v", fNoEOF.SheetNames())
	}
}

func TestWorkbookGlobalMalformedRecords(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
	}{
		{"truncated record body", []byte{0x0A, 0x00, 0x10, 0x00, 0x01}},
		{"malformed BOUNDSHEET", biffRecBytes(recBOUNDSHEET, make([]byte, 5))},
		{"malformed SST", biffRecBytes(recSST, make([]byte, 4))},
		{"malformed FORMAT", biffRecBytes(recFORMAT, make([]byte, 3))},
		{"malformed XF", biffRecBytes(recXF, make([]byte, 2))},
		{"malformed DATEMODE", biffRecBytes(recDATEMODE, []byte{1})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := wrapCFBWorkbook(t, tc.payload)
			if _, err := OpenReader(bytes.NewReader(raw)); err == nil {
				t.Fatalf("%s: expected error from OpenReader, got nil", tc.name)
			}
		})
	}
}

type failingStream struct {
	seekErr error
}

func (fs failingStream) Read(p []byte) (int, error)           { return 0, io.EOF }
func (fs failingStream) Seek(off int64, w int) (int64, error) { return 0, fs.seekErr }

func TestReadRowsSheetErrors(t *testing.T) {
	// Direct seek failure in readSheetRows.
	seekErr := errors.New("bad seek")
	fSeek := &File{
		stream: failingStream{seekErr: seekErr},
		sheets: []Sheet{{name: "S", offset: 100}},
	}
	var gotErr error
	for row := range fSeek.ReadRows("S") {
		gotErr = row.Error
	}
	if !errors.Is(gotErr, seekErr) {
		t.Fatalf("expected seek error %v, got %v", seekErr, gotErr)
	}

	// Malformed worksheet records surfaced via ReadRows and Open.
	malformedRecs := []struct {
		name string
		rec  []byte
	}{
		{"truncated header", []byte{0x7E, 0x02}},
		{"malformed RK", biffRecBytes(recRK, make([]byte, 4))},
		{"malformed BLANK", biffRecBytes(recBLANK, make([]byte, 2))},
		{"malformed MULBLANK", biffRecBytes(recMULBLANK, make([]byte, 4))},
		{"malformed MULRK", biffRecBytes(recMULRK, make([]byte, 4))},
		{"malformed NUMBER", biffRecBytes(recNUMBER, make([]byte, 4))},
		{"malformed LABELSST", biffRecBytes(recLABELSST, make([]byte, 4))},
		{"malformed LABEL", biffRecBytes(recLABEL, make([]byte, 4))},
		{"malformed RSTRING", biffRecBytes(recRSTRING, make([]byte, 4))},
		{"malformed BOOLERR", biffRecBytes(recBOOLERR, make([]byte, 4))},
		{"malformed FORMULA", biffRecBytes(recFORMULA, make([]byte, 4))},
		{"malformed STRING after FORMULA", append(
			biffFORMULA(0, 0, 0, [8]byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}),
			biffRecBytes(recSTRING, []byte{1, 0})...,
		)},
		{"malformed ROW", biffRecBytes(recROW, make([]byte, 2))},
	}

	for _, tc := range malformedRecs {
		t.Run(tc.name, func(t *testing.T) {
			var sheet bytes.Buffer
			sheet.Write(biffBOF(0x0010))
			sheet.Write(tc.rec)
			sheet.Write(biffRecBytes(recEOF, nil))

			raw := buildMinimalBIFF8Workbook(t, false, nil, []sheetSpec{
				{name: "Bad", sheetType: 0x00, highByte: false, stream: sheet.Bytes()},
			})

			p := filepath.Join(t.TempDir(), "bad.xls")
			if err := os.WriteFile(p, raw, 0o600); err != nil {
				t.Fatalf("write temp xls: %v", err)
			}
			if _, err := Open(p); err == nil {
				t.Fatalf("%s: expected error from Open, got nil", tc.name)
			}
		})
	}
}

func assertCellsEqual(t *testing.T, label string, got, want []Cell) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len(cells) = %d, want %d\ngot:  %+v\nwant: %+v", label, len(got), len(want), got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Column != w.Column || g.Index != w.Index || g.Type != w.Type {
			t.Errorf("%s[%d] meta = (%s,%d,%d), want (%s,%d,%d)",
				label, i, g.Column, g.Index, g.Type, w.Column, w.Index, w.Type)
			continue
		}
		if wt := w.Value.Date; w.Type == TypeDate {
			gt := g.Value.Date
			if !gt.Equal(wt) {
				t.Errorf("%s[%d] time = %v, want %v", label, i, g.Value, wt)
			}
			continue
		}
		if g.Value != w.Value {
			t.Errorf("%s[%d] value = %#v, want %#v", label, i, g.Value, w.Value)
		}
	}
}

func TestOpenMergedCells(t *testing.T) {
	input := append(biffBOF(0x0010), biffNUMBER(1, 0, 0, 42)...)
	input = append(input, biffNUMBER(2, 0, 0, 99)...)
	input = append(input, biffNUMBER(1, 2, 0, 12)...)
	input = append(input, biffRecBytes(recMERGEDCELLS, []byte{
		1, 0, // range count
		1, 0, 3, 0, 0, 0, 1, 0, // A2:B4
	})...)
	input = append(input, biffRecBytes(recEOF, nil)...)
	raw := buildMinimalBIFF8Workbook(t, false, nil, []sheetSpec{{name: "Report", stream: input}})
	path := filepath.Join(t.TempDir(), "merged.xls")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	wb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 1 || len(wb.Sheets[0].Rows) != 4 || len(wb.Sheets[0].Merges) != 1 {
		t.Fatalf("unexpected workbook shape: %+v", wb)
	}
	rows := wb.Sheets[0].Rows
	if len(rows[1]) != 2 || rows[1][0].Text != "42" || rows[1][1].Text != "12" || len(rows[2]) != 1 || len(rows[3]) != 0 {
		t.Fatalf("merged rows lost their source indexes: %+v", rows)
	}
	merge := wb.Sheets[0].Merges[0]
	if merge.R0 != 1 || merge.R1 != 3 || merge.C0 != 0 || merge.C1 != 1 {
		t.Errorf("merge = %+v, want A2:B4", merge)
	}
}

func TestInvalidMergeRecords(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		kind ParseErrorKind
	}{
		{[]byte{1}, TruncatedRecord},
		{[]byte{1, 0}, InvalidMergeRange},
		{[]byte{1, 0, 3, 0, 1, 0, 0, 0, 1, 0}, InvalidMergeRange},
	} {
		rec := biffRecord{recType: recMERGEDCELLS, data: tc.data}
		_, err := rec.parseMergedCells(nil)
		var malformed *ParseError
		if !errors.As(err, &malformed) || malformed.Kind != tc.kind {
			t.Errorf("payload %v: error = %v, want %v", tc.data, err, tc.kind)
		}
	}
}
