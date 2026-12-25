package textenc

import (
	"encoding/hex"
	"testing"
)

// wantEUCKR holds EUC-KR byte sequences (hex) and their expected UTF-8 text.
// 가나다 → U+AC00 U+B098 U+B2E4
var wantEUCKR = []struct{ hex, want string }{
	{"B0A1B3AAB4D9", "가나다"},
	{"C7D1B1DB", "한글"},
}

func TestToUTF8EUCKR(t *testing.T) {
	for _, tc := range wantEUCKR {
		raw, err := hex.DecodeString(tc.hex)
		if err != nil {
			t.Fatalf("hex decode %s: %v", tc.hex, err)
		}
		got := string(ToUTF8(raw))
		if got != tc.want {
			t.Errorf("ToUTF8(%s) = %q, want %q", tc.hex, got, tc.want)
		}
	}
}

func TestToUTF8Passthrough(t *testing.T) {
	in := []byte("hello world")
	got := string(ToUTF8(in))
	if got != "hello world" {
		t.Errorf("passthrough = %q, want %q", got, "hello world")
	}
}

func TestToUTF8UTF16LE(t *testing.T) {
	// "가" U+AC00 encoded as UTF-16LE with BOM: FF FE 00 AC
	raw := []byte{0xFF, 0xFE, 0x00, 0xAC}
	got := string(ToUTF8(raw))
	if got != "가" {
		t.Errorf("toUTF8 utf16le = %q, want 가", got)
	}
}

func TestToUTF8UTF16BE(t *testing.T) {
	// "한" U+D55C encoded as UTF-16BE with BOM: FE FF D5 5C
	raw := []byte{0xFE, 0xFF, 0xD5, 0x5C}
	got := string(ToUTF8(raw))
	if got != "한" {
		t.Errorf("toUTF8 utf16be = %q, want 한", got)
	}
}

func TestDecodeEUCKRPair(t *testing.T) {
	cases := []struct {
		c0, c1 byte
		want   rune
		ok     bool
	}{
		{0xB0, 0xA1, '가', true},
		{0xC7, 0xD1, '한', true},
		{0xFD, 0xFE, '詰', true},
		{0xA1, 0xD8, '※', true},
		{0x41, 0x42, 0, false},
		{0xA2, 0xE8, 0, false},
	}
	for _, c := range cases {
		got, ok := DecodeEUCKRPair(c.c0, c.c1)
		if got != c.want || ok != c.ok {
			t.Errorf("DecodeEUCKRPair(%#x, %#x) = %q, %v; want %q, %v", c.c0, c.c1, got, ok, c.want, c.ok)
		}
	}
}
