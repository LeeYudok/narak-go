package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"narak/internal/convertmcp"
)

func main() {
	if code := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp-convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", "", "문서 접근을 허용할 최상위 디렉토리(기본: 현재 작업 디렉토리)")
	unlockTool := fs.String("unlock-tool", "", "DRM(Fasoo) 해제 실행 파일 경로(기본: 해제하지 않음)")
	version := fs.Bool("version", false, "버전 출력 후 종료")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *version {
		fmt.Fprintf(stdout, "mcp-convert %s (MCP %s)\n", "0.1.0", "2025-06-18")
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

	// stdout 은 JSON-RPC 전용이다. 도구 호출 로그는 stderr 로 보낸다.
	srv := convertmcp.NewServer(*root, *unlockTool, stderr)
	if err := srv.Run(stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "mcp-convert: %v\n", err)
		return 1
	}
	return 0
}
