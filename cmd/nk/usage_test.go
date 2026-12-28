package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every command listed in the help must be a case in main's switch; otherwise
// nk treats its name as a file to convert.
func TestUsageListsOnlyRealCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.txt")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = f
	printUsage()
	os.Stderr = stderr
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	usage, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	_, list, ok := strings.Cut(string(usage), "Commands:\n")
	if !ok {
		t.Fatal("usage has no command list")
	}
	list, _, _ = strings.Cut(list, "\n\n")
	lines := strings.Split(list, "\n")
	if len(lines) < 2 {
		t.Fatalf("command list is too short: %q", list)
	}
	for _, line := range lines {
		name := strings.TrimSuffix(strings.Fields(line)[0], ",")
		if !strings.Contains(string(src), `case "`+name+`"`) {
			t.Errorf("help lists %q, which main does not handle", name)
		}
	}
}
