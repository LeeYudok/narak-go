package markdown_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/hwp"
	"narak/internal/markdown"
)

// TestPAE_Markdown_TextUnderHWPNameWarns_Spec pins #26: a broken .hwp whose
// bytes are plain text converts as text, and that used to look like a clean
// success. The Report now names the content/extension mismatch.
func TestPAE_Markdown_TextUnderHWPNameWarns_Spec(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "broken.hwp")
	if err := os.WriteFile(src, []byte("not a real hwp"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := markdown.ConvertFileReport(src, dir)
	if err != nil {
		t.Fatalf("ConvertFileReport: %v", err)
	}
	if rep.Format != detect.FormatText || !rep.ExtMismatch {
		t.Fatalf("report = %+v, want text with ExtMismatch", rep)
	}
	want := []string{"detect: content is text, extension .hwp"}
	if strings.Join(rep.Warnings, "|") != strings.Join(want, "|") {
		t.Fatalf("warnings = %q, want %q", rep.Warnings, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "broken.hwp.md")); err != nil {
		t.Fatalf("output missing: %v", err)
	}
}

// TestConvertFileReport_Clean checks that a matching extension yields no
// warnings and that ConvertFile and ConvertFileReport agree.
func TestConvertFileReport_Clean(t *testing.T) {
	dir := t.TempDir()
	b, err := hwp.Codec{}.Encode(docir.FromMarkdown("본문 문단\n"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "ok.hwp")
	if err := os.WriteFile(src, b, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := markdown.ConvertFileReport(src, dir)
	if err != nil {
		t.Fatalf("ConvertFileReport: %v", err)
	}
	if rep.Format != detect.FormatHWP || rep.ExtMismatch || len(rep.Warnings) != 0 {
		t.Fatalf("report = %+v, want clean hwp", rep)
	}
	if err := markdown.ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
}

// TestConvertFileReport_ErrorKeepsFormat checks that a failed conversion
// still reports the detected format, so a log line can say what failed.
func TestConvertFileReport_ErrorKeepsFormat(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "cut.hwp")
	broken := append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 20)...)
	if err := os.WriteFile(src, broken, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := markdown.ConvertFileReport(src, dir)
	if err == nil {
		t.Fatal("want error for truncated HWP 3.0")
	}
	if rep.Format != detect.FormatHWP3 {
		t.Fatalf("format = %v, want hwp3", rep.Format)
	}
	if ferr := markdown.ConvertFile(src, dir); ferr == nil {
		t.Fatal("ConvertFile: want the same failure")
	}
}
