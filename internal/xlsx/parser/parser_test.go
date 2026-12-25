package parser

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestCellToCol(t *testing.T) {
	cases := []struct {
		ref  string
		want int
	}{
		{`A1`, 1}, {`Z1`, 26}, {`AA1`, 27}, {`AZ1`, 52}, {`B2`, 2}, {`c3`, 0}, {``, 0},
	}
	for _, c := range cases {
		if got := cellToCol(c.ref); got != c.want {
			t.Errorf(`cellToCol(%q) = %d, want %d`, c.ref, got, c.want)
		}
	}
}
func TestAtoi(t *testing.T) {
	cases := []struct {
		s    string
		want int
	}{
		{`42`, 42}, {`0`, 0}, {`007`, 7}, {`abc`, -1}, {`-3`, -1}, {``, -1}, {`12x`, -1},
	}
	for _, c := range cases {
		if got := atoi(c.s); got != c.want {
			t.Errorf(`atoi(%q) = %d, want %d`, c.s, got, c.want)
		}
	}
}
func TestSiText(t *testing.T) {
	xmlIn := `<si><t>hello</t></si>`
	dec := xml.NewDecoder(strings.NewReader(xmlIn))
	if got := siText(dec); got != `hello` {
		t.Errorf(`siText plain = %q, want hello`, got)
	}
	xmlRich := `<si><r><t>a</t></r><r><t>b</t></r></si>`
	decR := xml.NewDecoder(strings.NewReader(xmlRich))
	if got := siText(decR); got != `ab` {
		t.Errorf(`siText rich = %q, want ab`, got)
	}
}
