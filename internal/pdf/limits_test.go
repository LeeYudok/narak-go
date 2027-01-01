package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeFlateLimit(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	if _, err := w.Write(make([]byte, 1000)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if out, err := decodeFlate(z.Bytes(), Dict{}, 1000); err != nil || len(out) != 1000 {
		t.Errorf("at the limit: %d bytes, %v", len(out), err)
	}
	var le *StreamLimitError
	if _, err := decodeFlate(z.Bytes(), Dict{}, 999); !errors.As(err, &le) || le.Limit != 999 {
		t.Errorf("past the limit: err = %v", err)
	}
}

// Damaged DecodeParms must fail instead of panicking in make.
func TestPredictorRejectsHugeRows(t *testing.T) {
	for _, parms := range []Dict{
		{"Columns": numberObject(float64(1 << 50))},
		{"Columns": numberObject(float64(1 << 20)), "Colors": numberObject(float64(1 << 40))},
		{"BitsPerComponent": numberObject(float64(1 << 60))},
	} {
		if _, err := applyPredictor([]byte{0, 1, 2}, parms); err == nil {
			t.Errorf("%v: no error", parms)
		}
	}
}

// fixOffsets rewrites the xref table of an imagePDF whose objects have moved.
func fixOffsets(data []byte) []byte {
	xref := bytes.LastIndex(data, []byte("\nxref\n")) + 1
	out := append([]byte{}, data[:xref]...)
	n := bytes.Count(out, []byte(" 0 obj\n"))
	out = fmt.Appendf(out, "xref\n0 %d\n0000000000 65535 f \n", n+1)
	for i := 1; i <= n; i++ {
		out = fmt.Appendf(out, "%010d 00000 n \n", bytes.Index(data, fmt.Appendf(nil, "%d 0 obj\n", i)))
	}
	return fmt.Appendf(out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", n+1, xref)
}

// Text lost with an unreadable content stream is reported, not dropped quietly.
func TestPAE_PDF_UnreadableContentWarns_Spec(t *testing.T) {
	for _, tc := range []struct {
		contents string
		want     int
	}{{"/Contents 5 0 R", 1}, {"/Contents [5 0 R 5 0 R]", 2}, {"", 0}} {
		data := bytes.Replace(imagePDF("", "<< /Length 1 /Filter /FlateDecode >>"), []byte("/Contents 4 0 R"), []byte(tc.contents), 1)
		doc, err := Open(fixOffsets(data))
		if err != nil {
			t.Fatal(err)
		}
		var rep Report
		out := filepath.Join(t.TempDir(), "a.md")
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		err = writeMarkdown(f, doc, out, "a.pdf", true, &rep)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(strings.Join(rep.Warnings, "\n"), "page 1: content stream skipped"); got != tc.want {
			t.Errorf("%q: warnings = %q, want %d", tc.contents, rep.Warnings, tc.want)
		}
	}
}
