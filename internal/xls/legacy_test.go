package xls

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/xls/cfb"
)

func biffCell(recType uint16, row, col uint16, rest []byte) []byte {
	b := binary.LittleEndian.AppendUint16(nil, row)
	b = binary.LittleEndian.AppendUint16(b, col)
	b = append(b, 0, 0)
	return biffRecBytes(recType, append(b, rest...))
}

func biffByteString(s string) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, uint16(len(s))), s...)
}

func sheetText(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "old.xls")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	wb, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	var out []string
	for _, s := range wb.Sheets {
		out = append(out, s.Name)
		for _, row := range s.Rows {
			for _, c := range row {
				out = append(out, c.Text)
			}
		}
	}
	return strings.Join(out, "|")
}

// biff5Stream is an Excel 5.0/95 workbook in code page 949.
func biff5Stream() []byte {
	bof := func(kind byte) []byte { return biffRecBytes(recBOF, []byte{0, 5, kind, 0, 0, 0, 0, 0}) }
	name := "\xb8\xc5\xc3\xe2" // 매출
	head := append(bof(5), biffRecBytes(recCODEPAGE, []byte{0xB5, 0x03})...)
	offset := len(head) + 4 + 7 + len(name) + 4
	sheet := binary.LittleEndian.AppendUint32(nil, uint32(offset))
	sheet = append(append(sheet, 0, 0, byte(len(name))), name...)
	out := append(head, biffRecBytes(recBOUNDSHEET, sheet)...)
	out = append(out, biffRecBytes(recEOF, nil)...)
	out = append(out, bof(0x10)...)
	out = append(out, biffCell(recLABEL, 0, 0, biffByteString("\xc7\xb0\xb8\xf1"))...) // 품목
	out = append(out, biffCell(recFORMULA, 0, 1, []byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0, 0, 0, 0, 0, 0})...)
	out = append(out, biffRecBytes(recSTRING, biffByteString("\xc7\xd5\xb0\xe8"))...) // 합계
	out = append(out, biffNUMBER(1, 0, 0, 42)...)
	return append(out, biffRecBytes(recEOF, nil)...)
}

func TestPAE_XLS_Excel95_Spec(t *testing.T) {
	for _, name := range []string{"Book", "BOOK", "WORKBOOK"} {
		w := cfb.NewWriter()
		if err := w.AddStream(name, biff5Stream()); err != nil {
			t.Fatal(err)
		}
		data, err := w.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if got := sheetText(t, data); !strings.HasPrefix(got, "매출|품목|합계|42") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestPAE_XLS_BareExcel3And4_Spec(t *testing.T) {
	for _, tt := range []struct {
		name         string
		bof, formula uint16
	}{{"Excel 3.0", recBOF3, recFORMULA3}, {"Excel 4.0", recBOF4, recFORMULA4}} {
		t.Run(tt.name, func(t *testing.T) {
			data := biffRecBytes(tt.bof, []byte{0, 0, 0x10, 0, 0, 0})
			data = append(data, biffCell(recLABEL, 0, 0, biffByteString("caf\xe9"))...)
			data = append(data, biffCell(tt.formula, 0, 1, []byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0, 0, 0, 0, 0, 0})...)
			data = append(data, biffRecBytes(recSTRING, biffByteString("sum"))...)
			data = append(data, biffRecBytes(recEOF, nil)...)
			if got := sheetText(t, data); !strings.HasPrefix(got, "Sheet1|café|sum") {
				t.Errorf("got %q", got)
			}
		})
	}
}

// Records cut short must give an error or nothing, never a crash.
func TestLegacyRecordsCutShort(t *testing.T) {
	whole := biff5Stream()
	for n := range whole {
		f := &File{stream: bytes.NewReader(whole[:n])}
		if f.compute() != nil {
			continue
		}
		for _, name := range f.SheetNames() {
			for range f.ReadRows(name) {
			}
		}
	}
	for _, v := range []biffVersion{biff3, biff4, biff5} {
		f := &File{version: v}
		for _, typ := range []uint16{recBOUNDSHEET, recLABEL, recRSTRING, recSTRING, recFORMAT, recFORMAT3, recXF3, recXF4, recNOTE} {
			for n := range 9 {
				f.normalize(biffRecord{recType: typ, data: bytes.Repeat([]byte{0xFF}, n)})
			}
		}
	}
}
