// Command buildcheck 는 narak 의 커밋 전·CI 검증을 한 번에 실행하는 단일 진입점이다.
// CI 설정(GitLab, Forgejo 등)은 이 명령 한 줄만 호출하고, 검사 내용은 여기서만 바꾼다.
//
// 단계(순서대로, 실패해도 나머지를 모두 실행한 뒤 결과를 모아 보고한다):
//
//	gofmt     gofmt -l . 결과가 비어 있어야 한다
//	vet       go vet ./...
//	build     CGO_ENABLED=0 go build ./...
//	test      go test -count=1 -coverpkg=./... ./...
//	coverage  rulecheck evaluates the resulting coverage profile
//	rulecheck go run ./scripts/go/rulecheck -prev <기준 baseline>
//	basecheck -base-ref의 rulecheck로 현재 트리와 해당 버전이 지원하는 커버리지 하한을 검사
//	mutation  go run ./scripts/go/rulecheck/mutation (평가기 자체 검증)
//
// 모든 go 명령은 GOPROXY=off GOSUMDB=off 로 실행한다(폐쇄망 빌드 보장).
// 기준 baseline 은 -base-ref 커밋의 scripts/go/rulecheck/baseline.list 다. 그 커밋에
// baseline 이 없으면(도입 시점) 동결 검사를 건너뛰고 그렇게 출력한다. -base-ref 를
// 해석할 수 없으면 실패한다(Fail-Closed). -base-ref none 은 동결 검사를 명시적으로 끈다.
//
// 사용: go run ./scripts/go/buildcheck [-base-ref origin/main] [-skip-test] [-skip-mutation]
// 종료 코드: 0 전부 통과, 1 실패 단계 있음
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	baselinePath       = "scripts/go/rulecheck/baseline.list"
	legacyBaselinePath = "scripts/go/rulecheck/baseline.txt"
	evidenceVersion    = "pae-evidence/v1"
)

// Evidence is the machine-readable audit artifact emitted by -evidence.
type Evidence struct {
	SchemaVersion string       `json:"schema_version"`
	Commit        string       `json:"commit"`
	GoVersion     string       `json:"go_version"`
	BaseRef       string       `json:"base_ref"`
	Status        string       `json:"status"`
	ExitCode      int          `json:"exit_code"`
	Steps         []StepResult `json:"steps"`
}

// StepResult records the outcome of one buildcheck gate step.
type StepResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Summary    string `json:"summary"`
}

type step struct {
	name string
	run  func() (string, error)
}

func offlineEnv(extra ...string) []string {
	return append(append(os.Environ(), "GOPROXY=off", "GOSUMDB=off"), extra...)
}

