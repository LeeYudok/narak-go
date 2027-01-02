package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

func TestEditHWPAndHWPX(t *testing.T) {
	for _, ext := range []string{".hwp", ".hwpx"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source"+ext)
			target := filepath.Join(dir, "target"+ext)
			spec := filepath.Join(dir, "fields.json")
			if err := narak.WriteMarkdown(source, "기존 문구\n\n| 항목 | 값 |\n| --- | --- |\n| 부서 | {{부서}} |\n"); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(spec, []byte(`{"replace":{"기존 문구":"수정 문구"},"fields":{"부서":"연구 & 개발"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runEdit([]string{"-map", spec, "-o", source, source}); err == nil {
				t.Fatal("editing the input path succeeded")
			}
			if err := runEdit([]string{"-map", spec, "-o", target, source}); err != nil {
				t.Fatal(err)
			}
			if err := runValidate([]string{target}); err != nil {
				t.Fatal(err)
			}
			md, err := narak.ToMarkdown(target)
			if err != nil || !strings.Contains(md, "수정 문구") || !strings.Contains(md, "연구 & 개발") {
				t.Fatalf("edited text = %q, err = %v", md, err)
			}
			original, err := os.ReadFile(source)
			if err != nil || !bytes.Equal(original, before) {
				t.Fatal("source was overwritten")
			}
			after, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(spec, []byte(`{"replace":{"없는 문구":"교체"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runEdit([]string{"-map", spec, "-o", target, source}); err == nil {
				t.Fatal("edit accepted an unmatched replacement")
			}
			retry, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(retry, after) {
				t.Fatal("failed edit changed existing output")
			}
		})
	}
}
