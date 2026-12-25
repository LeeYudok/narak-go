package cfb

import (
	"bytes"
	"io"
	"testing"
)

func TestParseCLSIDRoundTrip(t *testing.T) {
	s := "00020820-0000-0000-C000-000000000046"
	c, err := ParseCLSID(s)
	if err != nil {
		t.Fatalf("ParseCLSID(%q): %v", s, err)
	}
	if got := c.String(); got != s {
		t.Errorf("CLSID roundtrip = %q, want %q", got, s)
	}
}

func TestParseCLSIDInvalid(t *testing.T) {
	if _, err := ParseCLSID("not-a-clsid"); err == nil {
		t.Error("expected error for invalid CLSID, got nil")
	}
}

func TestUpperCodeUnit(t *testing.T) {
	cases := []struct{ in, want uint16 }{
		{'a', 'A'},
		{'A', 'A'},
		{'z', 'Z'},
		{0xD800, 0xD800}, // surrogate code unit passes through
	}
	for _, c := range cases {
		if got := upperCodeUnit(c.in); got != c.want {
			t.Errorf("upperCodeUnit(%U) = %U, want %U", c.in, got, c.want)
		}
	}
}

func TestDivRoundUp(t *testing.T) {
	cases := []struct{ n, unit, want int }{
		{0, 512, 0},
		{1, 512, 1},
		{512, 512, 1},
		{513, 512, 2},
	}
	for _, c := range cases {
		if got := divRoundUp(c.n, c.unit); got != c.want {
			t.Errorf("divRoundUp(%d, %d) = %d, want %d", c.n, c.unit, got, c.want)
		}
	}
}

func TestCompareNames(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"Workbook", "workbook", 0}, // case-insensitive match
		{"A", "AA", -1},             // shorter name sorts first
		{"AA", "A", 1},
		{"workbook", "worksheet", -1}, // 'b' < 's'
	}
	for _, c := range cases {
		got := compareNames(c.a, c.b)
		if (got < 0) != (c.want < 0) || (got > 0) != (c.want > 0) {
			t.Errorf("compareNames(%q, %q) = %d, want sign %d", c.a, c.b, got, c.want)
		}
	}
}

func TestWriterReaderRoundTrip(t *testing.T) {
	w := NewWriter()
	miniData := []byte("hello mini stream")
	regularData := bytes.Repeat([]byte("ABCD"), 1500) // 6000 bytes >= 4096

	if err := w.AddStream("Mini", miniData); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("Regular", regularData); err != nil {
		t.Fatal(err)
	}
	if err := w.AddStream("Sub/Nested", []byte("nested body")); err != nil {
		t.Fatal(err)
	}

	raw, err := w.Bytes()
	if err != nil {
		t.Fatalf("Bytes failed: %v", err)
	}

	r, err := Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	readAll := func(e *Entry) []byte {
		t.Helper()
		rc, err := e.Open()
		if err != nil {
			t.Fatalf("Open entry %q: %v", e.Name, err)
		}
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("ReadAll %q: %v", e.Name, err)
		}
		return b
	}

	found := map[string][]byte{}
	for _, c := range r.Root.Children {
		if c.Name == "Sub" {
			for _, sc := range c.Children {
				found["Sub/"+sc.Name] = readAll(sc)
			}
			continue
		}
		found[c.Name] = readAll(c)
	}

	if !bytes.Equal(found["Mini"], miniData) {
		t.Errorf("Mini mismatch: got %q, want %q", found["Mini"], miniData)
	}
	if !bytes.Equal(found["Regular"], regularData) {
		t.Errorf("Regular length = %d, want %d", len(found["Regular"]), len(regularData))
	}
	if !bytes.Equal(found["Sub/Nested"], []byte("nested body")) {
		t.Errorf("Sub/Nested = %q, want %q", found["Sub/Nested"], "nested body")
	}
}

func TestOpenInvalidCFB(t *testing.T) {
	bad := []byte("not a cfb header")
	if _, err := Open(bytes.NewReader(bad), int64(len(bad))); err == nil {
		t.Error("expected error for invalid CFB header")
	}
}