func command(env []string, name string, args ...string) func() (string, error) {
	return func() (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func gofmtPath() (string, error) {
	if p, err := exec.LookPath("gofmt"); err == nil {
		return p, nil
	}
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return "", fmt.Errorf("gofmt not found: %w", err)
	}
	return filepath.Join(strings.TrimSpace(string(out)), "bin", "gofmt"), nil
}

func gofmtStep() (string, error) {
	bin, err := gofmtPath()
	if err != nil {
		return "", err
	}
	out, err := exec.Command(bin, "-l", ".").CombinedOutput()
	if err != nil {
		return string(out), err
	}
	if files := strings.TrimSpace(string(out)); files != "" {
		return files, fmt.Errorf("unformatted files (run gofmt -w .)")
	}
	return "", nil
}

// previousBaseline writes the baseline at ref to a temp file. It returns an
// empty path when the ref exists but has no baseline yet (bootstrap).
func previousBaseline(ref string) (string, func(), error) {
	noop := func() {}
	if err := exec.Command("git", "rev-parse", "--verify", "--quiet", ref+"^{commit}").Run(); err != nil {
		return "", noop, fmt.Errorf("base ref %q not found (fetch it, or pass -base-ref none)", ref)
	}
	path := baselinePath
	if err := exec.Command("git", "cat-file", "-e", ref+":"+path).Run(); err != nil {
		path = legacyBaselinePath
		if err := exec.Command("git", "cat-file", "-e", ref+":"+path).Run(); err != nil {
			return "", noop, nil
		}
	}
	b, err := exec.Command("git", "show", ref+":"+path).Output()
	if err != nil {
		return "", noop, fmt.Errorf("read %s at %s: %w", path, ref, err)
	}
	f, err := os.CreateTemp("", "prev-baseline-*.list")
	if err != nil {
		return "", noop, err
	}
	cleanup := func() { os.Remove(f.Name()) }
	if _, err := f.Write(b); err != nil {
		f.Close()
		cleanup()
		return "", noop, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", noop, err
	}
	return f.Name(), cleanup, nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.TrimRight(s, "\n")
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func gitHeadCommit() string {
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func writeEvidence(path string, ev Evidence) error {
	b, err := json.MarshalIndent(ev, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, b, 0o644)
}

// rulecheckArgs returns the go arguments for the rulecheck step and the
// previous baseline path (empty if none). With a real base ref it adds
// -prev <baseline at ref>; the returned cleanup removes that temp file.
// Informational lines go to w.
func rulecheckArgs(baseRef string, w io.Writer) ([]string, string, func(), error) {
	args := []string{"run", "./scripts/go/rulecheck"}
	if baseRef == "none" {
		fmt.Fprintln(w, "[INFO] baseline freeze check disabled (-base-ref none)")
		return args, "", func() {}, nil
	}
	prev, cleanup, err := previousBaseline(baseRef)
	if err != nil {
		return nil, "", cleanup, err
	}
	if prev == "" {
		fmt.Fprintf(w, "[INFO] %s has no %s: freeze check skipped (bootstrap)\n", baseRef, baselinePath)
		return args, "", cleanup, nil
	}
	return append(args, "-prev", prev), prev, cleanup, nil
}

// prepareBaseRulecheck 는 PR 이 검사기 자체를 약화해 자기 변경을 통과시키는 우회를
// 막기 위해, 기준 브랜치(ref)의 scripts/go/rulecheck 를 임시 디렉터리로 꺼내
// 현재 작업 트리를 -root 로 다시 검사하는 단계를 준비한다.
// ref 가 "none" 이거나 rulecheck Go 파일이 없으면 (nil, noop, nil) 을 반환한다.
func prepareBaseRulecheck(repoRoot, ref, prevBaseline, coverageProfile string, w io.Writer) (func() (string, error), func(), error) {
	noop := func() {}
	if ref == "none" {
		return nil, noop, nil
	}
	if err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", ref+"^{commit}").Run(); err != nil {
		return nil, noop, fmt.Errorf("base ref %q not found (fetch it, or pass -base-ref none)", ref)
	}
	out, err := exec.Command("git", "-C", repoRoot, "ls-tree", "--name-only", ref, "scripts/go/rulecheck/").Output()
	if err != nil {
		return nil, noop, fmt.Errorf("list scripts/go/rulecheck at %s: %w", ref, err)
	}
	var goFiles []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		name := filepath.Base(strings.TrimSpace(line))
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			goFiles = append(goFiles, name)
		}
	}
	if len(goFiles) == 0 {
		fmt.Fprintf(w, "[INFO] %s has no scripts/go/rulecheck: basecheck skipped (bootstrap)\n", ref)
		return nil, noop, nil
	}
	tmpDir, err := os.MkdirTemp("", "base-rulecheck-*")
	if err != nil {
		return nil, noop, err
	}
	cleanup := func() { os.RemoveAll(tmpDir) }

	modBytes, err := exec.Command("git", "-C", repoRoot, "show", ref+":go.mod").Output()
	if err != nil {
		cleanup()
		return nil, noop, fmt.Errorf("read go.mod at %s: %w", ref, err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), modBytes, 0o600); err != nil {
		cleanup()
		return nil, noop, err
	}
	rcDir := filepath.Join(tmpDir, "scripts", "go", "rulecheck")
	if err := os.MkdirAll(rcDir, 0o755); err != nil {
		cleanup()
		return nil, noop, err
	}
	for _, name := range goFiles {
		b, err := exec.Command("git", "-C", repoRoot, "show", ref+":scripts/go/rulecheck/"+name).Output()
		if err != nil {
			cleanup()
			return nil, noop, fmt.Errorf("read scripts/go/rulecheck/%s at %s: %w", name, ref, err)
		}
		if err := os.WriteFile(filepath.Join(rcDir, name), b, 0o600); err != nil {
			cleanup()
			return nil, noop, err
		}
	}

	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		cleanup()
		return nil, noop, err
	}
	runArgs := []string{"run", "./scripts/go/rulecheck", "-root", absRoot, "-baseline", filepath.Join(absRoot, baselinePath)}
	if prevBaseline != "" {
		runArgs = append(runArgs, "-prev", prevBaseline)
	}
	env := offlineEnv()
	runner := func() (string, error) {
		cmd := exec.Command("go", runArgs...)
		cmd.Dir = tmpDir
		cmd.Env = env
		b, err := cmd.CombinedOutput()
		if err != nil || coverageProfile == "" || !slices.Contains(goFiles, "coverage.go") {
			return string(b), err
		}
		coverageCmd := exec.Command("go", "run", "./scripts/go/rulecheck", "-coverage-profile", coverageProfile)
		coverageCmd.Dir = tmpDir
		coverageCmd.Env = env
		checked, err := coverageCmd.CombinedOutput()
		return string(b) + string(checked), err
	}
	return runner, cleanup, nil
}

// buildSteps returns the gate steps in execution order.
func buildSteps(rulecheck []string, baseCheck func() (string, error), skipTest, skipMutation bool, coverageProfile string) []step {
	env := offlineEnv()
	steps := []step{
		{"gofmt", gofmtStep},
		{"vet", command(env, "go", "vet", "./...")},
		{"build", command(offlineEnv("CGO_ENABLED=0"), "go", "build", "./...")},
	}
	if !skipTest {
		steps = append(steps,
			step{"test", command(env, "go", "test", "-count=1", "-coverpkg=./...", "-coverprofile="+coverageProfile, "./...")},
			step{"coverage", command(env, "go", "run", "./scripts/go/rulecheck", "-coverage-profile", coverageProfile)},
		)
	}
	steps = append(steps, step{"rulecheck", command(env, "go", rulecheck...)})
	if baseCheck != nil {
		steps = append(steps, step{"basecheck", baseCheck})
	}
	if !skipMutation {
		steps = append(steps, step{"mutation", command(env, "go", "run", "./scripts/go/rulecheck/mutation")})
	}
	return steps
}

