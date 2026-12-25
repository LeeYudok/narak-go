// Command convert 는 samples-docs 의 지원 포맷 파일을 output-md 로 일괄 변환한다.
// nk 를 빌드해 실행하고, 만들어진 .md 수와 nk 가 보고한 실패를 요약한다. 표준 라이브러리만 사용.
//
// 사용: go run ./scripts/go/convert [-root samples-docs] [-out output-md] [-keep-exe]
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	root := flag.String("root", "samples-docs", "입력 샘플 폴더")
	out := flag.String("out", "output-md", "출력 폴더")
	keepExe := flag.Bool("keep-exe", false, "빌드한 nk 실행 파일을 현재 폴더에 남김")
	flag.Parse()

	if err := run(*root, *out, *keepExe); err != nil {
		fmt.Fprintln(os.Stderr, "오류:", err)
		os.Exit(1)
	}
}

func run(root, out string, keepExe bool) error {
	exe, err := exePath(keepExe)
	if err != nil {
		return err
	}

	// 1) 빌드
	if b, err := exec.Command("go", "build", "-o", exe, "./cmd/nk").CombinedOutput(); err != nil {
		return fmt.Errorf("빌드 실패: %w\n%s", err, tail(string(b), 8))
	}
	if !keepExe {
		defer os.RemoveAll(filepath.Dir(exe))
	}

	// 2) 변환: nk 는 실패가 있어도 나머지 파일을 변환하고 exit 1 로 끝난다.
	b, runErr := exec.Command(exe, "-out", out, root).CombinedOutput()
	failures := nkFailures(string(b), runErr)

	// 3) 결과 요약
	summarize(os.Stdout, root, out, failures)
	if runErr != nil {
		return fmt.Errorf("변환 실패 %d건", len(failures))
	}
	return nil
}

// nkFailures extracts the failed files from nk's output. A multi-file run
// lists one "  - <error>" line per failure; a single-file run prints one
// "nk: <error>" line. When nk failed without either, the output tail is
// the one failure.
func nkFailures(output string, runErr error) []string {
	if runErr == nil {
		return nil
	}
	var list, single []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		if rest, ok := strings.CutPrefix(line, "  - "); ok {
			list = append(list, strings.TrimSpace(rest))
		} else if rest, ok := strings.CutPrefix(line, "nk: "); ok && !strings.HasSuffix(rest, "files failed:") {
			single = append(single, strings.TrimSpace(rest))
		}
	}
	switch {
	case len(list) > 0:
		return list
	case len(single) > 0:
		return single
	}
	msg := strings.TrimSpace(tail(output, 5))
	if msg == "" {
		msg = runErr.Error()
	}
	return []string{msg}
}

// exeName is the CLI binary name, fixed to nk (AGENTS.md §3).
func exeName(goos string) string {
	if goos == "windows" {
		return "nk.exe"
	}
	return "nk"
}

// exePath returns an absolute path for the built nk binary: in the current
// directory when keepExe is set, otherwise in a fresh temporary directory
// the caller removes. The path must be absolute: since Go 1.19 exec.Command
// does not run a bare name from the current directory.
func exePath(keepExe bool) (string, error) {
	if keepExe {
		return filepath.Abs(exeName(runtime.GOOS))
	}
	dir, err := os.MkdirTemp("", "nk-convert-")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, exeName(runtime.GOOS)), nil
}

// summarize prints how many .md files out holds and the failures nk
// reported, one per line.
func summarize(w io.Writer, root, out string, failures []string) {
	fmt.Fprintf(w, "변환 결과: %s -> %s\n", root, out)
	fmt.Fprintf(w, "  .md 파일: %d, 실패: %d\n", countMD(out), len(failures))
	for _, f := range failures {
		fmt.Fprintf(w, "  - %s\n", f)
	}
}

// countMD counts the .md files directly in dir; a missing dir counts 0.
func countMD(dir string) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			n++
		}
	}
	return n
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
