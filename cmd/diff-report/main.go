package main

// diff-report는 변환 전·후 결과(output-md)를 git diff로 비교해 리포트를 만든다.
// git에 커밋된 baseline(HEAD)과 워킹트리(재변환 결과)를 대조해, 어떤 파일이
// 어떻게 바뀌었는지 파일 단위 통계로 정리해 _diff-report.md 로 남긴다.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type change struct {
	status  string // M / A / D
	path    string // 저장소 기준 상대 경로 (repo path, "output-md/..." 형태)
	added   int
	deleted int
}

func main() {
	if code := runCLI(os.Args[1:], os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func runCLI(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("diff-report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("out", "output-md", "비교할 출력 폴더(저장소 기준)")
	report := fs.String("report", "", "리포트 파일 경로(기본: <out>/_diff-report.md)")
	base := fs.String("base", "HEAD", "이전(baseline) git rev")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := run(*outDir, *report, *base); err != nil {
		fmt.Fprintln(stderr, "diff-report:", err)
		return 1
	}
	return 0
}

func run(outDir, report, base string) error {
	root, err := gitTop(outDir)
	if err != nil {
		return err
	}
	if report == "" {
		report = filepath.Join(root, outDir, "_diff-report.md")
	}
	rel := filepath.ToSlash(outDir) + "/"

	changes, err := collectChanges(base, rel)
	if err != nil {
		return err
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].status != changes[j].status {
			return changes[i].status < changes[j].status
		}
		return changes[i].path < changes[j].path
	})

	if err := os.MkdirAll(filepath.Dir(report), 0o755); err != nil {
		return err
	}
	return os.WriteFile(report, []byte(buildReport(changes, rel, base)), 0o644)
}

// gitTop returns the repository root absolute path.
func gitTop(outDir string) (string, error) {
	git := exec.Command("git", "-C", outDir, "rev-parse", "--show-toplevel")
	b, err := git.Output()
	if err != nil {
		return "", fmt.Errorf("저장소 확인 실패: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// collectChanges runs git diff scoped to the output directory and returns the
// file-level status list (M/A/D) plus per-file add/delete counts.
func collectChanges(base, rel string) ([]change, error) {
	// --name-status 로 M/A/D 상태를 확정한다.
	nb, err := exec.Command("git", "-c", "core.quotepath=false", "diff", "--name-status", base, "--", rel).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-status 실행 실패: %w", err)
	}
	status := map[string]string{}
	var order []string
	for _, ln := range strings.Split(string(nb), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		fields := strings.Fields(ln)
		s := fields[0]
		p := fields[len(fields)-1]
		if s == "R" || s == "C" {
			// rename/copy: 원본과 대상을 모두 표시, 대상 기준
			if len(fields) >= 3 {
				status[fields[2]] = s
				order = append(order, fields[2])
			}
			continue
		}
		status[p] = s
		order = append(order, p)
	}

	// --numstat 로 삽입/삭제 라인 수를 얻는다.
	db, err := exec.Command("git", "-c", "core.quotepath=false", "diff", "--numstat", base, "--", rel).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --numstat 실행 실패: %w", err)
	}
	counts := map[string][2]int{}
	for _, ln := range strings.Split(string(db), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		parts := strings.Split(ln, "\t")
		if len(parts) != 3 {
			continue
		}
		a, _ := strconv.Atoi(parts[0])
		d, _ := strconv.Atoi(parts[1])
		counts[parts[2]] = [2]int{a, d}
	}

	changes := make([]change, 0, len(order))
	for _, p := range order {
		if p == "" || !strings.HasPrefix(p, rel) {
			continue
		}
		c := change{status: status[p], path: p}
		if n, ok := counts[p]; ok {
			c.added, c.deleted = n[0], n[1]
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// buildReport renders the markdown report body.
func buildReport(changes []change, rel, base string) string {
	var b strings.Builder
	b.WriteString("# narak 변환 전·후 비교 리포트\n")
	fmt.Fprintf(&b, "- 기준(이전): `%s` (%s)\n", rel, base)
	fmt.Fprintf(&b, "- 변경 파일: **%d**\n", len(changes))

	add, del := totals(changes)
	fmt.Fprintf(&b, "- 합계: 삽입 **%d**, 삭제 **%d**\n\n", add, del)

	if len(changes) == 0 {
		b.WriteString("변경 사항 없음.\n\n")
		return b.String()
	}

	b.WriteString("## 변경 파일 요약\n\n")
	b.WriteString("| 상태 | 파일 | 삽입 | 삭제 |\n|---|---|---:|---:|\n")
	for _, c := range changes {
		b.WriteString(fmt.Sprintf("| %s | `%s` | %d | %d |\n", c.status, c.path, c.added, c.deleted))
	}
	b.WriteString("\n")
	return b.String()
}

func totals(changes []change) (add, del int) {
	for _, c := range changes {
		add += c.added
		del += c.deleted
	}
	return
}
