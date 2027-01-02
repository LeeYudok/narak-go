package narak_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

func TestEMLPublicAPIAndConvertToHWPX(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "notice.eml")
	raw := "From: sender@example.com\r\n" +
		"To: reader@example.org\r\n" +
		"Subject: Public API Notice\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Important email body for HWPX conversion.\r\n"
	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	md, err := narak.ToMarkdown(src)
	if err != nil {
		t.Fatalf("ToMarkdown failed: %v", err)
	}
	if !strings.Contains(md, "Public API Notice") || !strings.Contains(md, "Important email body") {
		t.Fatalf("unexpected ToMarkdown output:\n%s", md)
	}

	doc, err := narak.Read(src)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if doc.Title != "Public API Notice" {
		t.Fatalf("unexpected IR title: %q", doc.Title)
	}

	hwpxOut := filepath.Join(dir, "notice.hwpx")
	if err := narak.Convert(src, hwpxOut); err != nil {
		t.Fatalf("Convert(eml -> hwpx) failed: %v", err)
	}
	roundMD, err := narak.ToMarkdown(hwpxOut)
	if err != nil {
		t.Fatalf("ToMarkdown(hwpxOut) failed: %v", err)
	}
	if !strings.Contains(roundMD, "Public API Notice") || !strings.Contains(roundMD, "Important email body") {
		t.Fatalf("converted HWPX lost email content:\n%s", roundMD)
	}
}
