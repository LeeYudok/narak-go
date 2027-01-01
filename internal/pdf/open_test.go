package pdf

import (
	"bytes"
	"errors"
	"testing"
)

func TestPAE_PDF_BytesBeforeHeader_Spec(t *testing.T) {
	for _, prefix := range []string{"\xef\xbb\xbf", "junk\r\n"} {
		doc, err := Open(append([]byte(prefix), buildFormAndImagePDF()...))
		if err != nil {
			t.Fatalf("%q: %v", prefix, err)
		}
		if pages, err := doc.Pages(); err != nil || len(pages) != 1 {
			t.Errorf("%q: %d pages, %v", prefix, len(pages), err)
		}
	}
}

// Encrypted text read as it stands is garbage, so Open says why it stops.
func TestPAE_PDF_Encrypted_Spec(t *testing.T) {
	data := bytes.Replace(buildFormAndImagePDF(), []byte("/Root 1 0 R"), []byte("/Root 1 0 R /Encrypt 9 0 R"), 1)
	if _, err := Open(data); !errors.Is(err, ErrEncrypted) {
		t.Errorf("err = %v, want ErrEncrypted", err)
	}
}

// Hancom Office maps every glyph it cannot name to U+F000. The reader has to
// see that a character is missing there, and the page counts it as unread.
func TestPAE_PDF_UnnamedGlyphIsMarked_Spec(t *testing.T) {
	cm := parseToUnicode([]byte("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n2 beginbfchar\n<0001> <F000>\n<0002> <AC00>\nendbfchar"))
	for _, codes := range []codeKind{codeByCMap, codeTwoByte} {
		fi := newFontInfo()
		fi.composite, fi.codes, fi.toUnicode = true, codes, cm
		got := fi.glyphs([]byte{0, 1, 0, 2})
		if len(got) != 2 || got[0].text != "\uFFFD" || !got[0].unknown || got[1].text != "가" || got[1].unknown {
			t.Errorf("codes %v: glyphs = %+v", codes, got)
		}
	}
}
