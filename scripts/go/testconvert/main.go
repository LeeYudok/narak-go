// Command testconvert 는 narak 의 PDF/HWP/HWPX 추출 및 Markdown 생성을 검증하는
// 포커스 파이프라인이다. 지정 포맷 폴더의 샘플을 순회해 변환하고, 출력 서브폴더에
// <파일>.<확장자>.md/er 마커를 남긴 뒤 누락(.md+.er 합 == 지원 입력 수)을 포맷별로
// 검증한다. 표준 라이브러리만 사용한다.
//
// 사용: go run ./scripts/go/testconvert [-root samples-docs] [-out output-md] [-formats pdf,hwp,hwpx]
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"narak/internal/detect"
	"narak/internal/markdown"
)

type out struct {
	format                string
	ok, fail, skip, total int
	miss                  []string
	msgs                  []string
}

func main() {
	root := flag.String("root", "samples-docs", "샘플 루트")
	outDir := flag.String("out", "output-md", "변환 출력 루트")
	formatsArg := flag.String("formats", "pdf,hwp,hwpx", "검증할 포맷 폴더명(쉼표 구분)")
	flag.Parse()

	if !run(os.Stdout, *root, *outDir, *formatsArg) {
		os.Exit(1)
	}
	fmt.Println("\n결과: 모든 포맷 변환 정상 (실패 마커 없음)")
}

// formats splits the -formats value into folder names, dropping blanks.
func formats(arg string) []string {
	var r []string
	for _, f := range strings.Split(arg, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		r = append(r, f)
	}
	return r
}

// run converts every format folder under root into outDir/<format>, prints
// the per-format and grand totals to w and reports whether all succeeded.
func run(w io.Writer, root, outDir, formatsArg string) bool {
	failed := false
	var grand out
	grand.format = "합계"
	for _, f := range formats(formatsArg) {
		subOut := filepath.Join(outDir, f)
		_ = os.MkdirAll(subOut, 0o755)
		o := runFolder(w, filepath.Join(root, f), subOut, f)
		printOut(w, o)
		grand.ok += o.ok
		grand.fail += o.fail
		grand.skip += o.skip
		grand.total += o.total
		grand.miss = append(grand.miss, o.miss...)
		grand.msgs = append(grand.msgs, o.msgs...)
		if o.fail > 0 || len(o.miss) > 0 {
			failed = true
		}
	}
	// 누락 검증 검사(중복 방지를 위해 miss 를 집계에서 제외해 합계 출력)
	grand.miss = dedup(grand.miss)
	printGrand(w, grand)
	return !failed
}

// runFolder 는 srcDir(포맷 폴더)의 지원 확장자 파일을 subOut 으로 변환한다.
func runFolder(w io.Writer, srcDir, subOut, name string) out {
	o := out{format: name}
	if st, err := os.Stat(srcDir); err != nil || !st.IsDir() {
		fmt.Fprintf(w, "  (%s 폴더 없음/부재: %s)\n", name, srcDir)
		return o
	}
	ents, _ := os.ReadDir(srcDir)
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		full := filepath.Join(srcDir, e.Name())
		if !markdown.Supported(full) {
			o.skip++
			continue
		}
		o.total++
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, n := range names {
		full := filepath.Join(srcDir, n)
		mdName := outName(full, ".md")
		errName := outName(full, ".er")
		if cerr := markdown.ConvertFile(full, subOut); cerr != nil {
			msg := cerr.Error()
			if isFasoo(full) {
				msg = "FasooSecure DRM 래퍼(본문 아님) - " + msg
			}
			_ = os.Remove(filepath.Join(subOut, mdName))
			_ = os.WriteFile(filepath.Join(subOut, errName), []byte(msg+"\n"), 0o644)
			o.fail++
			o.msgs = append(o.msgs, n+": "+msg)
		} else {
			_ = os.Remove(filepath.Join(subOut, errName))
			o.ok++
		}
	}
	// 누락 검증: .md + .er 합이 지원 입력 수와 일치하지 않으면 누락 보고
	md := 0
	er := 0
	if ents2, err := os.ReadDir(subOut); err == nil {
		for _, e := range ents2 {
			switch {
			case strings.HasSuffix(e.Name(), ".md"):
				md++
			case strings.HasSuffix(e.Name(), ".er"):
				er++
			}
		}
	}
	if md+er < o.total {
		o.miss = append(o.miss, fmt.Sprintf("%s: 마커 합계 %d < 지원 입력 %d", name, md+er, o.total))
	}
	return o
}

// outName 은 소스 경로의 출력 마커 파일명(<파일>.<확장자>.md)을 돌려준다.
func outName(full, suffix string) string {
	base := filepath.Base(full)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return stem + ext + suffix
}

// isFasoo 는 DRM 래퍼(Fasoo/DRMONE) 여부를 매직바이트로 판별한다.
func isFasoo(path string) bool {
	t, err := detect.FromFile(path)
	if err != nil {
		return false
	}
	return t == detect.FasooDRM || t == detect.DRMONE
}

func printOut(w io.Writer, o out) {
	fmt.Fprintf(w, "\n[%s] 지원 입력 %d = 성공 %d + 실패 %d (건너뜀 %d)\n",
		o.format, o.total, o.ok, o.fail, o.skip)
	for _, m := range o.miss {
		fmt.Fprintf(w, "  누락! %s\n", m)
	}
	if o.fail > 0 {
		fmt.Fprintln(w, "  실패 원인:")
		for _, m := range o.msgs {
			fmt.Fprintf(w, "    - %s\n", m)
		}
	}
}

func printGrand(w io.Writer, g out) {
	fmt.Fprintf(w, "\n========== 합계 ==========\n")
	fmt.Fprintf(w, "전체 지원 입력 %d = 성공 %d + 실패 %d\n", g.total, g.ok, g.fail)
	if len(g.miss) > 0 {
		fmt.Fprintf(w, "누락: %d건\n", len(g.miss))
		for _, m := range g.miss {
			fmt.Fprintf(w, "  - %s\n", m)
		}
	} else {
		fmt.Fprintf(w, "누락 없음 (마커 합계가 지원 입력과 일치)\n")
	}
}

func dedup(s []string) []string {
	seen := map[string]bool{}
	var r []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			r = append(r, x)
		}
	}
	return r
}
