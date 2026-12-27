package hwp

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestDecodeEqEditAndRender(t *testing.T) {
	u16 := utf16.Encode([]rune("{a + b} over {c}"))
	eqData := make([]byte, 6+len(u16)*2)
	binary.LittleEndian.PutUint16(eqData[4:6], uint16(len(u16)))
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(eqData[6+i*2:], v)
	}
	ctrl := &Record{
		Tag:      TagCtrlHeader,
		Data:     []byte{'d', 'e', 'q', 'e'},
		Children: []*Record{{Tag: TagEqEdit, Data: eqData}},
	}
	script, ok := DecodeEqEdit(ctrl)
	if !ok || script != "{a + b} over {c}" {
		t.Fatalf("DecodeEqEdit = (%q, %v)", script, ok)
	}
	if _, ok := DecodeEqEdit(&Record{Tag: TagCtrlHeader, Data: []byte{' ', 'l', 'b', 't'}}); ok {
		t.Fatal("non-eqed control must return false")
	}

	// 수식은 문장에서 놓인 자리에 나온다.
	p := &Paragraph{
		Text: "값은 이다.", Controls: []Control{{Code: CtrlObject, Pos: 3}},
		Record: &Record{Children: []*Record{ctrl}},
	}
	if got, want := (paraMarks{}).text(p), `값은 $\frac{a+b}{c}$이다.`; got != want {
		t.Fatalf("rendered eqed = %q, want %q", got, want)
	}
}
