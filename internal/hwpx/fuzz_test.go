package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

const sectionSeed = `<sec><p><run><t>본문</t></run></p></sec>`

func FuzzDecode(f *testing.F) {
	good := sectionFixture(f, []byte(sectionSeed))
	f.Add(good)
	f.Add(good[:len(good)/2])
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip("small-container fuzz corpus")
		}
		doc, _, err := DecodeWithWarnings(data)
		if err == nil && doc == nil {
			t.Fatal("decode returned neither document nor error")
		}
	})
}

func FuzzDecodeSection(f *testing.F) {
	f.Add([]byte(sectionSeed))
	f.Add([]byte("<sec><p>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip("small-section fuzz corpus")
		}
		// A valid container lets mutations reach the section parser without
		// requiring the fuzzer to repair the ZIP checksum.
		doc, _, err := DecodeWithWarnings(sectionFixture(t, data))
		if err == nil && doc == nil {
			t.Fatal("decode returned neither document nor error")
		}
	})
}

func TestPAE_HWPX_DefensiveErrors_Spec(t *testing.T) {
	good := sectionFixture(t, []byte(sectionSeed))
	t.Run("truncated ZIP", func(t *testing.T) {
		doc, _, err := DecodeWithWarnings(good[:len(good)/2])
		if doc != nil || !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("DecodeWithWarnings = document %t, %v; want zip.ErrFormat", doc != nil, err)
		}
	})
	for _, input := range []struct{ name, xml string }{
		{"malformed paragraph", "<sec><p></sec>"},
		{"malformed page definition", "<sec><pagePr></sec>"},
		{"malformed after complete paragraph", sectionSeed + "</extra>"},
	} {
		t.Run(input.name, func(t *testing.T) {
			data := sectionFixture(t, []byte(input.xml))
			doc, _, err := DecodeWithWarnings(data)
			var syntaxErr *xml.SyntaxError
			if doc != nil || !errors.As(err, &syntaxErr) {
				t.Fatalf("DecodeWithWarnings = document %t, %v; want XML syntax error", doc != nil, err)
			}
			path := filepath.Join(t.TempDir(), "malformed.hwpx")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := ParseBlocks(path); !errors.As(err, &syntaxErr) {
				t.Fatalf("ParseBlocks = %v, want XML syntax error", err)
			}
			if _, err := ParseFile(path); !errors.As(err, &syntaxErr) {
				t.Fatalf("ParseFile = %v, want XML syntax error", err)
			}
		})
	}
}

func sectionFixture(t testing.TB, section []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := docir.AddZipEntry(w, "Contents/section0.xml", zip.Store, section); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
