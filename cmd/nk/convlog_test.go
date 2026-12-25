package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// logLine is the union of the file and summary records, for decoding.
type logLine struct {
	Kind      string   `json:"kind"`
	TS        string   `json:"ts"`
	Path      string   `json:"path"`
	Rel       string   `json:"rel"`
	Format    string   `json:"format"`
	Status    string   `json:"status"`
	Error     string   `json:"error"`
	Warnings  []string `json:"warnings"`
	ElapsedMS *int64   `json:"elapsed_ms"`
	Out       string   `json:"out"`
	OutBytes  int64    `json:"out_bytes"`
	Total     int      `json:"total"`
	OK        int      `json:"ok"`
	Warn      int      `json:"warn"`
	Fail      int      `json:"fail"`
}

// readLog parses a JSONL convert log.
func readLog(t *testing.T, path string) []logLine {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []logLine
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		var r logLine
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("bad JSONL line %q: %v", l, err)
		}
		if _, err := time.ParseInLocation(tsLayout, r.TS, time.Local); err != nil {
			t.Fatalf("ts %q: %v", r.TS, err)
		}
		if r.ElapsedMS == nil {
			t.Fatalf("elapsed_ms missing: %q", l)
		}
		out = append(out, r)
	}
	return out
}

// writeLogFixtures writes a good text file, a text file named .hwp, and a
// truncated HWP 3.0 file into dir.
func writeLogFixtures(t *testing.T, dir string) {
	t.Helper()
	broken := append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 20)...)
	for name, body := range map[string][]byte{
		"ok.txt":     []byte("본문"),
		"broken.hwp": []byte("not a real hwp"),
		"cut.hwp":    broken,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPAE_NK_ConvertLog_Spec pins #24: -log writes one JSONL record per file
// with status ok, warn (converted with warnings) or fail, and a summary
// record last. The failure report and exit error are unchanged.
func TestPAE_NK_ConvertLog_Spec(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	writeLogFixtures(t, in)
	out := filepath.Join(dir, "out")
	logPath := filepath.Join(dir, "logs", "run.jsonl")
	err := runConvert([]string{"-o", out, "-log", logPath, in})
	if err == nil || !strings.HasPrefix(err.Error(), "1 of 3 files failed:") || !strings.Contains(err.Error(), "cut.hwp") {
		t.Fatalf("runConvert error = %v, want the #23 report naming cut.hwp", err)
	}
	recs := readLog(t, logPath)
	if len(recs) != 4 {
		t.Fatalf("records = %d, want 3 files + summary", len(recs))
	}
	sum := recs[len(recs)-1]
	if sum.Kind != "summary" || sum.Total != 3 || sum.OK != 1 || sum.Warn != 1 || sum.Fail != 1 {
		t.Fatalf("summary = %+v", sum)
	}
	files := recs[:3]
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	want := []struct{ rel, format, status string }{
		{"broken.hwp", "text", statusWarn},
		{"cut.hwp", "hwp3", statusFail},
		{"ok.txt", "text", statusOK},
	}
	for i, w := range want {
		r := files[i]
		if r.Kind != "file" || r.Rel != w.rel || r.Format != w.format || r.Status != w.status {
			t.Errorf("record %d = %+v, want %+v", i, r, w)
		}
		if r.Path != filepath.Join(in, w.rel) {
			t.Errorf("record %d path = %q", i, r.Path)
		}
	}
	if warn := files[0]; strings.Join(warn.Warnings, "|") != "detect: content is text, extension .hwp" ||
		warn.Out != filepath.Join(out, "broken.hwp.md") || warn.OutBytes == 0 || warn.Error != "" {
		t.Errorf("warn record = %+v", warn)
	}
	if fail := files[1]; fail.Error == "" || fail.Out != "" || fail.OutBytes != 0 {
		t.Errorf("fail record = %+v", fail)
	}
	if ok := files[2]; ok.Out != filepath.Join(out, "ok.txt.md") || ok.OutBytes == 0 || len(ok.Warnings) != 0 {
		t.Errorf("ok record = %+v", ok)
	}
}

// TestNKConvertLogArchiveMembers checks that each archive member gets its own
// record named "<archive>::<member>".
func TestNKConvertLogArchiveMembers(t *testing.T) {
	dir := t.TempDir()
	zpath := filepath.Join(dir, "bundle.zip")
	zf, err := os.Create(zpath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	for _, name := range []string{"a.txt", "b.txt"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("본문 " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "run.jsonl")
	if err := runConvert([]string{"-r", "-o", filepath.Join(dir, "out"), "-log", logPath, zpath}); err != nil {
		t.Fatalf("runConvert: %v", err)
	}
	recs := readLog(t, logPath)
	if len(recs) != 3 {
		t.Fatalf("records = %+v, want 2 members + summary", recs)
	}
	var rels []string
	for _, r := range recs[:2] {
		rels = append(rels, r.Rel)
		if !strings.HasPrefix(r.Path, zpath+"::") || r.Status != statusOK {
			t.Errorf("member record = %+v", r)
		}
	}
	sort.Strings(rels)
	if strings.Join(rels, ",") != "bundle.zip::a.txt,bundle.zip::b.txt" {
		t.Errorf("member rels = %v", rels)
	}
	if s := recs[2]; s.Kind != "summary" || s.Total != 2 || s.OK != 2 {
		t.Errorf("summary = %+v", s)
	}
}

// TestNKConvertLogSummaryOnly checks that a run with no convertible input
// still writes its summary.
func TestNKConvertLogSummaryOnly(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "run.jsonl")
	if err := runConvert([]string{"-log", logPath, empty}); err != nil {
		t.Fatal(err)
	}
	recs := readLog(t, logPath)
	if len(recs) != 1 || recs[0].Kind != "summary" || recs[0].Total != 0 {
		t.Fatalf("records = %+v", recs)
	}
}

// TestPAE_NK_VerboseLine_Spec pins #25: the -v line format for ok, warn,
// fail and the summary.
func TestPAE_NK_VerboseLine_Spec(t *testing.T) {
	var b strings.Builder
	s := humanSink{w: &b}
	const ts = "2026-12-06 14:03:11.204"
	recs := []fileRecord{
		{TS: ts, Rel: "a.hwp", Format: "hwp", Status: statusOK, ElapsedMS: 120, Out: "out/a.hwp.md"},
		{TS: ts, Rel: "b.hwp", Format: "text", Status: statusWarn, ElapsedMS: 1, Out: "out/b.hwp.md",
			Warnings: []string{"detect: content is text, extension .hwp", "pdf: x"}},
		{TS: ts, Rel: "c.hwp", Format: "hwp3", Status: statusFail, ElapsedMS: 0, Error: "convert c.hwp: boom"},
	}
	for _, r := range recs {
		if err := s.file(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.summary(summaryRecord{TS: ts, Total: 3, OK: 1, Warn: 1, Fail: 1, ElapsedMS: 121}); err != nil {
		t.Fatal(err)
	}
	want := ts + " ok   hwp   120ms a.hwp -> out/a.hwp.md\n" +
		ts + " warn text  1ms b.hwp -> out/b.hwp.md: detect: content is text, extension .hwp; pdf: x\n" +
		ts + " fail hwp3  0ms c.hwp: convert c.hwp: boom\n" +
		ts + " done total=3 ok=1 warn=1 fail=1 121ms\n"
	if b.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", b.String(), want)
	}
}

// TestNKVerboseAndLogTogether checks that -v and -log can be combined: both
// sinks get the same records from the one writer.
func TestNKVerboseAndLogTogether(t *testing.T) {
	dir := t.TempDir()
	writeLogFixtures(t, dir)
	var human strings.Builder
	logPath := filepath.Join(dir, "run.jsonl")
	lf, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	opts := convertOpts{outDir: filepath.Join(dir, "out"), format: "md", workers: 2,
		sinks: []recordSink{jsonlSink{w: lf}, humanSink{w: &human}}}
	if err := os.MkdirAll(opts.outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := convertTargets([]string{dir}, opts); err == nil {
		t.Fatal("want the cut.hwp failure")
	}
	if err := lf.Close(); err != nil {
		t.Fatal(err)
	}
	recs := readLog(t, logPath)
	lines := strings.Split(strings.TrimRight(human.String(), "\n"), "\n")
	if len(lines) != len(recs) || len(lines) != 4 {
		t.Fatalf("human lines %d, JSONL records %d, want 4:\n%s", len(lines), len(recs), human.String())
	}
	if !strings.Contains(lines[3], " done total=3 ok=1 warn=1 fail=1 ") {
		t.Fatalf("last human line = %q", lines[3])
	}
}
