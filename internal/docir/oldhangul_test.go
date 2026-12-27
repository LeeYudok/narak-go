package docir

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func codePoints(t *testing.T, field string) []rune {
	t.Helper()
	var out []rune
	for _, f := range strings.Fields(field) {
		n, err := strconv.ParseUint(strings.TrimPrefix(f, "U+"), 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rune(n))
	}
	return out
}

// 내장한 표는 KTUG 원본과 글자마다 같다.
func TestHanyangTableMatchesSource(t *testing.T) {
	src, err := os.ReadFile("testdata/hypua2jamocomposed.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := map[rune]string{}
	for line := range strings.SplitSeq(string(src), "\n") {
		line, _, _ = strings.Cut(line, "%")
		from, to, ok := strings.Cut(line, "=>")
		if ok {
			want[codePoints(t, from)[0]] = string(codePoints(t, to))
		}
	}
	if len(want) != 5661 {
		t.Fatalf("source has %d entries, want 5661", len(want))
	}
	for r := rune(0xE000); r <= 0xF8FF; r++ {
		if got := oldHangul(r); got != want[r] {
			t.Errorf("oldHangul(%U) = %+q, want %+q", r, got, want[r])
		}
	}
}

func TestReadableText(t *testing.T) {
	cases := []struct {
		name, in, want string
		dropped        int
	}{
		{"plain text", "나라 말", "나라 말", 0},
		{"symbols", "가\uf081\U000F03C5\U000F0854나", "가①□『나", 0},
		{"old Hangul", "나랏말\ue5bf미", "나랏말" + oldHangul(0xE5BF) + "미", 0},
		{"unknown glyphs", "가\ue000나\U000F0099", "가나", 2},
		{"symbol font next to modern Hangul", "가\uf0a7나", "가▪나", 0},
		{"unknown symbol font glyph", "가 \uf0fb 나", "가  나", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, dropped := ReadableText(tc.in)
			if got != tc.want || dropped != tc.dropped {
				t.Errorf("ReadableText = %+q, %d, want %+q, %d", got, dropped, tc.want, tc.dropped)
			}
		})
	}
}

// 기호 글꼴과 한양 PUA 는 같은 코드를 쓰지 않아 순서와 관계없이 갈린다.
func TestSymbolsAndOldHangulDoNotOverlap(t *testing.T) {
	for r := rune(0xE000); r <= 0xF8FF; r++ {
		if _, ok := SymbolRune(r); ok && oldHangul(r) != "" {
			t.Errorf("%U is both a symbol and old Hangul", r)
		}
	}
}

func TestUnreadableWarning(t *testing.T) {
	if got := UnreadableWarning("hwp", 0); got != "" {
		t.Errorf("no characters: %q", got)
	}
	if got := UnreadableWarning("hwp", 2); !strings.HasPrefix(got, "hwp: left out 2 ") {
		t.Errorf("two characters: %q", got)
	}
}
