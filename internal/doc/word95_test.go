package doc

import (
	"encoding/binary"
	"strings"
	"testing"

	"narak/internal/xls/cfb"
)

type word95 struct {
	ident, lid, flags uint16
	text              string // stored bytes
	count             int    // characters in the body
	pieces            [][2]int
}

func (w word95) bytes(t *testing.T) []byte {
	t.Helper()
	const textAt = 0x200
	wd := make([]byte, textAt)
	put16 := func(off int, v uint16) { binary.LittleEndian.PutUint16(wd[off:], v) }
	put32 := func(off, v int) { binary.LittleEndian.PutUint32(wd[off:], uint32(v)) }
	put16(0, w.ident)
	put16(fib95Language, w.lid)
	put16(fib95Flags, w.flags)
	put32(fib95TextAt, textAt)
	put32(fib95TextAt+4, textAt+len(w.text))
	put32(fib95Counts, w.count)
	wd = append(wd, w.text...)
	if w.pieces != nil {
		var cps, pcds []byte
		cp := 0
		cps = binary.LittleEndian.AppendUint32(cps, 0)
		for _, p := range w.pieces { // offset and length in text
			cp += p[1]
			cps = binary.LittleEndian.AppendUint32(cps, uint32(cp))
			pcds = append(pcds, 0, 0)
			pcds = binary.LittleEndian.AppendUint32(pcds, uint32(textAt+p[0]))
			pcds = append(pcds, 0, 0)
		}
		clx := append([]byte{1, 2, 0, 9, 9, 2}, 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(clx[6:], uint32(len(cps)+len(pcds)))
		clx = append(append(clx, cps...), pcds...)
		put32(fib95Clx, len(wd))
		put32(fib95Clx+4, len(clx))
		wd = append(wd, clx...)
	}
	c := cfb.NewWriter()
	if err := c.AddStream("WordDocument", wd); err != nil {
		t.Fatal(err)
	}
	out, err := c.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPAE_DOC_Word95_Spec(t *testing.T) {
	tests := []struct {
		name string
		doc  word95
		want string
	}{
		{"Word 6, Korean", word95{ident: word6Ident, lid: 0x0412, text: "\xc7\xd1\xb1\xdb text\r", count: 10}, "한글 text"},
		{"Word 95, Russian", word95{ident: word95Ident, lid: 0x0419, text: "\xcf\xf0\xe8\r", count: 4}, "При"},
		{"two bytes per character", word95{ident: word6Ident, lid: 0x0409, flags: 0x1000, text: "A\x00\x00\xac\r\x00", count: 3}, "A가"},
		{"fast saved", word95{ident: word6Ident, lid: 0x0409, flags: 0x0004, text: "world\rHello ", count: 12,
			pieces: [][2]int{{6, 6}, {0, 6}}}, "Hello world"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractDocument(tt.doc.bytes(t))
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPAE_DOC_Fields_Spec(t *testing.T) {
	const begin, sep, end = "\x13", "\x14", "\x15"
	tests := []struct{ name, in, want string }{
		{"result replaces the instruction", "a " + begin + "AUTHOR " + sep + "Kim" + end + " b\r", "a Kim b"},
		{"field inside an instruction", begin + "IF " + begin + "PAGE" + sep + "3" + end + " = 3" + sep + "yes" + end + "\r", "yes"},
		{"field inside a result", begin + `HYPERLINK "https://x.test/a b"` + sep + "see " + begin + "PAGE" + sep + "3" + end + end + "\r", "[see 3](https://x.test/a%20b)"},
		{"button label", begin + "MACROBUTTON NoMacro Click here" + end + "\r", "Click here"},
		{"no-break hyphen", "a\x1eb\r", "a-b"},
		{"symbol bullet", "\uf0b7 item\r", "• item"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.TrimSpace(renderStructuredDocUnits(units(tt.in))); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
