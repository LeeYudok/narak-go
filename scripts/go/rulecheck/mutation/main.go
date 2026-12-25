// Command mutation 은 rulecheck 평가기 자체를 검증한다(eval-driven-pae L6).
//
// rulecheck 패키지를 임시 디렉터리에 복사하고, check.go·coverage.go의 안전 장치를 하나씩
// 망가뜨린 변이(mutant)마다 자체 테스트를 실행한다. 테스트가 실패해야 변이가
// 잡힌 것(KILLED)이다.
//
// Fail-Closed:
//   - 변이 전 원본 테스트가 통과하지 않으면 실패한다(그 상태에선 모든 변이가 거짓으로 잡힌다).
//   - 변이 대상 문자열이 지정된 파일에 정확히 한 번 나오지 않으면 실패한다.
//   - 살아남은 변이(SURVIVED)가 하나라도 있으면 실패한다.
//
// 사용: go run ./scripts/go/rulecheck/mutation [-pkg scripts/go/rulecheck]
// 종료 코드: 0 전부 KILLED, 1 생존 변이 있음, 2 실행 불능
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type mutant struct {
	id     string
	desc   string
	target string
	repl   string
}

func mutants() []mutant {
	return []mutant{
		{"M01", "adapter area dropped",
			"case \"internal/convertmcp\", \"internal/filedel\", \"internal/gitea\":\n\t\treturn AreaAdapter",
			"case \"__none__\":\n\t\treturn AreaAdapter"},
		{"M02", "unknown directory classified as tool",
			"\treturn AreaCore\n}\n\nfunc coreImports", "\treturn AreaTool\n}\n\nfunc coreImports"},
		{"M03", "every import treated as std",
			"return first != \"narak\" && !strings.Contains(first, \".\")", "return true"},
		{"M04", "core allows every std import",
			"\t\tif coreImports()[imp] {", "\t\tif true {"},
		{"M05", "adapter allows every std import",
			"\t\tif adapterImports()[imp] {", "\t\tif true {"},
		{"M06", "cgo ignored in test files",
			"\t\t\tif imp == \"C\" {\n\t\t\t\tcol.add", "\t\t\tif imp == \"C\" && !isTest {\n\t\t\t\tcol.add"},
		{"M07", "methods named init flagged",
			"ok && fn.Recv == nil && fn.Name.Name == \"init\"", "ok && fn.Name.Name == \"init\""},
		{"M08", "init checked in test files",
			"\t\tif !isTest {\n\t\t\tfor _, decl", "\t\tif true {\n\t\t\tfor _, decl"},
		{"M09", "testdata not skipped",
			"name == \".git\" || name == \"testdata\" ||", "name == \".git\" ||"},
		{"M10", "go.mod require ignored",
			"if len(fields) > 0 && fields[0] == \"require\" {", "if false {"},
		{"M11", "parse error swallowed",
			"\t\t\treturn fmt.Errorf(\"parse %s: %w\", rel, err)", "\t\t\treturn nil"},
		{"M12", "findings not sorted",
			"\tsort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })\n", ""},
		{"M13", "occurrences not counted",
			"\t\tprev.Count++\n", ""},
		{"M14", "baseline reason optional",
			"if !found || strings.TrimSpace(reason) == \"\" {", "if false {"},
		{"M15", "duplicate baseline entry allowed",
			"\t\tif _, dup := allowed[key]; dup {", "\t\tif false {"},
		{"M16", "zero count allowed",
			"\t\t\tif n < 1 {", "\t\t\tif false {"},
		{"M17", "finding outside baseline accepted",
			"\t\tcase !ok:\n\t\t\trep.New = append(rep.New, f.Line())", "\t\tcase false:\n\t\t\trep.New = append(rep.New, f.Line())"},
		{"M18", "count above allowed accepted",
			"\t\tcase f.Count > limit:", "\t\tcase false:"},
		{"M19", "vanished baseline entry not stale",
			"\t\tcase !ok:\n\t\t\trep.Stale", "\t\tcase false:\n\t\t\trep.Stale"},
		{"M20", "lowered count not stale",
			"\t\tcase got < limit:", "\t\tcase false:"},
		{"M21", "added baseline entry not grown",
			"\t\t\tcase !ok:\n\t\t\t\trep.Grown", "\t\t\tcase false:\n\t\t\t\trep.Grown"},
		{"M22", "raised count not grown",
			"\t\t\tcase limit > before:", "\t\t\tcase false:"},
		{"M23", "previous baseline error swallowed",
			"\t\t\treturn Report{}, fmt.Errorf(\"previous %w\", err)", "\t\t\treturn rep, nil"},
		{"M24", "Passed ignores stale and grown",
			"return len(r.New) == 0 && len(r.Stale) == 0 && len(r.Grown) == 0", "return len(r.New) == 0"},
		{"M25", "any type name ignored",
			"if x.Name == \"any\" && !yield() {", "if false {"},
		{"M26", "generic constraints counted",
			"\t\t\tif !typeParams[x] {", "\t\t\tif true {"},
		{"M27", "nested func types counted twice",
			"\t\t\tcase *ast.FuncType, *ast.StructType, *ast.InterfaceType:\n\t\t\t\treturn false\n", ""},
		{"M28", "empty interface ignored",
			"if core && (x.Methods == nil || len(x.Methods.List) == 0) {", "if false {"},
		{"M29", "every type switch treated as xml-only",
			"func xmlOnlySwitch(ts *ast.TypeSwitchStmt) bool {\n", "func xmlOnlySwitch(ts *ast.TypeSwitchStmt) bool {\n\treturn true\n"},
		{"M30", "pointer xml cases rejected",
			"\t\t\tif star, ok := e.(*ast.StarExpr); ok {\n\t\t\t\te = star.X\n\t\t\t}\n", ""},
		{"M31", "panic ignored",
			"\t\t\t\tcase \"panic\":\n\t\t\t\t\tcol.add(RuleNoPanic, rel, \"panic\")", "\t\t\t\tcase \"panic\":"},
		{"M32", "tool area checked by syntax rules",
			"\tif area == AreaTool {\n\t\treturn\n\t}\n\tcore := area == AreaCore", "\tcore := area == AreaCore"},
		{"M33", "R5 applied to adapters",
			"\tcore := area == AreaCore", "\tcore := area != AreaTool"},
		{"M34", "error text equality ignored",
			"if (x.Op == token.EQL || x.Op == token.NEQ) && (isErrorCall(x.X) || isErrorCall(x.Y)) {", "if false {"},
		{"M35", "strings call on error text ignored",
			"\t\t\tif isErrTextCall(x) {", "\t\t\tif false {"},
		{"M36", "single nil return flagged",
			"\tif len(results) < 2 {", "\tif len(results) < 1 {"},
		{"M37", "non-nil results treated as nil",
			"\t\tif !ok || id.Name != \"nil\" {", "\t\tif !ok {"},
		{"M38", "any conversion ignored",
			"\t\t\t\tcase \"any\":\n\t\t\t\t\tcountAny(id) // conversion any(x)", "\t\t\t\tcase \"any\":"},
		{"M39", "make/new type argument ignored",
			"\t\t\t\t\t\tcountAny(x.Args[0])", "\t\t\t\t\t\t_ = x.Args[0]"},
		{"M40", "@rules mismatch accepted",
			"\tif !sameRules(cur.Rules) {", "\tif false {"},
		{"M41", "undeclared rule entry accepted",
			"\t\tif bl.Rules == nil || !bl.Rules[Rule(fields[0])] {", "\t\tif false {"},
		{"M42", "new-rule exemption applied to declared rules",
			"\t\t\tif !prev.Rules[Rule(rule)] {", "\t\t\tif true {"},
		{"M43", "missing @rules accepted",
			"\tif bl.Rules == nil {\n\t\treturn Baseline{}, fmt.Errorf(\"baseline: missing @rules line\")", "\tif false {\n\t\treturn Baseline{}, fmt.Errorf(\"baseline: missing @rules line\")"},
		{"M44", "duplicate @rules accepted",
			"\t\t\tif bl.Rules != nil {", "\t\t\tif false {"},
		{"M45", "extra declared rules accepted",
			"\tif len(declared) != len(impl) {\n\t\treturn false\n\t}\n", ""},
	}
}

