package hwp

import (
	"encoding/binary"
	"testing"
)

// TestPAE_HWP_TextPos_Spec pins the mapping from raw PARA_TEXT offsets
// (what PARA_CHAR_SHAPE stores) to offsets in Paragraph.Text, which keeps one
// unit for tabs and line breaks and drops other controls.
func TestPAE_HWP_TextPos_Spec(t *testing.T) {
	tests := []struct {
		name  string
		ctrls []Control
		raw   int
		want  int
	}{
		{"no controls", nil, 5, 5},
		{"after extended table control", []Control{{Code: CtrlObject, Pos: 0}}, 8, 0},
		{"inside text after table", []Control{{Code: CtrlObject, Pos: 0}}, 11, 3},
		{"before control is unchanged", []Control{{Code: CtrlObject, Pos: 4}}, 3, 3},
		{"tab keeps one unit", []Control{{Code: CtrlTab, Pos: 2}}, 10, 3},
		{"line break keeps one unit", []Control{{Code: CtrlLineBreak, Pos: 2}}, 4, 4},
		{"two objects", []Control{{Code: CtrlObject, Pos: 0}, {Code: CtrlObject, Pos: 9}}, 17, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextPos(tc.ctrls, tc.raw); got != tc.want {
				t.Fatalf("TextPos(%v, %d) = %d, want %d", tc.ctrls, tc.raw, got, tc.want)
			}
		})
	}
}

// TestPAE_HWP_ParaShapeLayout_Spec pins the PARA_SHAPE fields the HWPX
// converter needs: margins, indent, spacing, the 5.0.2.5 line spacing at
// offset 50 and the bullet head.
func TestPAE_HWP_ParaShapeLayout_Spec(t *testing.T) {
	b := make([]byte, 54)
	attr1 := uint32(1<<2) | 3<<23 | 2<<25 // left, bullet head, level 2
	binary.LittleEndian.PutUint32(b[0:], attr1)
	put32 := func(off int, v int32) { binary.LittleEndian.PutUint32(b[off:], uint32(v)) }
	put32(4, 1000)
	put32(8, 200)
	put32(12, -1500)
	put32(16, 300)
	put32(20, 400)
	put32(24, 150)
	binary.LittleEndian.PutUint16(b[30:], 1)
	binary.LittleEndian.PutUint32(b[46:], 1) // fixed
	put32(50, 1800)

	ps, ok := DecodeParaShape(b)
	if !ok {
		t.Fatal("DecodeParaShape failed")
	}
	want := ParaShape{Align: "left", LineType: 1, LineSpacing: 1800, Left: 1000, Right: 200, Indent: -1500, Prev: 300, Next: 400, HeadType: 3, HeadLevel: 2, HeadID: 1}
	if ps != want {
		t.Fatalf("ParaShape = %+v, want %+v", ps, want)
	}

	bullet := make([]byte, 16)
	binary.LittleEndian.PutUint16(bullet[12:], '-')
	ch, ok := DecodeBullet(bullet)
	if !ok || ch != '-' {
		t.Fatalf("DecodeBullet = %q, %v", ch, ok)
	}
	ds := DocStyles{Bullets: []rune{'-', 0}}
	if c, ok := ds.BulletByID(1); !ok || c != '-' {
		t.Fatalf("BulletByID(1) = %q, %v", c, ok)
	}
	if _, ok := ds.BulletByID(2); ok {
		t.Fatal("BulletByID(2) must fail for an undecodable bullet")
	}
}
