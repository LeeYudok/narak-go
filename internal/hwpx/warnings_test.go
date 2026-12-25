package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"narak/internal/docir"
)

// rewriteZip copies the zip b, passing every entry body through edit.
func rewriteZip(t *testing.T, b []byte, edit func(name string, data []byte) []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := docir.AddZipEntry(zw, f.Name, f.Method, edit(f.Name, data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestPAE_HWPX_BadMarginWarns_Spec pins #26: a margin value that is not a
// number used to be skipped silently. Decode still succeeds with the same
// document, and DecodeWithWarnings names the part, attribute and value.
func TestPAE_HWPX_BadMarginWarns_Spec(t *testing.T) {
	src := &docir.Document{Sections: []docir.Section{{
		Name: "section0",
		PageDef: &docir.PageDef{
			Width: 59528, Height: 84188,
			MarginLeft: 7000, MarginRight: 8504, MarginTop: 5668, MarginBottom: 4252,
			HeaderMargin: 4252, FooterMargin: 4252,
		},
		Blocks: []docir.Block{{Paragraph: &docir.Paragraph{Text: "본문"}}},
	}}}
	enc, err := Codec{}.Encode(src)
	if err != nil {
		t.Fatal(err)
	}
	patched := 0
	b := rewriteZip(t, enc, func(name string, data []byte) []byte {
		if !isSectionEntry(name) {
			return data
		}
		out := bytes.Replace(data, []byte(`left="7000"`), []byte(`left="7mm"`), 1)
		if !bytes.Equal(out, data) {
			patched++
		}
		return out
	})
	if patched != 1 {
		t.Fatalf("fixture: patched %d section parts, want 1", patched)
	}

	doc, warnings, err := DecodeWithWarnings(b)
	if err != nil {
		t.Fatalf("DecodeWithWarnings: %v", err)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], `hwpx: Contents/section0.xml: margin left="7mm": `) {
		t.Fatalf("warnings = %q", warnings)
	}
	plain, err := Codec{}.Decode(b)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(doc.Sections) != 1 || len(plain.Sections) != 1 {
		t.Fatalf("sections: %d / %d", len(doc.Sections), len(plain.Sections))
	}
	if doc.Sections[0].PageDef == nil || plain.Sections[0].PageDef == nil ||
		*doc.Sections[0].PageDef != *plain.Sections[0].PageDef {
		t.Fatalf("Decode and DecodeWithWarnings disagree: %+v / %+v", doc.Sections[0].PageDef, plain.Sections[0].PageDef)
	}
	if got := doc.Sections[0].PageDef.MarginLeft; got != 0 {
		t.Fatalf("MarginLeft = %d, want 0 (skipped)", got)
	}

	if _, warnings, err := DecodeWithWarnings(enc); err != nil || len(warnings) != 0 {
		t.Fatalf("clean file: warnings %q, err %v", warnings, err)
	}
}
