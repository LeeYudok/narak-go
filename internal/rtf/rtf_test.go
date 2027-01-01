package rtf

import (
	"strings"
	"testing"
)

func TestUNegativeCJK(t *testing.T) {
	// Negative \uN values encode the high half of the signed 16-bit range
	// (0x8000..0xFFFF). Each is followed by a \'3f (?) ANSI fallback that must
	// be dropped, not leaked into the output.
	got := extract(`\u-11312\'3f\u-15932\'3f\u-17955\'3f`)
	want := "폐쇄망\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFallbackHexNoLeak(t *testing.T) {
	// A \'b7 fallback is 4 bytes; only the middle dot may appear, not the
	// trailing '7'.
	got := extract(`\u183\'b7`)
	want := "·\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestBreaksAndCells(t *testing.T) {
	got := extract(`a\par b\cell c\row d`)
	want := "a\nb c\nd\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestHyperlink(t *testing.T) {
	got := extract(`{\field{\*\fldinst HYPERLINK "https://go.dev/" }{\fldrslt 링크}} x`)
	want := "링크 (https://go.dev/) x\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMetadataSkipped(t *testing.T) {
	in := `{\fonttbl{\f0 Times New Roman;}}{\colortbl;\red0\blue0;}` +
		`{\stylesheet{\s0 Normal;heading 1;}}` +
		`{\*\generator LibreOffice/26.2}{\info{}}` +
		`본문`
	got := extract(in)
	if got != "본문\n" {
		t.Fatalf("got %q want %q", got, "본문\n")
	}
}

func TestRawLineBreakIsIgnored(t *testing.T) {
	// The RTF specification has readers ignore CR and LF in the source. Writers
	// wrap lines anywhere, and a break must not split a word.
	got := extract("한글\n문서 \r\ntext")
	want := "한글문서 text\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestUCGreaterThanOne(t *testing.T) {
	// \uc3 means three ANSI fallback characters follow each \uN.
	got := extract(`\uc3 \u-11312\'3f\'3f\'3f`)
	want := "폐\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestCP949AndCP1252Decoding(t *testing.T) {
	got := extract(`{\rtf1\ansi\ansicpg949 \'c7\'d1\'b1\'db 테스트}`)
	if got != "한글 테스트\n" {
		t.Fatalf("cp949 got %q, want %q", got, "한글 테스트\n")
	}
	got1252 := extract(`{\rtf1\ansi\ansicpg1252 \'93Hello\'94\~world\_x}`)
	if got1252 != "“Hello” world-x\n" {
		t.Fatalf("cp1252 got %q", got1252)
	}
}

func TestRTFTableFootnotesHeaderFooterShape(t *testing.T) {
	src := `{\rtf1\ansi{\header 상단 머리말}{\footer 하단 꼬리말}` +
		`본문{\footnote 각주 설명}\par ` +
		`\trowd\intbl 항목\cell 값|1\cell\row ` +
		`\trowd\intbl A\cell 10\cell\row ` +
		`\pard {\shp{\*\shpinst{\shptxt 도형 글상자}}}}`
	got := extract(src)
	for _, want := range []string{
		"> 상단 머리말",
		"본문[^1]",
		`|항목|값\|1|`,
		"|---|---|",
		"|A|10|",
		"도형 글상자",
		"[^1]: 각주 설명",
		"> 하단 꼬리말",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPAE_RTF_IgnorableDestinationsAndComments_Spec(t *testing.T) {
	src := `{\rtf1\ansi{\*\pnseclvl1{\pntxta .}}{\*\pnseclvl5{\pntxtb (}{\pntxta )}}` +
		`Here is some {\*\atrfstart 304011693}text{\*\atrfend 304011693}` +
		`{\*\atnid MM}{\*\atnauthor Michael McCandless}{\*\annotation{\*\atndate 12345}comment}.}`
	got := extract(src)
	if got != "Here is some text.\n" {
		t.Fatalf("ignorable destination leaked: got %q, want %q", got, "Here is some text.\n")
	}
}
