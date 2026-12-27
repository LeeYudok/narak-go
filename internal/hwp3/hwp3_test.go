package hwp3

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/hwp"
)

var fixtures = []string{"hwp3-empty-cell", "hwp3-table-cell-order"}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestPAE_HWP3_Read_Spec pins #16: HWP 3.0 documents decode to the IR with
// their Korean text, tables and cell spans (compared against the dump in
// testdata/<name>.txt), and the result survives the HWP 5.0 round trip.
func TestPAE_HWP3_Read_Spec(t *testing.T) {
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			doc, err := Decode(readFixture(t, name+".hwp"))
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			got := dumpIR(doc)
			if os.Getenv("HWP3_UPDATE_GOLDEN") != "" {
				if err := os.WriteFile(filepath.Join("testdata", name+".txt"), []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if want := string(readFixture(t, name+".txt")); got != want {
				t.Errorf("IR dump mismatch\n--- got\n%s\n--- want\n%s", got, want)
			}
			if err := docir.VerifyRoundTrip(hwp.Codec{}, doc); err != nil {
				t.Errorf("VerifyRoundTrip: %v", err)
			}
		})
	}
}

// dumpIR writes the IR as plain lines so the expected output is readable
// and reusable outside Go: "P <text>" per paragraph, "T <rows> <cols>" per
// table and "C <row> <col> <rowspan> <colspan> <text>" per cell, with
// newlines in text written as \n.
func dumpIR(doc *docir.Document) string {
	esc := func(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }
	var b strings.Builder
	for _, sec := range doc.Sections {
		fmt.Fprintf(&b, "S %s header=%q footer=%q pagenum=%v pagedef=%v\n", sec.Name, sec.Header, sec.Footer, sec.PageNum, sec.PageDef != nil)
		for _, blk := range sec.Blocks {
			switch {
			case blk.Paragraph != nil:
				fmt.Fprintf(&b, "P %s\n", esc(blk.Paragraph.Text))
			case blk.Table != nil:
				fmt.Fprintf(&b, "T %d %d\n", blk.Table.Rows, blk.Table.Cols)
				for _, c := range blk.Table.Cells {
					fmt.Fprintf(&b, "C %d %d %d %d %s\n", c.Row, c.Col, c.RowSpan, c.ColSpan, esc(c.Text))
				}
			}
		}
	}
	return b.String()
}

// TestPAE_HWP3_TableShape_Spec pins the grid rebuilt from cell geometry.
func TestPAE_HWP3_TableShape_Spec(t *testing.T) {
	doc, err := Decode(readFixture(t, "hwp3-empty-cell.hwp"))
	if err != nil {
		t.Fatal(err)
	}
	var tables []*docir.Table
	var paras []string
	for _, b := range doc.Sections[0].Blocks {
		if b.Table != nil {
			tables = append(tables, b.Table)
		}
		if b.Paragraph != nil {
			paras = append(paras, b.Paragraph.Text)
		}
	}
	if len(tables) != 2 {
		t.Fatalf("tables = %d, want 2", len(tables))
	}
	if paras[0] != "[별표 1]" || paras[2] != "○ 입장권(3종 : 일반, 청소년·군인, 어린이)" {
		t.Errorf("paragraphs = %q", paras[:3])
	}
	first := tables[0]
	if first.Rows != 2 || first.Cols != 4 || len(first.Cells) != 6 {
		t.Fatalf("table 1 = %dx%d with %d cells, want 2x4 with 6", first.Rows, first.Cols, len(first.Cells))
	}
	last := first.Cells[len(first.Cells)-1]
	if last.Row != 1 || last.Col != 1 || last.ColSpan != 3 || last.RowSpan != 1 {
		t.Errorf("merged cell = %+v, want (1,1) spanning 1x3", last)
	}
	if !strings.HasPrefix(first.Cells[1].Text, "NO.\n(보령시 마크)\n입   장   권(영수증)") {
		t.Errorf("cell (0,1) text = %q", first.Cells[1].Text)
	}
	if len(first.Cells[1].Paragraphs) != 9 {
		t.Errorf("cell (0,1) paragraphs = %d, want 9", len(first.Cells[1].Paragraphs))
	}
}

// TestPAE_HWP3_Encrypted_Spec pins that a password-protected HWP 3.0 file
// fails with KindEncrypted instead of decoding garbage.
func TestPAE_HWP3_Encrypted_Spec(t *testing.T) {
	b := append([]byte(nil), readFixture(t, "hwp3-empty-cell.hwp")...)
	b[signatureSize+96], b[signatureSize+97] = 0x1c, 0xfc
	_, err := Decode(b)
	if !errors.Is(err, &Error{Kind: KindEncrypted}) {
		t.Fatalf("Decode = %v, want KindEncrypted", err)
	}
}

func TestDecodeRejects(t *testing.T) {
	good := readFixture(t, "hwp3-empty-cell.hwp")
	cases := []struct {
		name string
		data []byte
		kind ErrorKind
	}{
		{"empty", nil, KindNotHWP3},
		{"hwp5 signature", []byte("HWP Document File\x00\x00\x00"), KindNotHWP3},
		{"header only", []byte(Signature), KindCorrupt},
		{"no body", good[:signatureSize+docInfoSize+10], KindCorrupt},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Decode(c.data)
			if !errors.Is(err, &Error{Kind: c.kind}) {
				t.Fatalf("Decode = %v, want kind %v", err, c.kind)
			}
		})
	}
}

