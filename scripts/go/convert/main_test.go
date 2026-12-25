package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCountMD(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		md      int
		missing bool
	}{
		{name: "missing dir", missing: true},
		{name: "empty dir", files: map[string]string{}},
		{name: "mixed", files: map[string]string{
			"a.hwp.md":   "# a",
			"b.pdf.md":   "# b",
			"c.hwpx.er":  "old marker, ignored",
			"notes.txt":  "x",
			"d.md.bak":   "x",
			"sub/e.x.md": "nested files are not counted",
		}, md: 2},
		{name: "dir named like a markdown file is skipped", files: map[string]string{"dir.md/x": "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			if !tt.missing {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFiles(t, dir, tt.files)
			}
			if got := countMD(dir); got != tt.md {
				t.Errorf("countMD = %d, want %d", got, tt.md)
			}
		})
	}
}

func TestTail(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		// Short input is returned unchanged (trailing newline kept).
		{"a\nb\n", 3, "a\nb\n"},
		{"a\nb\nc\nd\n", 2, "c\nd"},
		{"", 1, ""},
	}
	for _, tt := range tests {
		if got := tail(tt.in, tt.n); got != tt.want {
			t.Errorf("tail(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
		}
	}
}

func TestSummarize(t *testing.T) {
	out := t.TempDir()
	writeFiles(t, out, map[string]string{"a.hwp.md": "# a", "b.pdf.md": "# b"})
	t.Run("no failures", func(t *testing.T) {
		var buf bytes.Buffer
		summarize(&buf, "samples", out, nil)
		want := "변환 결과: samples -> " + out + "\n" +
			"  .md 파일: 2, 실패: 0\n"
		if got := buf.String(); got != want {
			t.Errorf("output =\n%q\nwant\n%q", got, want)
		}
	})
	t.Run("failures listed", func(t *testing.T) {
		var buf bytes.Buffer
		summarize(&buf, "in", out, []string{"convert in/m.hwpx: bad zip", "convert in/z.pdf: encrypted"})
		want := "변환 결과: in -> " + out + "\n" +
			"  .md 파일: 2, 실패: 2\n" +
			"  - convert in/m.hwpx: bad zip\n" +
			"  - convert in/z.pdf: encrypted\n"
		if got := buf.String(); got != want {
			t.Errorf("output =\n%q\nwant\n%q", got, want)
		}
	})
}

// TestNKFailures pins how the script reads nk's failure report: the
// per-file list of a multi-file run, the single "nk:" line of a one-file
// run, and the output tail when nk failed some other way.
func TestNKFailures(t *testing.T) {
	exit1 := errors.New("exit status 1")
	tests := []struct {
		name   string
		output string
		err    error
		want   []string
	}{
		{name: "success", output: "", err: nil, want: nil},
		{name: "multi-file list", err: exit1,
			output: "nk: 2 of 3 files failed:\n  - convert a.hwp: corrupt\n  - convert b.hwp: corrupt\n",
			want:   []string{"convert a.hwp: corrupt", "convert b.hwp: corrupt"}},
		{name: "single file", err: exit1, output: "nk: convert a.hwp: corrupt\n",
			want: []string{"convert a.hwp: corrupt"}},
		{name: "windows line endings", err: exit1, output: "nk: 1 of 2 files failed:\r\n  - convert a.hwp: x\r\n",
			want: []string{"convert a.hwp: x"}},
		{name: "other output", err: exit1, output: "unexpected text\n", want: []string{"unexpected text"}},
		{name: "no output", err: exit1, output: "", want: []string{"exit status 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nkFailures(tt.output, tt.err)
			if !slices.Equal(got, tt.want) {
				t.Errorf("nkFailures = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExeName(t *testing.T) {
	for goos, want := range map[string]string{"windows": "nk.exe", "linux": "nk", "darwin": "nk"} {
		if got := exeName(goos); got != want {
			t.Errorf("exeName(%q) = %q, want %q", goos, got, want)
		}
	}
}

// TestExePathIsAbsolute pins the fix for exec.Command("narak.exe"): a bare
// name is not looked up in the current directory since Go 1.19, so the
// built binary must be run by absolute path.
func TestExePathIsAbsolute(t *testing.T) {
	for _, keep := range []bool{false, true} {
		p, err := exePath(keep)
		if err != nil {
			t.Fatal(err)
		}
		if !keep {
			defer os.RemoveAll(filepath.Dir(p))
		}
		if !filepath.IsAbs(p) {
			t.Errorf("exePath(%v) = %q, want an absolute path", keep, p)
		}
		if base := filepath.Base(p); base != exeName(runtime.GOOS) {
			t.Errorf("exePath(%v) base = %q, want %q", keep, base, exeName(runtime.GOOS))
		}
	}
}

func TestRunConvertsMarkdownInputFolder(t *testing.T) {
	t.Chdir(filepath.Join("..", "..", ".."))
	input := t.TempDir()
	output := t.TempDir()
	writeFiles(t, input, map[string]string{"report.txt": "Quarterly results\n"})
	if err := run(input, output, false); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(output, "report.txt.md"))
	if err != nil || !bytes.Contains(md, []byte("Quarterly results")) {
		t.Fatalf("output = %q, %v", md, err)
	}
}
