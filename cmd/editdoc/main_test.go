package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunEditDoc(t *testing.T) {
	t.Run("inserts fragment before anchor and preserves rest", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, "doc.md")
		frag := filepath.Join(tmp, "frag.md")
		if err := os.WriteFile(target, []byte("# Title\n\n## Section 2\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(frag, []byte("## Section 1\ninserted"), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout bytes.Buffer
		if err := run([]string{target, frag, "## Section 2"}, &stdout); err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if !strings.Contains(stdout.String(), "editdoc: "+target) {
			t.Errorf("stdout = %q, want target summary", stdout.String())
		}
		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		want := "# Title\n\n## Section 1\ninserted\n## Section 2\nbody\n"
		if string(got) != want {
			t.Errorf("file content =\n%q\nwant:\n%q", string(got), want)
		}
	})

	t.Run("inserts before first line anchor", func(t *testing.T) {
		out, ok := insertBefore([]byte("ANCHOR\nrest\n"), []byte("TOP\n"), "ANCHOR")
		if !ok {
			t.Fatal("expected ok=true")
		}
		if string(out) != "TOP\nANCHOR\nrest\n" {
			t.Errorf("got %q, want %q", string(out), "TOP\nANCHOR\nrest\n")
		}
	})

	t.Run("error cases leave target untouched", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, "doc.md")
		frag := filepath.Join(tmp, "frag.md")
		orig := "# Only Header\n"
		if err := os.WriteFile(target, []byte(orig), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(frag, []byte("piece\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout bytes.Buffer
		if err := run([]string{target, frag}, &stdout); err == nil {
			t.Error("expected error for <3 args")
		}
		if err := run([]string{filepath.Join(tmp, "missing.md"), frag, "Header"}, &stdout); err == nil {
			t.Error("expected error for missing target")
		}
		if err := run([]string{target, filepath.Join(tmp, "missing-frag.md"), "Header"}, &stdout); err == nil {
			t.Error("expected error for missing fragment")
		}
		if err := run([]string{target, frag, "NOT-FOUND"}, &stdout); err == nil {
			t.Error("expected error for missing anchor")
		}
		after, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != orig {
			t.Errorf("target modified on error: got %q, want %q", string(after), orig)
		}
	})
}
