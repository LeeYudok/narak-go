package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func initTestRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.name", "Tester")
	runGit(t, repo, "config", "user.email", "tester@example.com")

	outDir := filepath.Join(repo, "output-md")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "a.md"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "b.md"), []byte("old1\nold2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "keep.md"), []byte("same content line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "init")
	return repo
}

func TestRunDiffReportEndToEnd(t *testing.T) {
	repo := initTestRepo(t)
	t.Chdir(repo)

	t.Run("no changes writes empty report", func(t *testing.T) {
		reportPath := filepath.Join(repo, "reports", "empty.md")
		var stderr bytes.Buffer
		code := runCLI([]string{"-out", "output-md", "-report", reportPath, "-base", "HEAD"}, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		b, err := os.ReadFile(reportPath)
		if err != nil {
			t.Fatal(err)
		}
		got := string(b)
		if !strings.Contains(got, "변경 파일: **0**") || !strings.Contains(got, "변경 사항 없음.") {
			t.Errorf("unexpected empty report:\n%s", got)
		}
	})

	t.Run("modified, deleted, added files appear in default report", func(t *testing.T) {
		// Modify a.md, delete b.md, add c.md (staged so git diff HEAD sees A).
		if err := os.WriteFile(filepath.Join(repo, "output-md", "a.md"), []byte("line1\nchanged\nextra\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(repo, "output-md", "b.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "output-md", "c.md"), []byte("brand new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, "add", "output-md/c.md")

		var stderr bytes.Buffer
		code := runCLI([]string{"-out", "output-md", "-base", "HEAD"}, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		defaultReport := filepath.Join(repo, "output-md", "_diff-report.md")
		b, err := os.ReadFile(defaultReport)
		if err != nil {
			t.Fatal(err)
		}
		got := string(b)
		for _, want := range []string{
			"# narak 변환 전·후 비교 리포트",
			"변경 파일: **3**",
			"| A | `output-md/c.md` | 1 | 0 |",
			"| D | `output-md/b.md` | 0 | 2 |",
			"| M | `output-md/a.md` | 2 | 1 |",
			"삽입 **3**, 삭제 **3**",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("report missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("invalid base rev returns exit 1", func(t *testing.T) {
		var stderr bytes.Buffer
		code := runCLI([]string{"-out", "output-md", "-base", "no-such-rev-xyz"}, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "diff-report:") {
			t.Errorf("invalid base: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("non-git directory returns exit 1", func(t *testing.T) {
		nonGit := t.TempDir()
		var stderr bytes.Buffer
		code := runCLI([]string{"-out", nonGit}, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "저장소 확인 실패") {
			t.Errorf("non-git dir: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("help and invalid flag", func(t *testing.T) {
		var stderr bytes.Buffer
		if code := runCLI([]string{"-h"}, &stderr); code != 0 {
			t.Errorf("-h exit code = %d, want 0", code)
		}
		stderr.Reset()
		if code := runCLI([]string{"-unknown"}, &stderr); code != 2 {
			t.Errorf("unknown flag exit code = %d, want 2", code)
		}
	})
}
