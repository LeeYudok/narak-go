package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"narak"
)

func TestPreviewComposeAndStrictValidate(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join("testdata", "compose", "plan.json")
	hwpxPath := filepath.Join(dir, "plan.hwpx")
	previewDir := filepath.Join(dir, "prev-compose")
	previewDir2 := filepath.Join(dir, "prev-cmd")
	pdfPath := filepath.Join(dir, "plan.pdf")

	if err := runCompose([]string{"-spec", specPath, "-o", hwpxPath, "-preview", previewDir}); err != nil {
		t.Fatalf("runCompose -preview: %v", err)
	}
	if _, err := os.Stat(filepath.Join(previewDir, "index.html")); err != nil {
		t.Fatalf("compose preview index.html missing: %v", err)
	}

	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	perr := runPreview([]string{"-o", previewDir2, "-pdf", pdfPath, "-json", hwpxPath})
	_ = w.Close()
	os.Stdout = orig
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	if perr != nil {
		t.Fatalf("runPreview: %v", perr)
	}
	var out previewJSONOutput
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid preview JSON: %v\n%s", err, buf.String())
	}
	if !out.Structure.OK || out.Layout.EstimatedPages < 2 || out.PageReview.Status != "not_verified" {
		t.Fatalf("unexpected preview output: %+v", out)
	}
	if _, err := os.Stat(pdfPath); err != nil {
		t.Fatalf("preview PDF missing: %v", err)
	}

	// Clean doc passes -strict.
	if err := runValidate([]string{"-strict", hwpxPath}); err != nil {
		t.Fatalf("runValidate -strict failed on clean plan: %v", err)
	}

	// Overflow table fails -strict.
	badDoc := &narak.Document{Sections: []narak.Section{{
		Name: "section0",
		Blocks: []narak.Block{{Table: &narak.Table{
			Rows: 1, Cols: 1,
			Cells: []narak.Cell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Width: 70000, Text: "wide"}},
		}}},
	}}}
	badPath := filepath.Join(dir, "overflow.hwpx")
	if err := narak.Write(badPath, badDoc); err != nil {
		t.Fatal(err)
	}
	if err := runValidate([]string{"-strict", badPath}); err == nil {
		t.Fatal("expected -strict to fail on overflowing table")
	}
}
