package main

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeTree creates files (slash paths relative to dir) for a synthetic repository.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const rulesLine = "@rules R1 R2 R3 R4 R5 R6 R8 R9\n"

// bl prefixes a baseline body with the @rules line for the implemented rules.
func bl(body string) string { return rulesLine + body }

func cleanTree() map[string]string {
	return map[string]string{
		"go.mod":                       "module narak\n\ngo 1.27.4\n",
		"baseline.list":                bl("# empty\n"),
		"internal/hwpx/hwpx.go":        "package hwpx\n\nimport (\n\t\"archive/zip\"\n\t\"encoding/xml\"\n\t\"narak/internal/docir\"\n)\n\nvar _ = zip.Store\nvar _ = xml.Header\nvar _ = docir.EscapeXML\n",
		"internal/docir/docir.go":      "package docir\n\nfunc EscapeXML(s string) string { return s }\n",
		"internal/gitea/client.go":     "package gitea\n\nimport (\n\t\"encoding/json\"\n\t\"net/http\"\n)\n\nvar _ = json.Valid\nvar _ = http.MethodGet\n",
		"cmd/tool/main.go":             "package main\n\nimport \"regexp\"\n\nvar _ = regexp.QuoteMeta\n\nfunc main() {}\n",
		"internal/hwpx/hwpx_test.go":   "package hwpx\n\nimport \"encoding/json\"\n\nvar _ = json.Valid\n\nfunc init() {}\n",
		"internal/hwpx/testdata/x.go":  "package broken !!! not parsed\n",
		"internal/hwpx/method_init.go": "package hwpx\n\ntype T struct{}\n\nfunc (T) init() {}\n",
		// Allowed §2 patterns: generic constraints, xml-only type switch, a local
		// variable named any, non-nil error in a multi-value return.
		"internal/hwpx/allowed.go": `package hwpx

import (
	"encoding/xml"
	"errors"
)

var errX = errors.New("x")

type Pair[K comparable, V any] struct {
	k K
	v V
}

func first[T any](xs []T) (T, bool) {
	var z T
	if len(xs) == 0 {
		return z, false
	}
	return xs[0], true
}

func kind(tok xml.Token) int {
	switch tok.(type) {
	case xml.StartElement, *xml.EndElement:
		return 1
	default:
		return 0
	}
}

func flag() bool {
	any := false
	return any
}

func three() (*int, *int, error) { return nil, nil, errX }

func none() error { return nil }
`,
		// Adapters may use dynamic JSON values; tools are exempt from §2 checks.
		"internal/gitea/json.go": "package gitea\n\nvar payload map[string]any\n\nfunc decode(v interface{}) {}\n",
		"cmd/tool/x.go":          "package main\n\nfunc mustX() (*int, error) {\n\tif false {\n\t\tpanic(\"x\")\n\t}\n\treturn nil, nil\n}\n",
	}
}

func run(t *testing.T, files map[string]string) Report {
	t.Helper()
	dir := writeTree(t, files)
	rep, err := Check(dir, filepath.Join(dir, "baseline.list"), "")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return rep
}

func keys(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}

func TestCleanTreePasses(t *testing.T) {
	rep := run(t, cleanTree())
	if !rep.Passed() {
		t.Fatalf("want PASS, new=%v stale=%v", keys(rep.New), rep.Stale)
	}
}

