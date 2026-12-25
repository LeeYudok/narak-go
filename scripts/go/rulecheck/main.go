// Command rulecheck 는 AGENTS.md 의 기계 판정 가능한 규칙을 저장소 전체에 대해 검사한다.
//
//	R1 go.mod 에 require 없음 (§1)
//	R2 import "C" 없음 (§1)
//	R3 패키지 영역(core/adapter/tool)별 표준 라이브러리 허용 목록 (§1.1)
//	R4 비테스트 파일에 func init() 없음 (§2.6)
//	R5 core: any·interface{} 타입, xml.* 외 type switch 없음 (§2.4)
//	R6 core·adapter: panic 없음 (§2.2)
//	R8 core·adapter: err.Error() 문자열 비교 없음 (§2.2)
//	R9 core·adapter: 결과가 전부 nil 인 return 없음 (§2.3)
//
// 기존 위반은 baseline.list 에 사유와 함께 승인 목록으로 둔다(개수는 "xN").
// baseline 밖의 위반, 허용 개수 초과, 더는 발생하지 않거나 개수가 줄어든
// baseline 항목이 있으면 실패한다(Fail-Closed). -prev 를 주면 그 baseline 보다
// 항목이 늘거나 허용 개수가 커져도 실패한다(baseline 동결).
// 같은 입력이면 항상 같은 순서로 출력한다.
//
// 사용: go run ./scripts/go/rulecheck [-root .] [-baseline <file>] [-prev <file>]
// 종료 코드: 0 PASS, 1 FAIL, 2 검사 불능(파싱·입력 오류)
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	root := flag.String("root", ".", "repository root")
	baseline := flag.String("baseline", "", "baseline file (default <root>/scripts/go/rulecheck/baseline.list)")
	prev := flag.String("prev", "", "previous baseline; fail if the current baseline grew relative to it")
	profile := flag.String("coverage-profile", "", "check a Go set-mode coverage profile by repository area")
	flag.Parse()
	if *profile != "" {
		os.Exit(executeCoverage(*profile, os.Stdout, os.Stderr))
	}

	if code := execute(*root, *baseline, *prev, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

// defaultBaseline returns baseline, or the in-repo default when it is empty.
func defaultBaseline(root, baseline string) string {
	if baseline != "" {
		return baseline
	}
	return filepath.Join(root, "scripts", "go", "rulecheck", "baseline.list")
}

// execute runs the check, prints the report and returns the exit code:
// 0 PASS, 1 FAIL, 2 the check could not run.
func execute(root, baseline, prev string, stdout, stderr io.Writer) int {
	rep, err := Check(root, defaultBaseline(root, baseline), prev)
	if err != nil {
		fmt.Fprintln(stderr, "rulecheck: ERROR:", err)
		return 2
	}
	for _, line := range rep.New {
		fmt.Fprintln(stdout, "NEW   ", line)
	}
	for _, line := range rep.Stale {
		fmt.Fprintln(stdout, "STALE ", line)
	}
	for _, line := range rep.Grown {
		fmt.Fprintln(stdout, "GROWN ", line, "- baseline is frozen; fix the code or change the allowlist in check.go")
	}
	status := "PASS"
	if !rep.Passed() {
		status = "FAIL"
	}
	fmt.Fprintf(stdout, "rulecheck: %s files=%d new=%d accepted=%d stale=%d grown=%d\n",
		status, rep.Files, len(rep.New), len(rep.Accepted), len(rep.Stale), len(rep.Grown))
	if !rep.Passed() {
		return 1
	}
	return 0
}
