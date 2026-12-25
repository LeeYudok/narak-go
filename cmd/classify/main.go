// Command classify sorts files inside an input folder into per-format
// sub-folders under an output root. It detects each file by magic bytes
// (narak/internal/detect), so DRM-wrapped files (DRMONE/Fasoo SecureContainer)
// are separated from their apparent extensions (e.g. a .xlsx that is really
// DRMONE) and never mislabelled as real xlsx/pdf/etc.
//
// If the input or output folder is omitted, a default is used:
//
//	go run ./cmd/classify                # in=D:\data\docs\unclassified out=D:\data\docs
//	go run ./cmd/classify -in mydir -out outdir
//
// Files are moved copy-then-verify: the original is only removed after its
// verified copy exists in the destination, so a failure never loses a file.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"narak/internal/classify"
)

// Defaults for the input (unclassified drop folder) and the output root where
// per-format folders are created (under <out>/<OutputRoot>/...).
const (
	defaultInputDir  = `D:\data\docs\00_unclassified`
	defaultOutputDir = `D:\data\docs`
	defaultRulesPath = `D:\data\docs\rules.json`
)

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("classify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", defaultInputDir, "분류할 파일이 놓인 입력 폴더 (없으면 기본값)")
	out := fs.String("out", defaultOutputDir, "포맷별 분류 폴더를 만들 출력 루트 (없으면 기본값)")
	rulesPath := fs.String("rules", defaultRulesPath, "분류 규칙 JSON 경로 (없으면 내장 기본 규칙 사용)")
	workers := fs.Int("workers", runtime.NumCPU(), "병렬 분류에 사용할 고루틴(워커) 수. 1 이하면 순차 처리")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	rules := classify.LoadRulesOrFallback(*rulesPath)

	report, err := classify.ClassifyDirR(*in, *out, rules, *workers)
	if err != nil {
		fmt.Fprintf(stderr, "분류 오류:\n%v\n", err)
	}
	fmt.Fprintf(stdout, "분류 완료: %d 파일 이동\n출력 루트: %s\n", len(report), *out)
	for _, name := range report {
		fmt.Fprintf(stdout, "  - %s\n", name)
	}
	if err != nil {
		return 1
	}
	return 0
}
