package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestZipBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": "<Types/>",
		"xl/workbook.xml":     "<workbook/>",
		"_rels/.rels":         "<Relationships/>",
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeGzipBytes(t *testing.T, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRunDetectZipListAndDeep(t *testing.T) {
	tmp := t.TempDir()
	zipBytes := makeTestZipBytes(t)
	if err := os.WriteFile(filepath.Join(tmp, "01_valid.xlsx"), zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Build separate fixtures to hit every deep() branch cleanly:
	// 02_gz_zip.xlsx: DRMONE prefix + gzipped zip at EOF
	var gzZip bytes.Buffer
	gzZip.WriteString("DRMONE-HEADER")
	gzZip.WriteByte(0)
	gzZip.Write(makeGzipBytes(t, zipBytes))
	if err := os.WriteFile(filepath.Join(tmp, "02_gz_zip.xlsx"), gzZip.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 03_gz_plain.xlsx: prefix + gzipped plain text at EOF
	var gzPlain bytes.Buffer
	gzPlain.WriteString("PLAIN-PREFIX")
	gzPlain.WriteByte(0)
	gzPlain.Write(makeGzipBytes(t, []byte("plain payload inside gzip")))
	if err := os.WriteFile(filepath.Join(tmp, "03_gz_plain.xlsx"), gzPlain.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 04_broken_strings.xlsx: invalid gzip header + >30 printable strings (len>=12)
	var broken bytes.Buffer
	broken.Write([]byte{0x1F, 0x8B, 0x08, 0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF})
	broken.WriteByte(0)
	for i := range 35 {
		fmt.Fprintf(&broken, "printable_marker_%02d_abcdef", i)
		broken.WriteByte(0)
	}
	if err := os.WriteFile(filepath.Join(tmp, "04_broken_strings.xlsx"), broken.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// Non-xlsx file and subdir should be ignored.
	if err := os.WriteFile(filepath.Join(tmp, "ignore.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "sub.xlsx"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("list mode summarizes xlsx files only", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{tmp}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "[00]") || !strings.Contains(out, "01_valid.xlsx") || !strings.Contains(out, "entries=3 ok=true") {
			t.Errorf("stdout missing valid xlsx summary: %q", out)
		}
		if !strings.Contains(out, "[01]") || !strings.Contains(out, "02_gz_zip.xlsx") || !strings.Contains(out, "DRMONE") || !strings.Contains(out, "ok=false") {
			t.Errorf("stdout missing gz_zip xlsx summary: %q", out)
		}
		if strings.Contains(out, "ignore.txt") || strings.Contains(out, "sub.xlsx") {
			t.Errorf("stdout should skip non-xlsx files and dirs: %q", out)
		}
	})

	t.Run("deep mode on valid zip", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{tmp, "0"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{"===== DEEP:", "PKLOC", "valid zip, 3 entries", "xl/workbook.xml", "no gzip stream"} {
			if !strings.Contains(out, want) {
				t.Errorf("deep valid output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("deep mode on gzipped zip and plain and broken gzip", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{tmp, "1"}, &stdout, &stderr); code != 0 {
			t.Fatalf("gz_zip exit code = %d, want 0", code)
		}
		for _, want := range []string{"DRMONE", "invalid zip:", "zip(3 entries)"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("gz_zip output missing %q:\n%s", want, stdout.String())
			}
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{tmp, "2"}, &stdout, &stderr); code != 0 {
			t.Fatalf("gz_plain exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout.String(), "-> plain") {
			t.Errorf("gz_plain output missing -> plain:\n%s", stdout.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{tmp, "3"}, &stdout, &stderr); code != 0 {
			t.Fatalf("broken exit code = %d, want 0", code)
		}
		for _, want := range []string{"decode failed:", "... (", "more)"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("broken output missing %q:\n%s", want, stdout.String())
			}
		}
	})

	t.Run("error cases", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run(nil, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage: detectzip") {
			t.Errorf("no args: code=%d stderr=%q", code, stderr.String())
		}
		stderr.Reset()
		if code := run([]string{filepath.Join(tmp, "missing")}, &stdout, &stderr); code != 1 {
			t.Errorf("missing dir: code=%d, want 1", code)
		}
		stderr.Reset()
		if code := run([]string{tmp, "9"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "out of range") {
			t.Errorf("oob index: code=%d stderr=%q", code, stderr.String())
		}
	})
}

func TestDetectZipHelpers(t *testing.T) {
	if got := entropy(nil); got != 0 {
		t.Errorf("entropy(nil) = %v, want 0", got)
	}
	if got := entropy([]byte("aaaa")); got != 0 {
		t.Errorf("entropy(constant) = %v, want 0", got)
	}
	if got := min([]int{1, 2, 3, 4, 5, 6}, 5); got != 5 {
		t.Errorf("min(6, 5) = %d, want 5", got)
	}
	if got := min([]int{1, 2}, 5); got != 2 {
		t.Errorf("min(2, 5) = %d, want 2", got)
	}
	var stdout, stderr bytes.Buffer
	summary(&stdout, &stderr, filepath.Join(t.TempDir(), "missing.xlsx"))
	if !strings.Contains(stderr.String(), "read ") {
		t.Errorf("summary missing file stderr = %q", stderr.String())
	}
	stderr.Reset()
	if ok := deep(&stdout, &stderr, filepath.Join(t.TempDir(), "missing.xlsx")); ok {
		t.Errorf("deep missing file returned true, want false")
	}
}
