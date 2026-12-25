package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func TestPAE_PDF_ObjectStream(t *testing.T) {
	// Build a minimal PDF 1.5 with Catalog (1) and Pages (2) stored inside ObjStm (4),
	// Page (3) and Content (5) as normal indirect objects, and XRef stream (6).
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n")

	off3 := buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /Contents 5 0 R >>\nendobj\n")

	// ObjStm (4): header "1 0 2 29 " + obj 1 + obj 2
	obj1 := "<< /Type /Catalog /Pages 2 0 R >>"
	obj2 := "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"
	hdr := fmt.Sprintf("1 0 2 %d ", len(obj1)+1)
	stmData := hdr + obj1 + "\n" + obj2
	off4 := buf.Len()
	fmt.Fprintf(&buf, "4 0 obj\n<< /Type /ObjStm /N 2 /First %d /Length %d >>\nstream\n%s\nendstream\nendobj\n",
		len(hdr), len(stmData), stmData)

	content := "BT /F1 12 Tf (Hello ObjStm) Tj ET"
	off5 := buf.Len()
	fmt.Fprintf(&buf, "5 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content)

	// XRef stream (6) with /W [1 4 1], /Size 7
	off6 := buf.Len()
	var xref bytes.Buffer
	writeEntry := func(typ byte, f2 uint32, f3 byte) {
		xref.WriteByte(typ)
		_ = binary.Write(&xref, binary.BigEndian, f2)
		xref.WriteByte(f3)
	}
	writeEntry(0, 0, 255) // 0: free
	writeEntry(2, 4, 0)   // 1: in ObjStm 4, idx 0
	writeEntry(2, 4, 1)   // 2: in ObjStm 4, idx 1
	writeEntry(1, uint32(off3), 0)
	writeEntry(1, uint32(off4), 0)
	writeEntry(1, uint32(off5), 0)
	writeEntry(1, uint32(off6), 0)

	fmt.Fprintf(&buf, "6 0 obj\n<< /Type /XRef /Size 7 /W [1 4 1] /Root 1 0 R /Length %d >>\nstream\n", xref.Len())
	buf.Write(xref.Bytes())
	buf.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", off6)

	doc, err := Open(buf.Bytes())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	pages, err := doc.Pages()
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages = (%d, %v)", len(pages), err)
	}
	runs, err := doc.pageRuns(pages[0])
	if err != nil {
		t.Fatalf("pageRuns failed: %v", err)
	}
	var sb strings.Builder
	for _, r := range runs {
		sb.WriteString(r.Text)
	}
	if !strings.Contains(sb.String(), "Hello ObjStm") {
		t.Fatalf("expected Hello ObjStm in extracted text, got %q", sb.String())
	}
}

func TestPAE_PDF_SingleDecodeParmsPredictor12(t *testing.T) {
	// 2 rows of 4 bytes encoded with PNG Up (filter=2):
	// row 0: [2, 1, 2, 3, 4] -> [1, 2, 3, 4]
	// row 1: [2, 1, 1, 1, 1] -> [2, 3, 4, 5]
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write([]byte{2, 1, 2, 3, 4, 2, 1, 1, 1, 1})
	_ = zw.Close()

	dict := Dict{
		"Filter": Name("FlateDecode"),
		"DecodeParms": Dict{
			"Predictor": float64(12),
			"Columns":   float64(4),
		},
	}
	got, _, err := applyFilters(&Document{}, dict, zbuf.Bytes())
	if err != nil {
		t.Fatalf("applyFilters failed: %v", err)
	}
	want := []byte{1, 2, 3, 4, 2, 3, 4, 5}
	if !bytes.Equal(got, want) {
		t.Fatalf("applyFilters = %v, want %v", got, want)
	}
}

func TestPAE_PDF_FontAndCMapCache(t *testing.T) {
	d := &Document{cmaps: map[uint64]unicodeCMap{}}
	m := &contentMachine{d: d, page: Dict{}}
	f1 := m.loadFont("F1")
	f2 := m.loadFont("F1")
	if f1 != f2 {
		t.Fatalf("expected cached *fontInfo pointer on repeated loadFont")
	}
}

func TestDCTFilterPreservesJPEG(t *testing.T) {
	raw := []byte{0xff, 0xd8, 0xff, 0xd9}
	got, codec, err := applyFilters(&Document{}, Dict{"Filter": []interface{}{Name("DCTDecode")}}, raw)
	if err != nil || codec != "jpg" || !bytes.Equal(got, raw) {
		t.Fatalf("data=%x codec=%q err=%v", got, codec, err)
	}
}
