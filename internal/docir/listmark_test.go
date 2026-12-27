package docir

import "testing"

func TestFormatNumber(t *testing.T) {
	cases := []struct {
		format string
		n      int
		want   string
	}{
		{"digit", 12, "12"}, {"circled_digit", 3, "③"}, {"circled_digit", 21, "21"},
		{"roman_capital", 1994, "MCMXCIV"}, {"roman_capital", 4000, "4000"}, {"roman_small", 9, "ix"},
		{"latin_capital", 26, "Z"}, {"latin_small", 27, "27"},
		{"hangul_syllable", 1, "가"}, {"hangul_syllable", 14, "하"}, {"hangul_syllable", 15, "거"},
		{"hangul_syllable", 85, "85"}, {"hangul_jamo", 2, "ㄴ"},
		{"hangul_phonetic", 21, "이십일"}, {"hangul_phonetic", 110, "백십"}, {"ideograph", 10000, "10000"},
		{"decagon_circle", 10, "계"}, {"없는 모양", 7, "7"}, {"circled_digit", 0, "0"},
	}
	for _, tc := range cases {
		if got := FormatNumber(tc.format, tc.n); got != tc.want {
			t.Errorf("FormatNumber(%q, %d) = %q, want %q", tc.format, tc.n, got, tc.want)
		}
	}
}

// 아래 단계의 번호는 위 단계가 넘어가면 처음부터 다시 센다.
func TestPAE_ListCounter_Levels_Spec(t *testing.T) {
	c := NewListCounter(
		[]NumberingDef{
			{Levels: []NumberingLevel{{Start: 1, Format: "^1.", NumFormat: "digit"}, {Start: 1, Format: "^1.^2)", NumFormat: "hangul_syllable"}}},
			{Levels: []NumberingLevel{{Start: 5, Format: "제^1조", NumFormat: "digit"}}},
		},
		[]BulletDef{{Char: "○"}},
	)
	steps := []struct {
		headType          string
		id, level, option int
		want              string
	}{
		{"number", 1, 0, 0, "1."},
		{"number", 1, 1, 0, "1.가)"},
		{"number", 1, 1, 0, "1.나)"},
		{"bullet", 1, 0, 0, "○"},
		{"number", 2, 0, 0, "제5조"},
		{"number", 1, 0, 0, "2."},
		{"number", 1, 1, 0, "2.가)"},
		{"outline", 0, 0, 2, "제6조"}, // 구역의 개요 번호
		{"", 1, 0, 0, ""},
		{"number", 3, 0, 0, ""}, // 없는 정의
		{"number", 1, 9, 0, ""}, // 없는 단계
		{"bullet", 2, 0, 0, ""},
	}
	for i, s := range steps {
		if got := c.Marker(s.headType, s.id, s.level, s.option); got != s.want {
			t.Errorf("step %d: Marker = %q, want %q", i, got, s.want)
		}
	}
}

func TestReadableSymbols(t *testing.T) {
	if got, want := ReadableSymbols("가\uf081\U000F03C5\U000F0854나\ue000"), "가①□『나\ue000"; got != want {
		t.Errorf("ReadableSymbols = %q, want %q", got, want)
	}
}
