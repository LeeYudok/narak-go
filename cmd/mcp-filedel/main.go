package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"narak/internal/filedel"
)

func main() {
	if code := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp-filedel", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", "", "삭제를 허용할 최상위 디렉토리(기본: 현재 작업 디렉토리)")
	version := fs.Bool("version", false, "버전 출력 후 종료")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *version {
		fmt.Fprintf(stdout, "mcp-filedel %s (MCP %s)\n", "0.1.0", "2025-06-18")
		return 0
	}

	if *root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "현재 디렉토리 확인 실패: %v\n", err)
			return 1
		}
		*root = cwd
	}

	srv := filedel.NewServer(*root)
	if err := srv.Run(stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "mcp-filedel: %v\n", err)
		return 1
	}
	return 0
}