// passSummary is the one-line summary printed for a passing step.
func passSummary(name, out string) string {
	if name == "coverage" {
		return strings.ReplaceAll(strings.TrimSpace(out), "\n", " | ")
	}
	if name == "rulecheck" || name == "basecheck" || name == "mutation" {
		return tail(out, 1)
	}
	return "ok"
}

// runSteps runs every step (a failure does not stop the rest), prints one
// line per step to w and reports whether any step failed.
func runSteps(steps []step, w io.Writer) ([]StepResult, bool) {
	failed := false
	results := make([]StepResult, 0, len(steps))
	for _, s := range steps {
		start := time.Now()
		out, err := s.run()
		durMs := time.Since(start).Milliseconds()
		if err != nil {
			failed = true
			fmt.Fprintf(w, "[FAIL] %-9s : %v\n", s.name, err)
			if t := tail(out, 15); t != "" {
				fmt.Fprintln(w, t)
			}
			results = append(results, StepResult{
				Name:       s.name,
				Status:     "FAIL",
				DurationMs: durMs,
				Summary:    err.Error(),
			})
			continue
		}
		summary := passSummary(s.name, out)
		fmt.Fprintf(w, "[PASS] %-9s : %s\n", s.name, summary)
		results = append(results, StepResult{
			Name:       s.name,
			Status:     "PASS",
			DurationMs: durMs,
			Summary:    summary,
		})
	}
	return results, failed
}

// newEvidence assembles the audit record for a finished run.
func newEvidence(commit, goVersion, baseRef string, results []StepResult, failed bool) Evidence {
	ev := Evidence{
		SchemaVersion: evidenceVersion,
		Commit:        commit,
		GoVersion:     goVersion,
		BaseRef:       baseRef,
		Status:        "PASS",
		ExitCode:      0,
		Steps:         results,
	}
	if failed {
		ev.Status = "FAIL"
		ev.ExitCode = 1
	}
	return ev
}

func main() { os.Exit(run()) }

// Only implicit local builds can fall back. CI and explicit refs stay strict.
func defaultBase() string {
	const remote = "origin/main"
	if os.Getenv("CI") != "" || exec.Command("git", "show-ref", "--verify", "--quiet", "refs/remotes/origin/main").Run() == nil {
		return remote
	}
	const local = "refs/heads/main"
	if exec.Command("git", "show-ref", "--verify", "--quiet", local).Run() == nil {
		return local
	}
	return remote
}

func run() int {
	baseRef := flag.String("base-ref", defaultBase(), "git ref whose baseline the current baseline must not grow beyond; 'none' disables")
	skipTest := flag.Bool("skip-test", false, "skip go test ./...")
	skipMutation := flag.Bool("skip-mutation", false, "skip the rulecheck mutation eval")
	evidencePath := flag.String("evidence", "", "write JSON audit evidence to this path")
	flag.Parse()
	if *baseRef == "refs/heads/main" {
		fmt.Println("[INFO] baseline: refs/heads/main (local)")
	}

	rcArgs, prevBaseline, cleanup, err := rulecheckArgs(*baseRef, os.Stdout)
	defer cleanup()
	if err != nil {
		fmt.Printf("[FAIL] base-ref  : %v\n", err)
		fmt.Println("\n결과: 실패 단계 있음")
		return 1
	}

	var profile string
	if !*skipTest {
		coverageDir, err := os.MkdirTemp("", "narak-coverage-")
		if err != nil {
			fmt.Fprintln(os.Stderr, "buildcheck:", err)
			return 1
		}
		defer os.RemoveAll(coverageDir)
		profile = filepath.Join(coverageDir, "coverage.out")
	}

	baseCheck, baseCleanup, err := prepareBaseRulecheck(".", *baseRef, prevBaseline, profile, os.Stdout)
	defer baseCleanup()
	if err != nil {
		fmt.Printf("[FAIL] basecheck : %v\n", err)
		fmt.Println("\n결과: 실패 단계 있음")
		return 1
	}

	results, failed := runSteps(buildSteps(rcArgs, baseCheck, *skipTest, *skipMutation, profile), os.Stdout)

	if *evidencePath != "" {
		ev := newEvidence(gitHeadCommit(), runtime.Version(), *baseRef, results, failed)
		if err := writeEvidence(*evidencePath, ev); err != nil {
			fmt.Printf("[FAIL] evidence  : %v\n", err)
			return 1
		}
	}

	if failed {
		fmt.Println("\n결과: 실패 단계 있음")
		return 1
	}
	fmt.Println("\n결과: 모두 통과")
	return 0
}
