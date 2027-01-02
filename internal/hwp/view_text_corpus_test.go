package hwp

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/xls/cfb"
)

func TestPAE_HWP_ViewTextCorpus_Spec(t *testing.T) {
	const body = "ViewText fixture"
	units := utf16.Encode([]rune(body))
	text := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(text[i*2:], unit)
	}
	para := make([]byte, 22)
	binary.LittleEndian.PutUint32(para, uint32(len(units)))
	section := append(testRecordBytes(TagParaHeader, 0, para), testRecordBytes(TagParaText, 1, text)...)
	compressed, err := compressRawDeflate(section)
	if err != nil {
		t.Fatal(err)
	}

	header := make([]byte, 256)
	copy(header, signature)
	binary.LittleEndian.PutUint32(header[32:], 0x05000500)
	binary.LittleEndian.PutUint32(header[36:], 0x5) // compressed and distributed
	w := cfb.NewWriter()
	if err := w.AddStream("FileHeader", header); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("ViewText/Section0", viewTextForTest(compressed, [16]byte{1, 2, 3})); err != nil {
		t.Fatal(err)
	}
	data, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(data)
	if err != nil || !doc.Header.Distribution() {
		t.Fatalf("parse generated distribution document = %v", err)
	}
	var result bytes.Buffer
	if err := Render(&result, doc); err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(filepath.Join("testdata", "view-text.want.md"))
	if err != nil {
		t.Fatal(err)
	}
	normalize := func(s string) string {
		return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	}
	if normalize(result.String()) != normalize(string(expected)) {
		t.Fatalf("ViewText Markdown = %q, want %q", result.String(), expected)
	}
	decoded, err := (Codec{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := docir.VerifyRoundTrip(Codec{}, decoded); err != nil {
		t.Fatal(err)
	}
}

func TestPAE_HWP_ViewText_MultiSectionTable_Spec(t *testing.T) {
	mkParaRec := func(body string, level uint16) []byte {
		units := utf16.Encode([]rune(body))
		text := make([]byte, len(units)*2)
		for i, unit := range units {
			binary.LittleEndian.PutUint16(text[i*2:], unit)
		}
		para := make([]byte, 22)
		binary.LittleEndian.PutUint32(para, uint32(len(units)))
		return append(testRecordBytes(TagParaHeader, level, para), testRecordBytes(TagParaText, level+1, text)...)
	}

	sec0, err := compressRawDeflate(append(mkParaRec("배포용 1구역 본문", 0), mkParaRec("배포용 세부 내용", 0)...))
	if err != nil {
		t.Fatal(err)
	}
	sec1, err := compressRawDeflate(mkParaRec("배포용 2구역 본문", 0))
	if err != nil {
		t.Fatal(err)
	}

	header := make([]byte, 256)
	copy(header, signature)
	binary.LittleEndian.PutUint32(header[32:], 0x05000500)
	binary.LittleEndian.PutUint32(header[36:], 0x5) // compressed + distribution
	w := cfb.NewWriter()
	if err := w.AddStream("FileHeader", header); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("ViewText/Section0", viewTextForTest(sec0, [16]byte{4, 5, 6})); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("ViewText/Section1", viewTextForTest(sec1, [16]byte{7, 8, 9})); err != nil {
		t.Fatal(err)
	}
	data, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	doc, err := Parse(data)
	if err != nil || !doc.Header.Distribution() || len(doc.Sections) != 2 {
		t.Fatalf("unexpected multi-section ViewText parse: err=%v sections=%d", err, len(doc.Sections))
	}
	var md bytes.Buffer
	if err := Render(&md, doc); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"배포용 1구역 본문", "배포용 세부 내용", "배포용 2구역 본문"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("multi-section ViewText missing %q:\n%s", want, md.String())
		}
	}
}
