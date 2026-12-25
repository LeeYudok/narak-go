package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"narak/internal/classify"
	"narak/internal/classify/logwriter"
)

// Command classify-watch polls the unclassified input folder every interval,
// routes any files found into per-format folders under the output root, and
// writes a date-partitioned log file for analysis. It exits cleanly on Ctrl+C.
func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr, nil); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdout, stderr io.Writer, stopCh <-chan os.Signal) int {
	fs := flag.NewFlagSet("classify-watch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", defaultInputDir, "분류할 파일이 놓인 입력 폴더")
	out := fs.String("out", defaultOutputDir, "포맷별 분류 폴더를 만들 출력 루트")
	rulesPath := fs.String("rules", defaultRulesPath, "분류 규칙 JSON 경로")
	interval := fs.Duration("interval", 10*time.Second, "감시 주기 (예: 10s, 30s, 1m)")
	once := fs.Bool("once", false, "폴링 대신 딱 한 번 분류하고 종료")
	workers := fs.Int("workers", runtime.NumCPU(), "병렬 분류 고루틴 수. 1 이하면 순차")
	logDir := fs.String("log", defaultLogDir, "로그 파일 폴더 (날짜별 파일 기록). 비우면 파일 기록 없이 콘솔만")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	rules := classify.LoadRulesOrFallback(*rulesPath)

	var lw *logwriter.Writer
	if *logDir != "" {
		w, err := logwriter.New(*logDir)
		if err != nil {
			fmt.Fprintf(stderr, "로그 초기화 실패: %v\n", err)
			return 1
		}
		lw = w
		defer lw.Close()
	}

	// log is a convenience writer: if lw is nil it logs to stdout only.
	logf := func(format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		fmt.Fprintf(stdout, "%s\n", msg)
		if lw != nil {
			_ = lw.Write(msg)
		}
	}

	runOnce := func() {
		report, err := classify.ClassifyDirR(*in, *out, rules, *workers)
		if len(report) > 0 {
			logf("분류 %d건", len(report))
			for _, name := range report {
				logf("  · %s", name)
			}
		}
		if err != nil {
			logf("분류 오류: %v", err)
		}
	}

	if *once {
		runOnce()
		if lw != nil {
			logf("1회 실행 완료")
		}
		return 0
	}

	logf("감시 시작: in=%s out=%s 주기=%s log=%s (Ctrl+C로 종료)", *in, *out, interval, *logDir)

	stop := stopCh
	if stop == nil {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(sig)
		stop = sig
	}

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			runOnce()
		case <-stop:
			logf("감시 종료")
			return 0
		}
	}
}

const (
	defaultInputDir  = `D:\data\docs\00_unclassified`
	defaultOutputDir = `D:\data\docs`
	defaultRulesPath = `D:\data\docs\rules.json`
	defaultLogDir    = `D:\swlog\classify`
)
