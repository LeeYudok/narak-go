package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceJSON_Contract(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "evidence.json")
	want := Evidence{
		SchemaVersion: evidenceVersion,
		Commit:        "deadbeef",
		GoVersion:     "go1.22",
		BaseRef:       "origin/main",
		Status:        "PASS",
		ExitCode:      0,
		Steps: []StepResult{
			{Name: "gofmt", Status: "PASS", DurationMs: 12, Summary: "ok"},
			{Name: "mutation", Status: "PASS", DurationMs: 340, Summary: "mutation score: 45/45"},
		},
	}
	if err := writeEvidence(path, want); err != nil {
		t.Fatalf("writeEvidence failed: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	var got Evidence
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if got.SchemaVersion != want.SchemaVersion || got.Status != want.Status || got.ExitCode != want.ExitCode {
		t.Errorf("header mismatch: got %+v, want %+v", got, want)
	}
	if len(got.Steps) != len(want.Steps) || got.Steps[1].Summary != want.Steps[1].Summary {
		t.Errorf("steps mismatch: got %+v, want %+v", got.Steps, want.Steps)
	}
}

func stepNames(steps []step) []string {
	names := make([]string, len(steps))
	for i, s := range steps {
		names[i] = s.name
	}
	return names
}

func TestBuildSteps_Order(t *testing.T) {
	rc := []string{"run", "./scripts/go/rulecheck"}
	noop := func() (string, error) { return "", nil }
	tests := []struct {
		name                   string
		baseCheck              func() (string, error)
		skipTest, skipMutation bool
		want                   []string
	}{
		{"all", noop, false, false, []string{"gofmt", "vet", "build", "test", "coverage", "rulecheck", "basecheck", "mutation"}},
		{"no basecheck", nil, false, false, []string{"gofmt", "vet", "build", "test", "coverage", "rulecheck", "mutation"}},
		{"skip test", noop, true, false, []string{"gofmt", "vet", "build", "rulecheck", "basecheck", "mutation"}},
		{"skip mutation", noop, false, true, []string{"gofmt", "vet", "build", "test", "coverage", "rulecheck", "basecheck"}},
		{"skip both", nil, true, true, []string{"gofmt", "vet", "build", "rulecheck"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(stepNames(buildSteps(rc, tt.baseCheck, tt.skipTest, tt.skipMutation, "coverage.out")), ",")
			if want := strings.Join(tt.want, ","); got != want {
				t.Errorf("steps = %s, want %s", got, want)
			}
		})
	}
}

func TestOfflineEnv(t *testing.T) {
	env := offlineEnv("CGO_ENABLED=0")
	n := len(env)
	if n < 3 {
		t.Fatalf("env too short: %v", env)
	}
	got := strings.Join(env[n-3:], " ")
	if want := "GOPROXY=off GOSUMDB=off CGO_ENABLED=0"; got != want {
		t.Errorf("env tail = %q, want %q", got, want)
	}
}

func TestTail(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		{"", 3, ""},
		{"a\nb\n", 3, "a\nb"},
		{"a\nb\nc\nd\n", 2, "c\nd"},
		{"a\nb\nc", 1, "c"},
		{"x\n\n\n", 1, "x"},
	}
	for _, tt := range tests {
		if got := tail(tt.in, tt.n); got != tt.want {
			t.Errorf("tail(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
		}
	}
}

func TestPassSummary(t *testing.T) {
	tests := []struct {
		name, out, want string
	}{
		{"gofmt", "", "ok"},
		{"test", "ok narak 1.0s\nok narak/x 0.1s\n", "ok"},
		{"coverage", "PASS core\nPASS total\n", "PASS core | PASS total"},
		{"rulecheck", "NEW x\nrulecheck: PASS files=3\n", "rulecheck: PASS files=3"},
		{"basecheck", "rulecheck: PASS files=3\n", "rulecheck: PASS files=3"},
		{"mutation", "KILLED M01\n\nmutation score: 45/45\n", "mutation score: 45/45"},
	}
	for _, tt := range tests {
		if got := passSummary(tt.name, tt.out); got != tt.want {
			t.Errorf("passSummary(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestRunSteps_ReportsEveryStep(t *testing.T) {
	steps := []step{
		{"gofmt", func() (string, error) { return "", nil }},
		{"vet", func() (string, error) { return "line1\nline2\n", errors.New("exit status 1") }},
		{"rulecheck", func() (string, error) { return "rulecheck: PASS files=1\n", nil }},
	}
	var buf bytes.Buffer
	results, failed := runSteps(steps, &buf)
	if !failed {
		t.Error("failed = false, want true")
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3 (a failure must not stop later steps)", len(results))
	}
	want := []StepResult{
		{Name: "gofmt", Status: "PASS", Summary: "ok"},
		{Name: "vet", Status: "FAIL", Summary: "exit status 1"},
		{Name: "rulecheck", Status: "PASS", Summary: "rulecheck: PASS files=1"},
	}
	for i, w := range want {
		g := results[i]
		if g.Name != w.Name || g.Status != w.Status || g.Summary != w.Summary {
			t.Errorf("results[%d] = %+v, want %+v", i, g, w)
		}
	}
	wantOut := "[PASS] gofmt     : ok\n" +
		"[FAIL] vet       : exit status 1\nline1\nline2\n" +
		"[PASS] rulecheck : rulecheck: PASS files=1\n"
	if got := buf.String(); got != wantOut {
		t.Errorf("output =\n%s\nwant\n%s", got, wantOut)
	}
}

func TestRunSteps_AllPass(t *testing.T) {
	steps := []step{{"build", func() (string, error) { return "noise\n", nil }}}
	var buf bytes.Buffer
	if _, failed := runSteps(steps, &buf); failed {
		t.Error("failed = true, want false")
	}
	if got, want := buf.String(), "[PASS] build     : ok\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestNewEvidence_Status(t *testing.T) {
	steps := []StepResult{{Name: "gofmt", Status: "PASS"}}
	pass := newEvidence("abc", "go1.27", "origin/main", steps, false)
	if pass.Status != "PASS" || pass.ExitCode != 0 || pass.SchemaVersion != evidenceVersion {
		t.Errorf("pass evidence = %+v", pass)
	}
	if pass.Commit != "abc" || pass.GoVersion != "go1.27" || pass.BaseRef != "origin/main" || len(pass.Steps) != 1 {
		t.Errorf("pass evidence fields = %+v", pass)
	}
	fail := newEvidence("abc", "go1.27", "none", steps, true)
	if fail.Status != "FAIL" || fail.ExitCode != 1 {
		t.Errorf("fail evidence = %+v", fail)
	}
}

func TestRulecheckArgs_None(t *testing.T) {
	var buf bytes.Buffer
	args, _, cleanup, err := rulecheckArgs("none", &buf)
	defer cleanup()
	if err != nil {
		t.Fatalf("rulecheckArgs: %v", err)
	}
	if got, want := strings.Join(args, " "), "run ./scripts/go/rulecheck"; got != want {
		t.Errorf("args = %q, want %q", got, want)
	}
	if !strings.Contains(buf.String(), "freeze check disabled") {
		t.Errorf("output = %q, want the disabled notice", buf.String())
	}
}

// gitRepo creates a throwaway repository, isolated from the user's git config,
// and makes it the working directory.
func gitRepo(t *testing.T) func(args ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "tester")
	t.Setenv("GIT_AUTHOR_EMAIL", "tester@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "tester")
	t.Setenv("GIT_COMMITTER_EMAIL", "tester@example.com")
	t.Chdir(dir)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	return git
}

func TestRulecheckArgs_GitRefs(t *testing.T) {
	git := gitRepo(t)
	if err := os.WriteFile("README", []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "README")
	git("commit", "-q", "--no-verify", "-m", "bootstrap")
	git("tag", "bootstrap")

	if err := os.MkdirAll(filepath.Dir(baselinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	const body = "@rules R1\n"
	if err := os.WriteFile(baselinePath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", baselinePath)
	git("commit", "-q", "--no-verify", "-m", "baseline")

	t.Run("missing ref fails closed", func(t *testing.T) {
		var buf bytes.Buffer
		_, _, cleanup, err := rulecheckArgs("no-such-ref", &buf)
		defer cleanup()
		if err == nil || !strings.Contains(err.Error(), `base ref "no-such-ref" not found`) {
			t.Errorf("err = %v, want base ref not found", err)
		}
	})

	t.Run("ref without baseline is bootstrap", func(t *testing.T) {
		var buf bytes.Buffer
		args, _, cleanup, err := rulecheckArgs("bootstrap", &buf)
		defer cleanup()
		if err != nil {
			t.Fatalf("rulecheckArgs: %v", err)
		}
		if got, want := strings.Join(args, " "), "run ./scripts/go/rulecheck"; got != want {
			t.Errorf("args = %q, want %q", got, want)
		}
		if !strings.Contains(buf.String(), "freeze check skipped (bootstrap)") {
			t.Errorf("output = %q, want the bootstrap notice", buf.String())
		}
	})

	t.Run("ref with baseline adds -prev", func(t *testing.T) {
		var buf bytes.Buffer
		args, _, cleanup, err := rulecheckArgs("HEAD", &buf)
		if err != nil {
			t.Fatalf("rulecheckArgs: %v", err)
		}
		if len(args) != 4 || args[2] != "-prev" {
			t.Fatalf("args = %v, want run ./scripts/go/rulecheck -prev <file>", args)
		}
		got, err := os.ReadFile(args[3])
		if err != nil {
			t.Fatalf("read prev baseline: %v", err)
		}
		if string(got) != body {
			t.Errorf("prev baseline = %q, want %q", got, body)
		}
		if buf.Len() != 0 {
			t.Errorf("unexpected output %q", buf.String())
		}
		cleanup()
		if _, err := os.Stat(args[3]); !os.IsNotExist(err) {
			t.Errorf("cleanup left %s behind (stat err %v)", args[3], err)
		}
	})
}

func TestGitHeadCommit(t *testing.T) {
	git := gitRepo(t)
	if got := gitHeadCommit(); got != "" {
		t.Errorf("empty repo HEAD = %q, want empty", got)
	}
	git("commit", "-q", "--no-verify", "--allow-empty", "-m", "c1")
	got := gitHeadCommit()
	if len(got) < 40 {
		t.Errorf("HEAD = %q, want a full commit id", got)
	}
}

func TestBaseRulecheck_CatchesWeakenedChecker(t *testing.T) {
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	copyFile := func(src, dstRel string) {
		t.Helper()
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read %s: %v", src, err)
		}
		dst := filepath.Join(repo, dstRel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dst, err)
		}
		if err := os.WriteFile(dst, b, 0o600); err != nil {
			t.Fatalf("write %s: %v", dst, err)
		}
	}

	copyFile(filepath.Join("..", "..", "..", "go.mod"), "go.mod")
	copyFile(filepath.Join("..", "rulecheck", "main.go"), filepath.Join("scripts", "go", "rulecheck", "main.go"))
	copyFile(filepath.Join("..", "rulecheck", "check.go"), filepath.Join("scripts", "go", "rulecheck", "check.go"))
	copyFile(filepath.Join("..", "rulecheck", "coverage.go"), filepath.Join("scripts", "go", "rulecheck", "coverage.go"))

	baseline := "@rules R1 R2 R3 R4 R5 R6 R8 R9\n"
	if err := os.WriteFile(filepath.Join(repo, "scripts", "go", "rulecheck", "baseline.list"), []byte(baseline), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "a.go"), []byte("package pkg\n\nfunc Ok() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	runGit("init")
	runGit("config", "user.name", "test")
	runGit("config", "user.email", "test@example.com")
	runGit("add", ".")
	runGit("commit", "-m", "base")
	runGit("branch", "-M", "base")

	// Simulate a PR that weakens R6 in check.go and introduces a panic in pkg/a.go.
	checkPath := filepath.Join(repo, "scripts", "go", "rulecheck", "check.go")
	checkBytes, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatal(err)
	}
	weakened := strings.Replace(string(checkBytes), `"panic"`, `"panic_disabled"`, 1)
	if weakened == string(checkBytes) {
		t.Fatal("failed to locate \"panic\" in check.go")
	}
	if err := os.WriteFile(checkPath, []byte(weakened), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "a.go"), []byte("package pkg\n\nfunc Bad() { panic(\"boom\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	runner, cleanup, err := prepareBaseRulecheck(repo, "base", "", "", &buf)
	if err != nil {
		t.Fatalf("prepareBaseRulecheck failed: %v", err)
	}
	defer cleanup()
	if runner == nil {
		t.Fatal("expected non-nil basecheck runner")
	}

	out, err := runner()
	if err == nil {
		t.Fatalf("expected basecheck to fail on weakened PR, but it passed:\n%s", out)
	}
	if !strings.Contains(out, "NEW") || !strings.Contains(out, "R6") {
		t.Errorf("expected NEW R6 violation in output, got:\n%s", out)
	}
	// With a conforming source tree, the reference coverage checker must still
	// reject a profile below its floors.
	if err := os.WriteFile(filepath.Join(repo, "pkg", "a.go"), []byte("package pkg\n\nfunc Ok() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(t.TempDir(), "low.cover")
	data := "mode: set\nnarak/root.go:1.1,1.2 1 0\nnarak/cmd/nk/main.go:1.1,1.2 1 0\nnarak/internal/filedel/server.go:1.1,1.2 1 0\n"
	if err := os.WriteFile(profile, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	check, clean, err := prepareBaseRulecheck(repo, "base", "", profile, &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer clean()
	out, err = check()
	if err == nil || !strings.Contains(out, "rulecheck: PASS") || !strings.Contains(out, "FAIL total") {
		t.Errorf("expected reference AST approval and coverage rejection, got %q (%v)", out, err)
	}

}

func TestDefaultBase(t *testing.T) {
	git := gitRepo(t)
	t.Setenv("CI", "")
	git("commit", "-q", "--no-verify", "--allow-empty", "-m", "local")
	git("branch", "-M", "main")
	if defaultBase() != "refs/heads/main" {
		t.Fatal("missing local fallback")
	}
	t.Setenv("CI", "true")
	if defaultBase() != "origin/main" {
		t.Fatal("CI fallback")
	}
	t.Setenv("CI", "")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	if defaultBase() != "origin/main" {
		t.Fatal("remote must take priority")
	}
}