// goDirective returns the last "go " line of a go.mod file.
func goDirective(goMod string) (string, error) {
	goLine := ""
	for line := range strings.SplitSeq(goMod, "\n") {
		if strings.HasPrefix(line, "go ") {
			goLine = line
		}
	}
	if goLine == "" {
		return "", fmt.Errorf("go.mod has no go directive")
	}
	return goLine, nil
}

// applyMutant replaces m.target in check with m.repl. The target must occur
// exactly once, so a stale mutant list fails instead of silently mutating
// nothing or the wrong spot.
func applyMutant(check string, m mutant) (string, error) {
	if n := strings.Count(check, m.target); n != 1 {
		return "", fmt.Errorf("%s: target found %d times in the source file (want 1); update the mutant list", m.id, n)
	}
	return strings.Replace(check, m.target, m.repl, 1), nil
}

// goTest runs the self-tests in dir. TestRepoConforms needs the real repository
// and is skipped; the remaining tests use synthetic trees.
func goTest(dir string) (bool, string) {
	cmd := exec.Command("go", "test", "-count=1", "-skip", "TestRepoConforms", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func run(pkg string) (int, error) {
	files := []string{"check.go", "main.go", "coverage.go", "check_test.go", "coverage_test.go"}
	src := map[string][]byte{}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(pkg, f))
		if err != nil {
			return 2, err
		}
		src[f] = b
	}
	goMod, err := os.ReadFile("go.mod")
	if err != nil {
		return 2, fmt.Errorf("run from the repository root: %w", err)
	}
	goLine, err := goDirective(string(goMod))
	if err != nil {
		return 2, err
	}

	work, err := os.MkdirTemp("", "rulecheck-mutation-")
	if err != nil {
		return 2, err
	}
	defer os.RemoveAll(work)
	write := func(name string, b []byte) error {
		return os.WriteFile(filepath.Join(work, name), b, 0o600)
	}
	if err := write("go.mod", []byte("module rulecheckmutation\n\n"+goLine+"\n")); err != nil {
		return 2, err
	}
	for _, f := range files {
		if err := write(f, src[f]); err != nil {
			return 2, err
		}
	}

	if ok, out := goTest(work); !ok {
		return 2, fmt.Errorf("unmutated self-tests fail; fix them first:\n%s", out)
	}

	checkMutants := mutants()
	coverageMutants := []mutant{
		{"C01", "duplicate blocks discard previous execution", `prev.covered || fields[2] == "1"`, `fields[2] == "1"`},
		{"C02", "coverage can pass below its floor", `counts.covered*1000 >= counts.total*floor`, `counts.covered*1000+counts.total >= counts.total*floor`},
		{"C03", "missing coverage area does not fail", `counts.total == 0`, `counts.total < 0`},
	}
	killed := 0
	for _, entry := range []struct {
		file      string
		mutations []mutant
	}{{"check.go", checkMutants}, {"coverage.go", coverageMutants}} {
		for _, m := range entry.mutations {
			mutated, err := applyMutant(string(src[entry.file]), m)
			if err != nil {
				return 2, err
			}
			if err := write(entry.file, []byte(mutated)); err != nil {
				return 2, err
			}
			if ok, _ := goTest(work); ok {
				fmt.Printf("SURVIVED %s: %s\n", m.id, m.desc)
				continue
			}
			killed++
			fmt.Printf("KILLED   %s: %s\n", m.id, m.desc)
		}
		if err := write(entry.file, src[entry.file]); err != nil {
			return 2, err
		}
	}
	total := len(checkMutants) + len(coverageMutants)
	fmt.Printf("\nmutation score: %d/%d\n", killed, total)
	if killed != total {
		return 1, nil
	}

	return 0, nil
}

func main() {
	pkg := flag.String("pkg", filepath.Join("scripts", "go", "rulecheck"), "rulecheck package directory, relative to the repository root")
	flag.Parse()
	code, err := run(*pkg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mutation: ERROR:", err)
	}
	os.Exit(code)
}
