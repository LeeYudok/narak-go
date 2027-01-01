package textenc

import "testing"

func TestDecodeCodePage(t *testing.T) {
	for _, tc := range []struct {
		name string
		cp   int
		in   string
		want string
	}{
		{"western", 1252, "caf\xe9 \x93x\x94", "café “x”"},
		{"central european", 1250, "za\xbf\xf3\xb3\xe6", "zażółć"},
		{"cyrillic", 1251, "\xd3\xe2\xe0\xe6\xe0\xe5\xec\xfb\xe9", "Уважаемый"},
		{"arabic", 1256, "\xe6\xc3\xda\xd1\xc8", "وأعرب"},
		{"japanese", 932, "\x82\xb1\x82\xf1 \x83e\x83X\x83g \xb1", "こん テスト ｱ"},
		{"simplified chinese", 936, "\xd6\xd0\xb9\xfa", "中国"},
		{"traditional chinese", 950, "\xa4\xa4\xb0\xea", "中國"},
		{"korean", 949, "\xc7\xd1\xb1\xdb", "한글"},
		{"utf-8", 65001, "한\xff", "한\uFFFD"},
		{"unknown falls back to 1252", 1, "\xe9", "é"},
		{"broken pair keeps ascii", 932, "\x81\x7fA", "\uFFFD\x7fA"},
		{"cut pair", 936, "\xd6", "\uFFFD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecodeCodePage([]byte(tc.in), tc.cp); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Every name and charset must lead to a table.
func TestCodePageNamesHaveTables(t *testing.T) {
	for _, label := range []string{"UTF-8", " euc-kr", "Shift_JIS", "gb2312", "Big5", "iso-8859-1", "iso-8859-2",
		"iso-8859-5", "iso-8859-6", "iso-8859-7", "iso-8859-8", "iso-8859-9", "iso-8859-15", "koi8-r", "cp866", "macintosh", "tis-620",
		"windows-1250", "windows-1251", "windows-1253", "windows-1254", "windows-1255", "windows-1256", "windows-1257", "windows-1258"} {
		if cp, ok := CodePageForLabel(label); !ok || !Known(cp) {
			t.Errorf("label %q: code page %d, %v", label, cp, ok)
		}
	}
	for _, charset := range []int{0, 77, 128, 129, 130, 134, 136, 161, 162, 163, 177, 178, 186, 204, 222, 238} {
		if cp, ok := CodePageForCharset(charset); !ok || !Known(cp) {
			t.Errorf("charset %d: code page %d, %v", charset, cp, ok)
		}
	}
	if _, ok := CodePageForLabel("x-user-defined"); ok {
		t.Error("unknown label was accepted")
	}
	if _, ok := CodePageForCharset(2); ok {
		t.Error("the symbol charset has no code page")
	}
}
