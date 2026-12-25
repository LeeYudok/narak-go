package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMDToStructuredJSON(t *testing.T) {
	md := "# Main Report\n\nIntro line.\n\n## Table Section\n\n|A|B|\n|---|---|\n|1|2|\n\n<table>\n  <tr><th colspan=\"2\">Merged</th></tr>\n</table>\n"
	raw, err := mdToStructuredJSON("docs/report.hwp", md)
	if err != nil {
		t.Fatalf("mdToStructuredJSON: %v", err)
	}
	var doc structuredDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Source != "docs/report.hwp" || doc.Title != "Main Report" {
		t.Fatalf("unexpected meta: source=%q title=%q", doc.Source, doc.Title)
	}
	if len(doc.Sections) != 2 {
		t.Fatalf("sections = %d, want 2: %+v", len(doc.Sections), doc.Sections)
	}
	if !strings.Contains(doc.Sections[0].Content, "Intro line.") {
		t.Fatalf("section 0 content = %q", doc.Sections[0].Content)
	}
	if len(doc.Sections[1].Tables) != 2 {
		t.Fatalf("tables = %d, want 2: %+v", len(doc.Sections[1].Tables), doc.Sections[1].Tables)
	}
	if doc.Sections[1].Tables[0].Kind != "gfm" || doc.Sections[1].Tables[1].Kind != "html" {
		t.Fatalf("unexpected table kinds: %+v", doc.Sections[1].Tables)
	}
}
