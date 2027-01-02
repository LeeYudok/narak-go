package narakconvert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertToMarkdownEML(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.eml")
	raw := "From: alice@example.com\r\n" +
		"To: bob@example.org\r\n" +
		"Subject: MCP EML Test\r\n" +
		"\r\n" +
		"Converted via narakconvert.\r\n"
	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := ConvertToMarkdown(src, dir)
	if err != nil {
		t.Fatalf("ConvertToMarkdown(.eml) failed: %v", err)
	}
	for _, want := range []string{"# MCP EML Test", "alice@example.com", "Converted via narakconvert."} {
		if !strings.Contains(res.Markdown, want) {
			t.Errorf("missing %q in markdown:\n%s", want, res.Markdown)
		}
	}
	if res.Output == "" {
		t.Fatalf("expected Output path to be populated")
	}
}