// TestDecodeTruncated cuts the uncompressed body at every length: each cut
// must fail with a typed error, never panic.
func TestDecodeTruncated(t *testing.T) {
	good := readFixture(t, "hwp3-empty-cell.hwp")
	info, err := ReadDocInfo(good)
	if err != nil {
		t.Fatal(err)
	}
	bodyStart := signatureSize + docInfoSize + summarySize + int(info.InfoBlockLen)
	body, err := inflate(good[bodyStart:])
	if err != nil {
		t.Fatal(err)
	}
	full, _, err := parseBody(body)
	if err != nil || len(full) == 0 {
		t.Fatalf("parseBody = %d paragraphs, %v", len(full), err)
	}
	for n := 0; n < len(body); n += 7 {
		_, _, err := parseBody(body[:n])
		if err == nil {
			continue // the cut fell after the paragraph list
		}
		var e *Error
		if !errors.As(err, &e) || (e.Kind != KindCorrupt && e.Kind != KindLimit) {
			t.Fatalf("cut %d: error %v is not a KindCorrupt *Error", n, err)
		}
	}
}

func TestDecodeHChar(t *testing.T) {
	cases := []struct {
		ch   uint16
		want string
	}{
		{0x0041, "A"},
		{0x8861, "가"},
		{0xD3C5, "ᄒᆞᆫ"}, // 아래아 syllable as conjoining jamo
		{0x8441, "　"},
		{0x8442, "ㄱ"},
		{0x8461, "ㅏ"},
		{0xD041, "ㅎ"},
		{0xD968, "※"},
		{0xF9FE, "詰"},
		{0x4F5D, "債"},
		{0x4222, "權"},
		{0x3446, "→"},
		{0x3438, "※"},
		{0x341C, "【"},
		{0x2F67, "▸"},
		{0x37C1, "\U000F03F0"},
		{0x3013, "\U000F0806"},
		{0x3029, "\U000F0308"},
		{0x305F, "\U000F0849"},
		{0x3590, "Ⅰ"},
		{0x36E7, "①"},
		{0x2C21, "ⓐ"},
		{0x0085, ""}, // unmapped Hancom code is dropped
		{0x2059, ""},
		{0xDAA1, ""}, // KS jamo row is not used by Johab
	}
	for _, c := range cases {
		if got := string(appendHChar(nil, c.ch)); got != c.want {
			t.Errorf("hchar %#04x = %q, want %q", c.ch, got, c.want)
		}
	}
}

func TestBuildTable(t *testing.T) {
	// A 2x2 grid whose top row is one merged cell, with the right edge of
	// the bottom-left cell stopping a few units short of its neighbour.
	raw := []rawCell{
		{x0: 0, y0: 0, x1: 200, y1: 50},
		{x0: 0, y0: 50, x1: 96, y1: 100},
		{x0: 100, y0: 50, x1: 200, y1: 100},
	}
	got := buildTable(raw)
	if got.Rows != 2 || got.Cols != 2 || len(got.Cells) != 3 {
		t.Fatalf("table = %+v", got)
	}
	want := []Cell{
		{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2},
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1},
		{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1},
	}
	for i, w := range want {
		c := got.Cells[i]
		if c.Row != w.Row || c.Col != w.Col || c.RowSpan != w.RowSpan || c.ColSpan != w.ColSpan {
			t.Errorf("cell %d = %+v, want %+v", i, c, w)
		}
	}
	// A cell with no neighbour after it spans to the table edge.
	edge := buildTable([]rawCell{
		{x0: 0, y0: 0, x1: 100, y1: 50},
		{x0: 100, y0: 0, x1: 200, y1: 50},
		{x0: 0, y0: 50, x1: 100, y1: 100},
	})
	if c := edge.Cells[1]; c.Row != 0 || c.Col != 1 || c.RowSpan != 2 {
		t.Errorf("edge cell = %+v, want (0,1) spanning 2 rows", c)
	}
}

func TestResolveGrid(t *testing.T) {
	cells := []Cell{
		{Row: 0, Col: 0, RowSpan: 1, ColSpan: 3, Paragraphs: []Paragraph{{Text: "a"}}},
		{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1}, // origin already covered: dropped
		{Row: 1, Col: 1, RowSpan: 5, ColSpan: 1}, // clipped to the grid
	}
	got := resolveGrid(cells, 2, 3)
	want := []Cell{
		{Row: 0, Col: 0, RowSpan: 1, ColSpan: 3},
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1},
		{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1},
		{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("resolveGrid = %+v", got)
	}
	for i, w := range want {
		c := got[i]
		if c.Row != w.Row || c.Col != w.Col || c.RowSpan != w.RowSpan || c.ColSpan != w.ColSpan {
			t.Errorf("cell %d = %+v, want %+v", i, c, w)
		}
	}
	if len(got[0].Paragraphs) != 1 {
		t.Errorf("cell (0,0) lost its text: %+v", got[0])
	}
}

func TestNestingLimit(t *testing.T) {
	p := parser{r: &reader{}}
	_, err := p.paragraphList(maxDepth)
	if !errors.Is(err, &Error{Kind: KindLimit}) {
		t.Fatalf("paragraphList at max depth = %v, want KindLimit", err)
	}
}
