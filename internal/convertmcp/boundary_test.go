package convertmcp

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/xlsx"
)

func writeXLSX(t *testing.T, path string) {
	t.Helper()
	b, err := (xlsx.Codec{}).Encode(docir.FromMarkdown("| A |\n| --- |\n| 1 |"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
}

func TestOutDirStaysInRoot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeXLSX(t, filepath.Join(root, "a.xlsx"))
	run := NewServer(root, "", io.Discard).tools["convert_office"].run
	for _, dir := range []string{outside, "../escape"} {
		if _, err := run(map[string]any{"path": "a.xlsx", "out_dir": dir}); err == nil {
			t.Errorf("out_dir %q was accepted", dir)
		}
	}
	if left, err := os.ReadDir(outside); err != nil || len(left) != 0 {
		t.Errorf("files written outside the root: %v (%v)", left, err)
	}
	// A relative out_dir is created below the root.
	if _, err := run(map[string]any{"path": "a.xlsx", "out_dir": "new/md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "new", "md", "a.xlsx.md")); err != nil {
		t.Error(err)
	}
}

func TestCheckPathFollowsSymlinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, filepath.Join(root, "out"))
	symlink(t, filepath.Join(root, "real"), filepath.Join(root, "in"))
	symlink(t, filepath.Join(outside, "missing"), filepath.Join(root, "dangling"))
	for _, tc := range []struct {
		raw string
		ok  bool
	}{{"in/new/a.pdf", true}, {"out/a.pdf", false}, {"out/new/a.pdf", false}, {"dangling", false}, {"dangling/a.pdf", false}} {
		if _, err := checkPath(root, tc.raw); (err == nil) != tc.ok {
			t.Errorf("checkPath(%q) err = %v, want ok=%v", tc.raw, err, tc.ok)
		}
	}
	// The root itself may be reached through a link.
	link := filepath.Join(t.TempDir(), "root")
	symlink(t, root, link)
	if _, err := checkPath(link, "real/a.pdf"); err != nil {
		t.Errorf("linked root: %v", err)
	}
}

// The caller must not be able to choose a program to run.
func TestUnlockToolIsNotAnArgument(t *testing.T) {
	root := t.TempDir()
	writeXLSX(t, filepath.Join(root, "a.xlsx"))
	tool := NewServer(root, "", io.Discard).tools["convert_office"]
	if _, ok := tool.inputSchema["properties"].(map[string]any)["unlock_tool"]; ok {
		t.Error("unlock_tool is still in the schema")
	}
	_, err := tool.run(map[string]any{"path": "a.xlsx", "unlock_tool": "/bin/sh"})
	if err == nil || !strings.Contains(err.Error(), "-unlock-tool") {
		t.Errorf("err = %v", err)
	}
	if _, err := unlockDRM("", filepath.Join(root, "a.xlsx")); err == nil {
		t.Error("an unset unlock tool was accepted")
	}
}
