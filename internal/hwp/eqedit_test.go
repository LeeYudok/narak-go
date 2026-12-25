package hwp

import (
	"bytes"
	"encoding/binary"
	"strings"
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

	var buf bytes.Buffer
	r := &mdRenderer{w: &buf}
	r.renderAnchoredControls(&Paragraph{Record: &Record{Children: []*Record{ctrl}}})
	if got := strings.TrimSpace(buf.String()); got != `$\frac{a+b}{c}$` {
		t.Fatalf("rendered eqed = %q, want %q", got, `$\frac{a+b}{c}$`)
	}
}
