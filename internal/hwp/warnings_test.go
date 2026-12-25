package hwp

import (
	"bytes"
	"encoding/binary"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/xls/cfb"
)

// repackWithExtras re-writes the CFB file b with every stream it holds plus
// the extra streams, so a test can add entries the encoder never writes.
func repackWithExtras(t *testing.T, b []byte, extras map[string][]byte) []byte {
	t.Helper()
	r, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	w := cfb.NewWriter()
	err = r.Root.Walk(func(path string, e *cfb.Entry) error {
		if e.IsStorage() {
			return nil
		}
		data, berr := e.Bytes()
		if berr != nil {
			return berr
		}
		return w.AddStream(path, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(extras))
	for name := range extras {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := w.AddStream(name, extras[name]); err != nil {
			t.Fatal(err)
		}
	}
	out, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// breakStreamStart points the directory entry named name at a sector that
// does not exist, so opening that stream fails.
func breakStreamStart(t *testing.T, b []byte, name string) {
	t.Helper()
	var key bytes.Buffer
	for _, u := range utf16.Encode([]rune(name)) {
		key.WriteByte(byte(u))
		key.WriteByte(byte(u >> 8))
	}
	key.Write([]byte{0, 0})
	i := bytes.Index(b, key.Bytes())
	if i < 0 {
		t.Fatalf("directory entry %q not found", name)
	}
	const startSectorOffset = 116
	binary.LittleEndian.PutUint32(b[i+startSectorOffset:], 0xFFFFFFF0)
}

// TestPAE_HWP_SkippedStreamsWarn_Spec pins #26: Open used to drop an
// unreadable BinData stream (a missing picture), an empty one, and a section
// stream without a number without any trace. The document still opens and
// renders, and each skipped stream is named in Document.Warnings.
func TestPAE_HWP_SkippedStreamsWarn_Spec(t *testing.T) {
	src := &docir.Document{Sections: []docir.Section{{
		Name:   "section0",
		Blocks: []docir.Block{{Paragraph: &docir.Paragraph{Text: "본문 문단"}}},
	}}}
	enc, err := Codec{}.Encode(src)
	if err != nil {
		t.Fatal(err)
	}
	b := repackWithExtras(t, enc, map[string][]byte{
		"BodyText/SectionX":   []byte("unused"),
		"BinData/BIN0008.png": nil,
		"BinData/BIN0009.png": []byte("png-bytes"),
	})
	breakStreamStart(t, b, "BIN0009.png")

	doc, err := Parse(b)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var md strings.Builder
	if err := Render(&md, doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "본문 문단") {
		t.Fatalf("body lost:\n%s", md.String())
	}
	want := []string{
		"hwp: BinData/BIN0008.png: empty stream",
		"hwp: BinData/BIN0009.png: read: ",
		"hwp: BodyText/SectionX: section name has no number, skipped",
	}
	got := append([]string(nil), doc.Warnings...)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("warnings = %q, want %d", got, len(want))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("warning %d = %q, want prefix %q", i, got[i], want[i])
		}
	}
}

// TestHWPCleanFileHasNoWarnings checks that a well-formed file opens with no
// warnings, so warn status in nk logs means something was really skipped.
func TestHWPCleanFileHasNoWarnings(t *testing.T) {
	src := &docir.Document{Sections: []docir.Section{{
		Name:   "section0",
		Blocks: []docir.Block{{Paragraph: &docir.Paragraph{Text: "본문"}}},
	}}}
	enc, err := Codec{}.Encode(src)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(enc)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", doc.Warnings)
	}
}
