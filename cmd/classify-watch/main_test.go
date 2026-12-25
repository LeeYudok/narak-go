package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunClassifyWatchOnceAndPolling(t *testing.T) {
	t.Run("once mode with log dir classifies and writes log", func(t *testing.T) {
		tmp := t.TempDir()
		inDir := filepath.Join(tmp, "in")
		outDir := filepath.Join(tmp, "out")
		logDir := filepath.Join(tmp, "logs")
		if err := os.MkdirAll(inDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inDir, "doc.pdf"), []byte("%PDF-1.4\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{
			"-once",
			"-in", inDir,
			"-out", outDir,
			"-rules", filepath.Join(tmp, "no-rules.json"),
			"-log", logDir,
			"-workers", "1",
		}, &stdout, &stderr, nil)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "분류 1건") || !strings.Contains(out, "1회 실행 완료") {
			t.Errorf("stdout = %q, want classification count and completion message", out)
		}
		if _, err := os.Stat(filepath.Join(outDir, "_format", "F01_pdf", "doc.pdf")); err != nil {
			t.Errorf("moved pdf missing: %v", err)
		}
		entries, err := os.ReadDir(logDir)
		if err != nil || len(entries) == 0 {
			t.Errorf("expected log file in %s, entries=%v err=%v", logDir, entries, err)
		}
	})

	t.Run("once mode without log dir logs error on missing input", func(t *testing.T) {
		tmp := t.TempDir()
		var stdout, stderr bytes.Buffer
		code := run([]string{
			"-once",
			"-in", filepath.Join(tmp, "missing"),
			"-out", filepath.Join(tmp, "out"),
			"-log", "",
			"-workers", "1",
		}, &stdout, &stderr, nil)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout.String(), "분류 오류:") {
			t.Errorf("stdout = %q, want error log line", stdout.String())
		}
	})

	t.Run("polling mode classifies on tick and stops on signal", func(t *testing.T) {
		tmp := t.TempDir()
		inDir := filepath.Join(tmp, "in")
		outDir := filepath.Join(tmp, "out")
		if err := os.MkdirAll(inDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inDir, "memo.txt"), []byte("watch me\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		stopCh := make(chan os.Signal, 1)
		done := make(chan int, 1)
		var stdout, stderr bytes.Buffer
		go func() {
			done <- run([]string{
				"-in", inDir,
				"-out", outDir,
				"-interval", "10ms",
				"-log", "",
				"-workers", "1",
			}, &stdout, &stderr, stopCh)
		}()

		dst := filepath.Join(outDir, "_format", "T01_txt", "memo.txt")
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(dst); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		stopCh <- os.Interrupt

		select {
		case code := <-done:
			if code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
			}
		case <-time.After(2 * time.Second):
			t.Fatal("classify-watch did not exit after stop signal")
		}

		out := stdout.String()
		if !strings.Contains(out, "감시 시작:") || !strings.Contains(out, "분류 1건") || !strings.Contains(out, "감시 종료") {
			t.Errorf("stdout = %q, want start, classified count, and stop messages", out)
		}
	})

	t.Run("invalid log dir fails with exit 1", func(t *testing.T) {
		tmp := t.TempDir()
		blocker := filepath.Join(tmp, "not-a-dir")
		if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"-once", "-in", tmp, "-out", tmp, "-log", blocker}, &stdout, &stderr, nil)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "로그 초기화 실패:") {
			t.Errorf("stderr = %q, want log init failure", stderr.String())
		}
	})

	t.Run("help and invalid flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-h"}, &stdout, &stderr, nil); code != 0 {
			t.Errorf("-h exit code = %d, want 0", code)
		}
		stderr.Reset()
		if code := run([]string{"-bad-flag"}, &stdout, &stderr, nil); code != 2 {
			t.Errorf("bad flag exit code = %d, want 2", code)
		}
	})
}
