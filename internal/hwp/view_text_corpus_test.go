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
