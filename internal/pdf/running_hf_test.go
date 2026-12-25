package pdf

import (
	"strings"
	"testing"
)

func TestStripRunningHeadersFooters(t *testing.T) {
	// Fewer than 3 pages must stay untouched.
	short := []string{"Header\nBody 1\nPage 1", "Header\nBody 2\nPage 2"}
	gotShort := stripRunningHeadersFooters(short)
	if gotShort[0] != short[0] || gotShort[1] != short[1] {
		t.Fatalf("short docs must not be stripped: %+v", gotShort)
	}

	pages := []string{
		"ACME Confidential\n\nFirst body paragraph.\n\nPage 1 of 4",
		"ACME Confidential\n\nSecond body paragraph.\n\nPage 2 of 4",
		"ACME Confidential\n\nThird body paragraph.\n\nPage 3 of 4",
		"# Appendix Heading\n\nFourth body paragraph.\n\nPage 4 of 4",
	}
	got := stripRunningHeadersFooters(pages)
	for i := range 3 {
		if strings.Contains(got[i], "ACME Confidential") {
			t.Errorf("page %d still has running header: %q", i+1, got[i])
		}
		if strings.Contains(got[i], "Page ") {
			t.Errorf("page %d still has running footer: %q", i+1, got[i])
		}
	}
	if !strings.Contains(got[3], "# Appendix Heading") {
		t.Errorf("heading must not be stripped: %q", got[3])
	}
	if !strings.Contains(got[0], "First body paragraph.") {
		t.Errorf("body dropped on page 1: %q", got[0])
	}
}
