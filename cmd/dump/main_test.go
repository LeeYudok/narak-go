package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDump(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "report_alpha.md"), []byte("# Alpha\nbody A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "report_beta.md"), []byte("# Beta\nbody B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "report_alpha.txt"), []byte("not markdown"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "alpha_dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("prints matching md files only", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{tmp, "alpha"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "====report_alpha.md====") || !strings.Contains(out, "# Alpha\nbody A") {
			t.Errorf("stdout missing expected alpha markdown: %q", out)
		}
		if strings.Contains(out, "report_beta.md") || strings.Contains(out, "not markdown") || strings.Contains(out, "alpha_dir.md") {
			t.Errorf("stdout included unexpected entry: %q", out)
		}
	})

	t.Run("missing args returns exit 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{tmp}, &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "usage: dump dir substr") {
			t.Errorf("missing args: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("missing dir returns exit 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{filepath.Join(tmp, "nope"), "alpha"}, &stdout, &stderr)
		if code != 1 || stderr.Len() == 0 {
			t.Errorf("missing dir: code=%d stderr=%q", code, stderr.String())
		}
	})
}
