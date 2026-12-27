package hwp3

import (
	"encoding/binary"
	"testing"
)

// outlineBlock builds the 개요 번호 data after its first code unit.
func outlineBlock(kind uint16, level byte, number, format uint16, before, after byte) []byte {
	b := make([]byte, outlineNumSize)
	binary.LittleEndian.PutUint16(b, kind)
	b[3] = level
	if level < outlineLevels {
		binary.LittleEndian.PutUint16(b[4+2*int(level):], number)
		binary.LittleEndian.PutUint16(b[18+2*int(level):], format)
		b[32+4*int(level)], b[34+4*int(level)] = before, after
	}
	return b
}

func TestPAE_HWP3_OutlineNumber_Spec(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"한글 음절", outlineBlock(1, 3, 2, 5, 0, '.'), "나. "},
		{"로마자", outlineBlock(1, 0, 4, 1, 0, '.'), "IV. "},
		{"괄호 숫자", outlineBlock(1, 2, 3, 0, '(', ')'), "(3) "},
		{"원 숫자", outlineBlock(1, 6, 1, 8, 0, 0), "① "},
		{"번호 없음", outlineBlock(0, 0, 1, 0, 0, '.'), ""},
		{"없는 단계", outlineBlock(1, 7, 0, 0, 0, 0), ""},
	}
	for _, tc := range cases {
		if got := outlineNumber(tc.data); got != tc.want {
			t.Errorf("%s: outlineNumber = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// 하이픈과 그림·표·수식 번호는 본문 글자이고, 쪽 번호는 아니다.
func TestPAE_HWP3_InlineNumbers_Spec(t *testing.T) {
	block := func(n int, first ...byte) []byte { return append(first, make([]byte, n-len(first))...) }
	cases := []struct {
		name string
		ch   uint16
		data []byte
		want string
	}{
		{"하이픈", chHyphen, block(4), "-"},
		{"제목 표시", chTitleMark, block(4), ""},
		{"표 번호", chAutoNumber, block(6, 4, 0, 12, 0), "12"},
		{"쪽 번호", chAutoNumber, block(6, 0, 0, 12, 0), ""},
		{"개요 번호", chOutlineNum, outlineBlock(1, 1, 2, 0, 0, ')'), "2) "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var runes []rune
			var controls []Control
			p := &parser{r: &reader{b: tc.data}}
			units, err := p.control(tc.ch, &runes, &controls, 0)
			if err != nil || string(runes) != tc.want || units != len(tc.data)/2 || p.r.off != len(tc.data) {
				t.Errorf("control = %q, %d units, %v, read %d", string(runes), units, err, p.r.off)
			}
			if _, err := (&parser{r: &reader{b: tc.data[:2]}}).control(tc.ch, &runes, &controls, 0); err == nil {
				t.Error("truncated control must fail")
			}
		})
	}
}
