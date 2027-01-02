package narak_test

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"testing"

	"narak"
)

func TestWritePreview(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "plan.hwpx")
	previewDir := filepath.Join(dir, "preview")
	spec := narak.ComposeSpec{
		Preset:  narak.PresetPlan,
		Title:   "미리보기 테스트 계획서",
		Org:     "테스트센터",
		Summary: "요약",
		Sections: []narak.ComposeSection{{
			Heading: "1장",
			Blocks:  []narak.ComposeBlock{{Kind: "paragraph", Text: "본문 **강조**"}},
		}},
	}
	if err := narak.WriteComposed(src, spec); err != nil {
		t.Fatal(err)
	}
	files, report, err := narak.WritePreview(previewDir, src)
	if err != nil {
		t.Fatalf("WritePreview: %v", err)
	}
	if report.EstimatedPages < 2 || len(files) != report.EstimatedPages+1 {
		t.Fatalf("unexpected preview output: pages=%d files=%v", report.EstimatedPages, files)
	}
	for _, f := range files[:len(files)-1] {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(bytes.NewReader(raw))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("SVG %s invalid XML: %v", f, err)
			}
		}
	}
}