// Each case injects exactly one violation into a clean tree; the checker must
// report exactly that finding (no more, no less).
func TestInjectedViolationsAreDetected(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
		want []string
	}{
		{"go.mod require", "go.mod", "module narak\n\ngo 1.27.4\n\nrequire example.com/x v1.0.0\n",
			[]string{"R1 go.mod line 5"}},
		{"cgo in core", "internal/hwp/cgo.go", "package hwp\n\nimport \"C\"\n",
			[]string{`R2 internal/hwp/cgo.go import "C"`}},
		{"cgo in test file", "internal/hwp/cgo_test.go", "package hwp\n\nimport \"C\"\n",
			[]string{`R2 internal/hwp/cgo_test.go import "C"`}},
		{"core regexp", "internal/pdf/p.go", "package pdf\n\nimport \"regexp\"\n\nvar _ = regexp.QuoteMeta\n",
			[]string{"R3 internal/pdf/p.go core regexp"}},
		{"core encoding/json", "internal/docx/d.go", "package docx\n\nimport \"encoding/json\"\n\nvar _ = json.Valid\n",
			[]string{"R3 internal/docx/d.go core encoding/json"}},
		{"core reflect", "narak.go", "package narak\n\nimport \"reflect\"\n\nvar _ = reflect.TypeOf\n",
			[]string{"R3 narak.go core reflect"}},
		{"unknown dir is core", "internal/newfmt/n.go", "package newfmt\n\nimport \"net/http\"\n\nvar _ = http.MethodGet\n",
			[]string{"R3 internal/newfmt/n.go core net/http"}},
		{"adapter crypto", "internal/filedel/f.go", "package filedel\n\nimport \"crypto/sha256\"\n\nvar _ = sha256.Size\n",
			[]string{"R3 internal/filedel/f.go adapter crypto/sha256"}},
		{"non-std in tool", "cmd/x/main.go", "package main\n\nimport \"example.com/lib\"\n\nfunc main() { lib.X() }\n",
			[]string{"R3 cmd/x/main.go non-std example.com/lib"}},
		{"init in core", "internal/xls/i.go", "package xls\n\nfunc init() {}\n",
			[]string{"R4 internal/xls/i.go func init"}},
		{"init in adapter", "internal/gitea/i.go", "package gitea\n\nfunc init() {}\n",
			[]string{"R4 internal/gitea/i.go func init"}},
		{"core any field", "internal/xls/c.go", "package xls\n\ntype C struct{ V any }\n",
			[]string{"R5 internal/xls/c.go any"}},
		{"core any map value", "internal/xls/c.go", "package xls\n\nvar m map[string]any\n",
			[]string{"R5 internal/xls/c.go any"}},
		{"core any params and results", "internal/xls/c.go", "package xls\n\nfunc f(v any) any { return v }\n",
			[]string{"R5 internal/xls/c.go any x2"}},
		{"core any in nested func type counted once", "internal/xls/c.go", "package xls\n\ntype S struct{ F func(any) }\n",
			[]string{"R5 internal/xls/c.go any"}},
		{"core any conversion", "internal/xls/c.go", "package xls\n\nvar v = any(1)\n",
			[]string{"R5 internal/xls/c.go any"}},
		{"core make any slice", "internal/xls/c.go", "package xls\n\nfunc f() int { return len(make([]any, 0)) }\n",
			[]string{"R5 internal/xls/c.go any"}},
		{"core empty interface", "internal/xls/c.go", "package xls\n\nfunc f(v interface{}) {}\n",
			[]string{"R5 internal/xls/c.go interface{}"}},
		{"core non-xml type switch", "internal/xls/c.go", "package xls\n\nfunc f(v error) {\n\tswitch v.(type) {\n\tcase nil:\n\t}\n}\n",
			[]string{"R5 internal/xls/c.go type-switch"}},
		{"core mixed xml type switch", "internal/xls/c.go", "package xls\n\nimport \"encoding/xml\"\n\nfunc f(t xml.Token) {\n\tswitch t.(type) {\n\tcase xml.CharData, string:\n\t}\n}\n",
			[]string{"R5 internal/xls/c.go type-switch"}},
		{"core panic", "internal/xls/c.go", "package xls\n\nfunc f() { panic(\"x\") }\n",
			[]string{"R6 internal/xls/c.go panic"}},
		{"adapter panic", "internal/gitea/p.go", "package gitea\n\nfunc f() { panic(\"x\") }\n",
			[]string{"R6 internal/gitea/p.go panic"}},
		{"core error text equality", "internal/xls/c.go", "package xls\n\nfunc f(err error) bool { return err.Error() == \"x\" }\n",
			[]string{"R8 internal/xls/c.go error-text"}},
		{"adapter error text contains", "internal/gitea/e.go", "package gitea\n\nimport \"strings\"\n\nfunc f(err error) bool { return strings.Contains(err.Error(), \"x\") }\n",
			[]string{"R8 internal/gitea/e.go error-text"}},
		{"core return all nil", "internal/xls/c.go", "package xls\n\nfunc f() (*int, error) { return nil, nil }\n",
			[]string{"R9 internal/xls/c.go return-all-nil"}},
		{"adapter return all nil", "internal/gitea/n.go", "package gitea\n\nfunc f() (*int, error) { return nil, nil }\n",
			[]string{"R9 internal/gitea/n.go return-all-nil"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := cleanTree()
			files[tc.path] = tc.body
			rep := run(t, files)
			if rep.Passed() {
				t.Fatalf("want FAIL, got PASS")
			}
			if got := keys(rep.New); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("new findings\n got %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestBaselineAcceptsAndDetectsStale(t *testing.T) {
	files := cleanTree()
	files["internal/pdf/p.go"] = "package pdf\n\nimport \"regexp\"\n\nvar _ = regexp.QuoteMeta\n"
	files["baseline.list"] = bl("R3 internal/pdf/p.go core regexp  # legacy\n")
	rep := run(t, files)
	if !rep.Passed() || len(rep.Accepted) != 1 {
		t.Fatalf("want PASS with 1 accepted, got new=%v stale=%v accepted=%d", keys(rep.New), rep.Stale, len(rep.Accepted))
	}

	delete(files, "internal/pdf/p.go")
	rep = run(t, files)
	want := []string{"R3 internal/pdf/p.go core regexp (no longer occurs: remove)"}
	if rep.Passed() || !reflect.DeepEqual(rep.Stale, want) {
		t.Fatalf("want FAIL with stale %v, got stale=%v", want, rep.Stale)
	}
}

func TestMalformedInputFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{"baseline without reason", map[string]string{"baseline.list": bl("R3 a.go core regexp\n")}, "missing '# reason'"},
		{"baseline empty reason", map[string]string{"baseline.list": bl("R3 a.go core regexp  #  \n")}, "missing '# reason'"},
		{"baseline too short", map[string]string{"baseline.list": bl("R3 a.go # x\n")}, "want '<rule> <path> <detail>'"},
		{"baseline zero count", map[string]string{"baseline.list": bl("R3 a.go core regexp x0 # x\n")}, "count must be >= 1"},
		{"baseline duplicate", map[string]string{"baseline.list": bl("R3 a.go core regexp # x\nR3 a.go core regexp # y\n")}, "duplicate"},
		{"baseline missing @rules", map[string]string{"baseline.list": "# empty\n"}, "missing @rules"},
		{"baseline duplicate @rules", map[string]string{"baseline.list": rulesLine + rulesLine}, "duplicate @rules"},
		{"baseline undeclared rule", map[string]string{"baseline.list": "@rules R1 R2 R3 R4 R5 R6 R8 R9\nR7 a.go core x # y\n"}, "not declared"},
		{"baseline entry before @rules", map[string]string{"baseline.list": "R3 a.go core regexp # y\n" + rulesLine}, "not declared"},
		{"baseline rules missing one", map[string]string{"baseline.list": "@rules R1 R2 R3 R4 R5 R6 R8\n"}, "must list exactly"},
		{"baseline rules extra one", map[string]string{"baseline.list": "@rules R1 R2 R3 R4 R5 R6 R7 R8 R9\n"}, "must list exactly"},
		{"go parse error", map[string]string{"internal/x/bad.go": "package x\n\nfunc {\n"}, "parse internal/x/bad.go"},
		{"missing go.mod", map[string]string{"go.mod": ""}, "read go.mod"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := cleanTree()
			maps.Copy(files, tc.files)
			dir := writeTree(t, files)
			if tc.name == "missing go.mod" {
				if err := os.Remove(filepath.Join(dir, "go.mod")); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Check(dir, filepath.Join(dir, "baseline.list"), "")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestDeterministicOutput(t *testing.T) {
	files := cleanTree()
	files["internal/a/a.go"] = "package a\n\nimport (\n\t\"regexp\"\n\t\"reflect\"\n)\n\nvar _ = regexp.QuoteMeta\nvar _ = reflect.TypeOf\n\nfunc init() {}\n"
	files["internal/b/b.go"] = "package b\n\nimport \"unsafe\"\n\nvar _ = unsafe.Sizeof(0)\n"
	dir := writeTree(t, files)
	first, err := Check(dir, filepath.Join(dir, "baseline.list"), "")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		again, err := Check(dir, filepath.Join(dir, "baseline.list"), "")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(keys(first.New), keys(again.New)) {
			t.Fatalf("run %d differs: %v vs %v", i, keys(first.New), keys(again.New))
		}
	}
	want := []string{
		"R3 internal/a/a.go core reflect",
		"R3 internal/a/a.go core regexp",
		"R3 internal/b/b.go core unsafe",
		"R4 internal/a/a.go func init",
	}
	if got := keys(first.New); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestRepoConforms is the gate: `go test ./...` fails when the real repository
// breaks an AGENTS.md rule outside the approved baseline.
func TestRepoConforms(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Check(root, filepath.Join(root, "scripts", "go", "rulecheck", "baseline.list"), "")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, line := range rep.New {
		t.Errorf("NEW %s", line)
	}
	for _, k := range rep.Stale {
		t.Errorf("STALE %s (fixed: remove from baseline)", k)
	}
}

func TestCountedBaseline(t *testing.T) {
	two := "package xls\n\nfunc init() {}\n\nfunc init() {}\n"
	cases := []struct {
		name      string
		baseline  string
		wantNew   []string
		wantStale []string
	}{
		{"exact count accepted", "R4 internal/xls/i.go func init x2 # legacy\n", nil, nil},
		{"count above allowed", "R4 internal/xls/i.go func init # legacy\n",
			[]string{"R4 internal/xls/i.go func init x2 (allowed x1)"}, nil},
		{"count below allowed", "R4 internal/xls/i.go func init x3 # legacy\n",
			nil, []string{"R4 internal/xls/i.go func init x3 (found x2: lower the count)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := cleanTree()
			files["internal/xls/i.go"] = two
			files["baseline.list"] = bl(tc.baseline)
			rep := run(t, files)
			if got := keys(rep.New); !reflect.DeepEqual(got, keys(tc.wantNew)) {
				t.Fatalf("new\n got %v\nwant %v", got, tc.wantNew)
			}
			if got := keys(rep.Stale); !reflect.DeepEqual(got, keys(tc.wantStale)) {
				t.Fatalf("stale\n got %v\nwant %v", got, tc.wantStale)
			}
			if wantPass := tc.wantNew == nil && tc.wantStale == nil; rep.Passed() != wantPass {
				t.Fatalf("Passed()=%v want %v", rep.Passed(), wantPass)
			}
		})
	}
}

// The baseline is frozen relative to the previous one: entries may be removed
// or lowered, never added or raised.
func TestBaselineFrozenAgainstPrevious(t *testing.T) {
	code := "package xls\n\nfunc init() {}\n\nfunc init() {}\n"
	pdf := "package pdf\n\nimport \"regexp\"\n\nvar _ = regexp.QuoteMeta\n"
	cases := []struct {
		name      string
		prev      string
		cur       string
		pdfFile   bool
		wantGrown []string
	}{
		{"unchanged", "R4 internal/xls/i.go func init x2 # a\n", "R4 internal/xls/i.go func init x2 # a\n", false, nil},
		{"entry added", "R4 internal/xls/i.go func init x2 # a\n",
			"R4 internal/xls/i.go func init x2 # a\nR3 internal/pdf/p.go core regexp # b\n", true,
			[]string{"R3 internal/pdf/p.go core regexp (added)"}},
		{"count raised", "R4 internal/xls/i.go func init # a\n", "R4 internal/xls/i.go func init x2 # a\n", false,
			[]string{"R4 internal/xls/i.go func init x2 (raised from x1)"}},
		{"entry removed", "R4 internal/xls/i.go func init x2 # a\nR3 internal/gone.go core regexp # b\n",
			"R4 internal/xls/i.go func init x2 # a\n", false, nil},
		{"count lowered", "R4 internal/xls/i.go func init x3 # a\n", "R4 internal/xls/i.go func init x2 # a\n", false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := cleanTree()
			files["internal/xls/i.go"] = code
			if tc.pdfFile {
				files["internal/pdf/p.go"] = pdf
			}
			files["baseline.list"] = bl(tc.cur)
			files["prev.list"] = bl(tc.prev)
			dir := writeTree(t, files)
			rep, err := Check(dir, filepath.Join(dir, "baseline.list"), filepath.Join(dir, "prev.list"))
			if err != nil {
				t.Fatal(err)
			}
			if got := keys(rep.Grown); !reflect.DeepEqual(got, keys(tc.wantGrown)) {
				t.Fatalf("grown\n got %v\nwant %v", got, tc.wantGrown)
			}
			if wantPass := tc.wantGrown == nil; rep.Passed() != wantPass {
				t.Fatalf("Passed()=%v want %v (new=%v stale=%v)", rep.Passed(), wantPass, rep.New, rep.Stale)
			}
		})
	}
}

func TestPreviousBaselineErrorsFailClosed(t *testing.T) {
	dir := writeTree(t, cleanTree())
	if _, err := Check(dir, filepath.Join(dir, "baseline.list"), filepath.Join(dir, "missing.list")); err == nil {
		t.Fatal("want error for missing previous baseline")
	}
}

// A rule the previous baseline did not declare is newly introduced: its legacy
// entries may be added. A declared rule cannot gain entries, even if it had
// none before (otherwise an empty rule would be a loophole).
func TestFreezeNewRuleVersusDeclaredRule(t *testing.T) {
	code := "package xls\n\nfunc f(err error) bool { return err.Error() == \"x\" }\n"
	cases := []struct {
		name      string
		prev      string
		wantGrown []string
	}{
		{"rule introduced since prev", "@rules R1 R2 R3 R4\n", nil},
		{"declared rule with no entries gains one", rulesLine, []string{"R8 internal/xls/e.go error-text (added)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := cleanTree()
			files["internal/xls/e.go"] = code
			files["baseline.list"] = bl("R8 internal/xls/e.go error-text # legacy\n")
			files["prev.list"] = tc.prev
			dir := writeTree(t, files)
			rep, err := Check(dir, filepath.Join(dir, "baseline.list"), filepath.Join(dir, "prev.list"))
			if err != nil {
				t.Fatal(err)
			}
			if got := keys(rep.Grown); !reflect.DeepEqual(got, keys(tc.wantGrown)) {
				t.Fatalf("grown\n got %v\nwant %v", got, tc.wantGrown)
			}
			if wantPass := tc.wantGrown == nil; rep.Passed() != wantPass {
				t.Fatalf("Passed()=%v want %v (new=%v stale=%v)", rep.Passed(), wantPass, rep.New, rep.Stale)
			}
		})
	}
}
