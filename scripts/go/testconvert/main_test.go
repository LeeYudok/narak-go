package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	fasooBody = "<!-- FasooSecureContainer v1 -->\nencrypted payload\n"
	// brokenPDF sniffs as PDF but has no document structure, so conversion fails.
	brokenPDF = "%PDF-1.7\ntruncated\n"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestFormats(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"pdf,hwp,hwpx", []string{"pdf", "hwp", "hwpx"}},
		{" pdf , ,hwp ,", []string{"pdf", "hwp"}},
		{"", nil},
		{",,", nil},
	}
	for _, tt := range tests {
		if got := formats(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("formats(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestOutName(t *testing.T) {
	tests := []struct {
		full, suffix, want string
	}{
		{"samples/pdf/report.pdf", ".md", "report.pdf.md"},
		{"samples/hwp/a.b.hwp", ".er", "a.b.hwp.er"},
		{"noext", ".md", "noext.md"},
		{"dir/Upper.HWPX", ".md", "Upper.HWPX.md"},
	}
	for _, tt := range tests {
		if got := outName(filepath.FromSlash(tt.full), tt.suffix); got != tt.want {
			t.Errorf("outName(%q, %q) = %q, want %q", tt.full, tt.suffix, got, tt.want)
		}
	}
}

func TestDedup(t *testing.T) {
	tests := []struct {
		in, want []string
	}{
		{nil, nil},
		{[]string{"a", "b", "a", "c", "b"}, []string{"a", "b", "c"}},
		{[]string{"x", "x"}, []string{"x"}},
	}
	for _, tt := range tests {
		if got := dedup(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("dedup(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsFasoo(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"fasoo.hwp":  fasooBody,
		"drmone.hwp": "DRMONE header\n",
		"plain.txt":  "hello\n",
	})
	tests := []struct {
		name string
		want bool
	}{
		{"fasoo.hwp", true},
		{"drmone.hwp", true},
		{"plain.txt", false},
		{"missing.hwp", false},
	}
	for _, tt := range tests {
		if got := isFasoo(filepath.Join(dir, tt.name)); got != tt.want {
			t.Errorf("isFasoo(%s) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestRunFolder_MissingDir(t *testing.T) {
	var buf bytes.Buffer
	src := filepath.Join(t.TempDir(), "pdf")
	o := runFolder(&buf, src, t.TempDir(), "pdf")
	if o.total != 0 || o.ok != 0 || o.fail != 0 || o.skip != 0 || len(o.miss) != 0 {
		t.Errorf("out = %+v, want zero counts", o)
	}
	if want := "  (pdf 폴더 없음/부재: " + src + ")\n"; buf.String() != want {
		t.Errorf("output = %q, want %q", buf.String(), want)
	}
}

func TestRunFolder_ConvertsAndMarks(t *testing.T) {
	src := t.TempDir()
	sub := t.TempDir()
	writeFiles(t, src, map[string]string{
		"a.txt":        "hello\nworld\n",
		"broken.pdf":   brokenPDF,
		"locked.hwp":   fasooBody,
		"image.png":    "\x89PNG\r\n\x1a\n",
		"nested/b.txt": "directories are not walked\n",
	})
	// Leftovers from an earlier run must be replaced by this run's result.
	writeFiles(t, sub, map[string]string{
		"a.txt.er":      "old failure\n",
		"broken.pdf.md": "# stale success\n",
	})

	var buf bytes.Buffer
	o := runFolder(&buf, src, sub, "mix")
	if o.format != "mix" || o.total != 3 || o.ok != 1 || o.fail != 2 || o.skip != 1 {
		t.Fatalf("out = %+v, want total 3 ok 1 fail 2 skip 1", o)
	}
	if len(o.miss) != 0 {
		t.Errorf("miss = %v, want none", o.miss)
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected output %q", buf.String())
	}
	for _, name := range []string{"a.txt.md", "broken.pdf.er", "locked.hwp.er"} {
		if !exists(filepath.Join(sub, name)) {
			t.Errorf("missing marker %s", name)
		}
	}
	for _, name := range []string{"a.txt.er", "broken.pdf.md", "locked.hwp.md"} {
		if exists(filepath.Join(sub, name)) {
			t.Errorf("stale marker %s not removed", name)
		}
	}
	if len(o.msgs) != 2 || !strings.HasPrefix(o.msgs[0], "broken.pdf: ") || !strings.HasPrefix(o.msgs[1], "locked.hwp: FasooSecure DRM 래퍼(본문 아님) - ") {
		t.Errorf("msgs = %q, want sorted broken.pdf then the Fasoo-tagged locked.hwp", o.msgs)
	}
	b, err := os.ReadFile(filepath.Join(sub, "locked.hwp.er"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), strings.TrimPrefix(o.msgs[1], "locked.hwp: ")+"\n"; got != want {
		t.Errorf(".er body = %q, want %q", got, want)
	}
}

func TestRunFolder_ReportsMissingMarkers(t *testing.T) {
	src := t.TempDir()
	writeFiles(t, src, map[string]string{"a.txt": "hello\n"})
	// An output directory that cannot be read back (a file, not a dir) leaves
	// no markers, which must be reported as missing.
	sub := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(sub, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o := runFolder(&bytes.Buffer{}, src, sub, "txt")
	if want := []string{"txt: 마커 합계 0 < 지원 입력 1"}; !reflect.DeepEqual(o.miss, want) {
		t.Errorf("miss = %q, want %q", o.miss, want)
	}
}

func TestPrintOut(t *testing.T) {
	tests := []struct {
		name string
		o    out
		want string
	}{
		{"clean", out{format: "pdf", ok: 2, total: 2, skip: 1},
			"\n[pdf] 지원 입력 2 = 성공 2 + 실패 0 (건너뜀 1)\n"},
		{"failures and misses", out{format: "hwp", ok: 1, fail: 1, total: 2, miss: []string{"hwp: 마커 합계 1 < 지원 입력 2"}, msgs: []string{"x.hwp: bad"}},
			"\n[hwp] 지원 입력 2 = 성공 1 + 실패 1 (건너뜀 0)\n" +
				"  누락! hwp: 마커 합계 1 < 지원 입력 2\n" +
				"  실패 원인:\n" +
				"    - x.hwp: bad\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			printOut(&buf, tt.o)
			if buf.String() != tt.want {
				t.Errorf("output =\n%q\nwant\n%q", buf.String(), tt.want)
			}
		})
	}
}

func TestPrintGrand(t *testing.T) {
	tests := []struct {
		name string
		g    out
		want string
	}{
		{"no misses", out{ok: 3, fail: 1, total: 4},
			"\n========== 합계 ==========\n" +
				"전체 지원 입력 4 = 성공 3 + 실패 1\n" +
				"누락 없음 (마커 합계가 지원 입력과 일치)\n"},
		{"misses", out{ok: 1, total: 2, miss: []string{"pdf: m"}},
			"\n========== 합계 ==========\n" +
				"전체 지원 입력 2 = 성공 1 + 실패 0\n" +
				"누락: 1건\n" +
				"  - pdf: m\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			printGrand(&buf, tt.g)
			if buf.String() != tt.want {
				t.Errorf("output =\n%q\nwant\n%q", buf.String(), tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Run("all formats convert", func(t *testing.T) {
		root := t.TempDir()
		outDir := filepath.Join(t.TempDir(), "out")
		writeFiles(t, root, map[string]string{"txt/a.txt": "hello\n", "csv/b.csv": "a,b\n1,2\n"})
		var buf bytes.Buffer
		if !run(&buf, root, outDir, "txt, csv,missing") {
			t.Fatalf("run reported failure:\n%s", buf.String())
		}
		for _, p := range []string{"txt/a.txt.md", "csv/b.csv.md"} {
			if !exists(filepath.Join(outDir, filepath.FromSlash(p))) {
				t.Errorf("missing %s", p)
			}
		}
		if !exists(filepath.Join(outDir, "missing")) {
			t.Error("output subfolder is created even for a missing format folder")
		}
		got := buf.String()
		for _, want := range []string{
			"[txt] 지원 입력 1 = 성공 1 + 실패 0 (건너뜀 0)",
			"[csv] 지원 입력 1 = 성공 1 + 실패 0 (건너뜀 0)",
			"  (missing 폴더 없음/부재: " + filepath.Join(root, "missing") + ")",
			"전체 지원 입력 2 = 성공 2 + 실패 0",
			"누락 없음",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})
	t.Run("a failure fails the run", func(t *testing.T) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{"pdf/x.pdf": brokenPDF})
		var buf bytes.Buffer
		if run(&buf, root, t.TempDir(), "pdf") {
			t.Fatalf("run reported success:\n%s", buf.String())
		}
		if !strings.Contains(buf.String(), "전체 지원 입력 1 = 성공 0 + 실패 1") {
			t.Errorf("output:\n%s", buf.String())
		}
	})
}
