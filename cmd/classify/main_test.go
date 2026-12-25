package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunClassifySuccessAndErrors(t *testing.T) {
	t.Run("classifies pdf and txt files into format folders", func(t *testing.T) {
		tmp := t.TempDir()
		inDir := filepath.Join(tmp, "in")
		outDir := filepath.Join(tmp, "out")
		if err := os.MkdirAll(inDir, 0o755); err != nil {
			t.Fatal(err)
		}
		pdfSrc := filepath.Join(inDir, "sample.pdf")
		if err := os.WriteFile(pdfSrc, []byte("%PDF-1.4\n%test\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		txtSrc := filepath.Join(inDir, "note.txt")
		if err := os.WriteFile(txtSrc, []byte("hello classify\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"-in", inDir, "-out", outDir, "-rules", filepath.Join(tmp, "missing-rules.json"), "-workers", "1"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want empty", stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "분류 완료: 2 파일 이동") {
			t.Errorf("stdout = %q, want 2 files moved", out)
		}
		if !strings.Contains(out, "sample.pdf") || !strings.Contains(out, "note.txt") {
			t.Errorf("stdout = %q, want both file names listed", out)
		}
		if _, err := os.Stat(filepath.Join(outDir, "_format", "F01_pdf", "sample.pdf")); err != nil {
			t.Errorf("classified pdf missing: %v", err)
		}
		if _, err := os.Stat(filepath.Join(outDir, "_format", "T01_txt", "note.txt")); err != nil {
			t.Errorf("classified txt missing: %v", err)
		}
		if _, err := os.Stat(pdfSrc); !os.IsNotExist(err) {
			t.Errorf("source pdf still exists after move: err=%v", err)
		}
	})

	t.Run("missing input directory returns exit 1", func(t *testing.T) {
		tmp := t.TempDir()
		var stdout, stderr bytes.Buffer
		code := run([]string{"-in", filepath.Join(tmp, "no-such-dir"), "-out", filepath.Join(tmp, "out"), "-workers", "1"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "분류 오류:") {
			t.Errorf("stderr = %q, want error prefix", stderr.String())
		}
	})

	t.Run("help and invalid flag exit codes", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-h"}, &stdout, &stderr); code != 0 {
			t.Errorf("-h exit code = %d, want 0", code)
		}
		stderr.Reset()
		if code := run([]string{"-unknown-flag"}, &stdout, &stderr); code != 2 {
			t.Errorf("invalid flag exit code = %d, want 2", code)
		}
	})
}
