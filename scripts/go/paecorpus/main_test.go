package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

func TestCheckCorpus(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.hwpx", "b.hwp", "c.hwpx"} {
		if err := narak.WriteMarkdown(filepath.Join(root, name), "본문\n"); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"a.hwpx": "본문\r\n", "b.hwp": "다른 본문\n"} {
		if err := os.WriteFile(filepath.Join(root, name+".want.md"), []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := checkCorpus(root, &out); err == nil {
		t.Fatal("corpus passed despite mismatch and missing expectation")
	}
	for _, want := range []string{"[PASS] a.hwpx", "[FAIL] b.hwp", "differs at line 1", "[FAIL] c.hwpx", "1 passed, 2 failed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, &out)
		}
	}
}

func TestCheckCorpusEmpty(t *testing.T) {
	if err := checkCorpus(t.TempDir(), &bytes.Buffer{}); err == nil {
		t.Fatal("empty corpus passed")
	}
}
