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
	perr := runPreview([]string{"-o", previewDir2, "-png", "-pdf", pdfPath, "-json", hwpxPath})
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
	if len(out.PNGFiles) < 2 {
		t.Fatalf("expected png_files in preview JSON, got %+v", out.PNGFiles)
	}
	if _, err := os.Stat(filepath.Join(previewDir2, "page-01.png")); err != nil {
		t.Fatalf("preview PNG missing: %v", err)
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

func TestAllFivePresetsStrictValidateAndPreview(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range []string{"official", "summary", "plan", "press", "minutes", "gaejosik", "briefing", "notice"} {
		t.Run(preset, func(t *testing.T) {
			specPath := filepath.Join("testdata", "compose", preset+".json")
			outPath := filepath.Join(dir, preset+".hwpx")
			prevDir := filepath.Join(dir, "prev-"+preset)
			pdfPath := filepath.Join(dir, preset+".pdf")
			if err := runCompose([]string{"-spec", specPath, "-o", outPath, "-preview", prevDir}); err != nil {
				t.Fatalf("compose %s: %v", preset, err)
			}
			if err := runValidate([]string{"-strict", outPath}); err != nil {
				t.Fatalf("validate -strict %s: %v", preset, err)
			}
			if err := runPreview([]string{"-o", prevDir, "-png", "-pdf", pdfPath, outPath}); err != nil {
				t.Fatalf("preview %s: %v", preset, err)
			}
			for _, f := range []string{filepath.Join(prevDir, "page-01.svg"), filepath.Join(prevDir, "page-01.png"), filepath.Join(prevDir, "index.html"), pdfPath} {
				info, err := os.Stat(f)
				if err != nil || info.Size() == 0 {
					t.Fatalf("expected non-empty output %s: err=%v", f, err)
				}
			}
		})
	}
}
