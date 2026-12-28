package narakconvert

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, entries ...[2]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "a.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Documents of the same name in different folders must not overwrite each other.
func TestConvertZipSameNames(t *testing.T) {
	out := t.TempDir()
	res, err := ConvertZip(writeZip(t, [2]string{"a/r.txt", "first"}, [2]string{"b/r.txt", "second"}, [2]string{"c/r_2.txt", "third"}, [2]string{"d/R.txt", "fourth"}), out)
	if err != nil || len(res) != 4 {
		t.Fatalf("results = %v, err = %v", res, err)
	}
	for i, want := range []string{"first", "second", "third", "fourth"} {
		b, err := os.ReadFile(res[i].Output)
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s -> %s = %q (%v), want %q", res[i].Source, res[i].Output, b, err, want)
		}
	}
}

// One damaged entry is reported and the rest is still converted.
func TestConvertZipDamagedEntry(t *testing.T) {
	p := writeZip(t, [2]string{"bad.txt", strings.Repeat("damaged entry ", 40)}, [2]string{"good.txt", "fine"})
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(b, []byte("bad.txt")) + len("bad.txt")
	copy(b[i:], bytes.Repeat([]byte{0xff}, 8))
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ConvertZip(p, "")
	if err != nil || len(res) != 2 {
		t.Fatalf("results = %v, err = %v", res, err)
	}
	if res[0].Format != "error" || !strings.Contains(res[1].Markdown, "fine") {
		t.Errorf("results = %+v, %+v", res[0], res[1])
	}
}

func TestExtractZipEntryLimit(t *testing.T) {
	zr, err := zip.OpenReader(writeZip(t, [2]string{"a.txt", "12345"}))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	dst := filepath.Join(t.TempDir(), "a.txt")
	if err := extractZipEntry(zr.File[0], dst, 5); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	if err := extractZipEntry(zr.File[0], dst, 4); err == nil {
		t.Error("past the limit: no error")
	}
}
