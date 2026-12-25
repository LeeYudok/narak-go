package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunVerifyHWP(t *testing.T) {
	tmp := t.TempDir()
	mdDir := filepath.Join(tmp, "md")
	haDir := filepath.Join(tmp, "hangle")
	if err := os.MkdirAll(filepath.Join(mdDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(haDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Matching OK case (.hwp.md -> base "good")
	if err := os.WriteFile(filepath.Join(mdDir, "good.hwp.md"), []byte("# 보고서\n| 항목 | 금액 |\n| 예산 | 100만원 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(haDir, "good.hangle.txt"), []byte("보고서 항목 금액 예산 100만원"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Matching FAIL case (missing token)
	if err := os.WriteFile(filepath.Join(mdDir, "nested", "partial.md"), []byte("일부 내용만 있음\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(haDir, "nested", "partial.hangle.txt"), []byte("일부 내용만 누락토큰"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. No matching .md file
	if err := os.WriteFile(filepath.Join(haDir, "orphan.hangle.txt"), []byte("고아 파일"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Ignored non-matching extensions
	if err := os.WriteFile(filepath.Join(mdDir, "ignore.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(haDir, "ignore.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("compares matched, failed, and missing files", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-md", mdDir, "-hangle", haDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{
			"=== verifyhwp: matched=2 OK=1 ===",
			"good",
			" OK",
			"partial",
			"FAIL(missing=1): [누락토큰]",
			"orphan",
			"NO-MATCH/MISSING-FILE",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("help and invalid flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-h"}, &stdout, &stderr); code != 0 {
			t.Errorf("-h exit code = %d, want 0", code)
		}
		stderr.Reset()
		if code := run([]string{"-bad"}, &stdout, &stderr); code != 2 {
			t.Errorf("bad flag exit code = %d, want 2", code)
		}
	})
}
