package scriptstest

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestBunScripts runs every bun test file in the repository. CI images
// without bun skip it; run `bun test` at the repo root for the report.
func TestBunScripts(t *testing.T) {
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun not on PATH")
	}
	cmd := exec.Command(bun, "test")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bun test: %v\n%s", err, out)
	}
}

var jsExts = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// sourceExt returns the JS/TS extension of a source file name, or "" for
// non-JS/TS files, declaration files and test files themselves.
func sourceExt(name string) string {
	if strings.HasSuffix(name, ".d.ts") {
		return ""
	}
	for _, ext := range jsExts {
		if !strings.HasSuffix(name, ext) {
			continue
		}
		base := strings.TrimSuffix(name, ext)
		if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".spec") {
			return ""
		}
		return ext
	}
	return ""
}

// untestedJSTS lists the JS/TS sources under root that have no sibling
// <name>.test.<ext> or <name>.spec.<ext> file (any JS/TS extension).
func untestedJSTS(root string) ([]string, error) {
	var missing []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".codegraph":
				return filepath.SkipDir
			}
			return nil
		}
		ext := sourceExt(d.Name())
		if ext == "" {
			return nil
		}
		base := strings.TrimSuffix(p, ext)
		for _, kind := range []string{".test", ".spec"} {
			for _, e := range jsExts {
				if _, err := os.Stat(base + kind + e); err == nil {
					return nil
				}
			}
		}
		rel, _ := filepath.Rel(root, p)
		missing = append(missing, rel)
		return nil
	})
	return missing, err
}

// TestEveryJSTSHasTest fails when a .js/.ts source in the repository has no
// test file next to it, so a new script cannot land untested. It needs no
// bun, so CI enforces it too.
func TestEveryJSTSHasTest(t *testing.T) {
	missing, err := untestedJSTS(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range missing {
		t.Errorf("%s has no sibling .test/.spec file", m)
	}
}

func TestUntestedJSTS(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"a/tool.ts", "a/tool.test.ts", // tested
		"a/lib.mjs", "a/lib.spec.js", // tested by another extension
		"b/orphan.js",               // untested
		"b/types.d.ts",              // declaration, ignored
		"node_modules/dep/index.js", // vendored, ignored
		"c/readme.md",               // not JS/TS
	}
	for _, f := range files {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := untestedJSTS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("b", "orphan.js"); len(got) != 1 || got[0] != want {
		t.Fatalf("untestedJSTS = %v, want [%s]", got, want)
	}
}
