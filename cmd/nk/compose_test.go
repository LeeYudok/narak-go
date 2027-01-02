package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeFixturesAndValidateJSON(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"official", "summary", "plan"} {
		t.Run(name, func(t *testing.T) {
			specPath := filepath.Join("testdata", "compose", name+".json")
			for _, ext := range []string{".hwpx", ".hwp"} {
				out := filepath.Join(dir, name+ext)
				if err := runCompose([]string{"-spec", specPath, "-o", out}); err != nil {
					t.Fatalf("runCompose(%s%s): %v", name, ext, err)
				}
				if err := runValidate([]string{out}); err != nil {
					t.Fatalf("runValidate(%s%s): %v", name, ext, err)
				}

				// Capture stdout for -json mode.
				orig := os.Stdout
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				os.Stdout = w
				verr := runValidate([]string{"-json", out})
				_ = w.Close()
				os.Stdout = orig
				var buf bytes.Buffer
				_, _ = io.Copy(&buf, r)
				_ = r.Close()
				if verr != nil {
					t.Fatalf("runValidate -json(%s%s): %v", name, ext, verr)
				}
				var parsed validateJSONReport
				if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
					t.Fatalf("invalid validate JSON: %v\n%s", err, buf.String())
				}
				if len(parsed.Files) != 1 {
					t.Fatalf("expected 1 file entry, got %d", len(parsed.Files))
				}
				entry := parsed.Files[0]
				if !entry.Structure.OK || entry.Structure.Sections == 0 {
					t.Errorf("structure check failed: %+v", entry.Structure)
				}
				if entry.PageReview.Status != "not_verified" || entry.PageReview.HancomCompat != "not_verified" {
					t.Errorf("page_review must stay separated and not_verified: %+v", entry.PageReview)
				}
			}
		})
	}
}

func TestComposeAndValidateErrors(t *testing.T) {
	dir := t.TempDir()
	badSpec := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badSpec, []byte(`{"preset":"summary","unknown_field":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCompose([]string{"-spec", badSpec, "-o", filepath.Join(dir, "out.hwpx")}); err == nil {
		t.Fatal("expected error for unknown JSON field")
	}
	if err := runCompose([]string{"-spec", badSpec, "-o", filepath.Join(dir, "out.docx")}); err == nil {
		t.Fatal("expected error for unsupported extension")
	}
	if err := runCompose([]string{}); err == nil {
		t.Fatal("expected error for missing flags")
	}

	invalidFile := filepath.Join(dir, "bad.hwpx")
	if err := os.WriteFile(invalidFile, []byte("invalid content"), 0o600); err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	verr := runValidate([]string{"-json", invalidFile})
	_ = w.Close()
	os.Stdout = orig
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	if verr == nil {
		t.Fatal("expected validate error for invalid file")
	}
	if !strings.Contains(buf.String(), `"ok": false`) || !strings.Contains(buf.String(), `"not_verified"`) {
		t.Errorf("unexpected JSON error output: %s", buf.String())
	}
}
