package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
)

func TestConvertFileEMLAndRenamed(t *testing.T) {
	dir := t.TempDir()
	raw := "From: sender@example.com\r\n" +
		"To: reader@example.org\r\n" +
		"Subject: Release Note\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: x-unknown\r\n" +
		"\r\n" +
		"EML router body text.\r\n"

	emlPath := filepath.Join(dir, "mail.eml")
	if err := os.WriteFile(emlPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if !Supported(emlPath) {
		t.Fatalf("Supported(%s) = false, want true", emlPath)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := ConvertFileReport(emlPath, outDir)
	if err != nil {
		t.Fatalf("ConvertFileReport(.eml) failed: %v", err)
	}
	if rep.Format != detect.FormatEML || rep.ExtMismatch {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(rep.Warnings) == 0 {
		t.Fatalf("expected warning propagation from eml package")
	}
	got, err := os.ReadFile(filepath.Join(outDir, "mail.eml.md"))
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !strings.Contains(string(got), "# Release Note") || !strings.Contains(string(got), "EML router body text.") {
		t.Fatalf("unexpected markdown output:\n%s", string(got))
	}

	// Renamed .txt containing RFC 5322 headers should still route as EML.
	txtPath := filepath.Join(dir, "renamed.txt")
	if err := os.WriteFile(txtPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	rep2, err := ConvertFileReport(txtPath, outDir)
	if err != nil {
		t.Fatalf("ConvertFileReport(renamed .txt) failed: %v", err)
	}
	if rep2.Format != detect.FormatEML || !rep2.ExtMismatch {
		t.Fatalf("unexpected report for renamed eml: %+v", rep2)
	}
}
