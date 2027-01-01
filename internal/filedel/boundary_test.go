package filedel

import (
	"os"
	"path/filepath"
	"testing"
)

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A link inside the root must not reach files outside it.
func TestLinkedFolderOutsideRoot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(outside, "a.txt"))
	if err := os.Mkdir(filepath.Join(outside, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, filepath.Join(root, "link"))
	for _, raw := range []string{"link/a.txt", "link/dir"} {
		if _, err := deletePath(root, raw, true); err == nil {
			t.Errorf("deletePath(%q) was accepted", raw)
		}
		if _, err := existsPath(root, raw); err == nil {
			t.Errorf("existsPath(%q) was accepted", raw)
		}
		if _, err := os.Stat(filepath.Join(outside, filepath.Base(raw))); err != nil {
			t.Errorf("%s outside the root is gone: %v", raw, err)
		}
	}
	// Deleting the link itself, or a folder that holds one, keeps the target.
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, filepath.Join(root, "sub", "link"))
	for _, raw := range []string{"link", "sub"} {
		if _, err := deletePath(root, raw, true); err != nil {
			t.Errorf("deletePath(%q): %v", raw, err)
		}
		if _, err := os.Lstat(filepath.Join(root, raw)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", raw, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "a.txt")); err != nil {
		t.Errorf("link target was deleted: %v", err)
	}
}

func TestRootItselfIsKept(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"))
	for _, raw := range []string{".", "x/..", root, root + string(filepath.Separator)} {
		if _, err := deletePath(root, raw, true); err == nil {
			t.Errorf("deletePath(%q) was accepted", raw)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Fatalf("the root was emptied: %v", err)
	}
	// The root may be reached through a link, by relative and absolute path.
	link := filepath.Join(t.TempDir(), "root")
	symlink(t, root, link)
	if _, err := deletePath(link, filepath.Join(link, "a.txt"), false); err != nil {
		t.Errorf("linked root: %v", err)
	}
}

func TestRelativeLinkBoundary(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.MkdirAll(filepath.Join(root, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(parent, "keep"))
	writeFile(t, filepath.Join(root, "inside", "remove"))
	symlink(t, "..", filepath.Join(root, "up"))
	symlink(t, "inside", filepath.Join(root, "local"))
	symlink(t, filepath.Join(root, "inside"), filepath.Join(root, "absolute"))
	for _, name := range []string{"up/keep", "absolute/remove"} {
		if _, err := deletePath(root, name, false); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(parent, "keep")); err != nil {
		t.Fatal(err)
	}
	if _, err := deletePath(root, "local/remove", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "inside", "remove")); !os.IsNotExist(err) {
		t.Fatalf("relative link: %v", err)
	}
}
