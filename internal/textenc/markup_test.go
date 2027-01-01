package textenc

import "testing"

func TestPAE_MarkupToUTF8_Spec(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"declared windows-1251", "<meta charset=windows-1251>\xcf\xf0\xe8", "<meta charset=windows-1251>При"},
		{"http-equiv", `<meta content="text/html; charset=ISO-8859-2">` + "\xb1", `<meta content="text/html; charset=ISO-8859-2">ą`},
		{"xml declaration", `<?xml encoding='shift_jis'?>` + "\x93\xfa", `<?xml encoding='shift_jis'?>日`},
		{"8859-6 that is windows-1256", "<meta charset=iso-8859-6>\xe1\x90", "<meta charset=iso-8859-6>لگ"},
		{"valid UTF-8 wins over the declaration", "<meta charset=windows-1251>한글", "<meta charset=windows-1251>한글"},
		{"Korean labelled UTF-8", "<meta charset=utf-8>\xc7\xd1\xb1\xdb", "<meta charset=utf-8>한글"},
		{"Korean without a label", "\xc7\xd1\xb1\xdb", "한글"},
		{"UTF-16", "\xff\xfe<\x00\x5c\xd5", "<한"},
		{"unknown label", "<meta charset=nonsense>\xc7\xd1", "<meta charset=nonsense>한"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(MarkupToUTF8([]byte(tt.in))); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPAE_SymbolRune_Spec(t *testing.T) {
	tests := map[rune]rune{
		'가': '가', 0xF0B7: '•', 0xF0A7: '▪', 0xF0D8: '➢', 0xF0FC: '✓', 0xF061: 'α',
		0xF0AE: '→', 0xF0E5: '∑', 0xF020: ' ', 0xF000: 0xFFFD, 0xE001: 0xFFFD, 0xF8FF: 0xFFFD, 0xF900: 0xF900,
	}
	for in, want := range tests {
		if got := SymbolRune(in); got != want {
			t.Errorf("SymbolRune(%U) = %U, want %U", in, got, want)
		}
	}
	if got := ReplaceSymbols("a\uf0b7b\ue001c"); got != "a•b\uFFFDc" {
		t.Errorf("ReplaceSymbols = %q", got)
	}
}
