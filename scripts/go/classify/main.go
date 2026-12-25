// Command classify 는 cmd/classify(파일 자동분류 CLI) 를 실행하는 편의 래퍼다.
// 인자를 그대로 전달한다. 예: go run ./scripts/go/classify -in D:\data\docs\00_unclassified
package main

import (
	"os"
	"os/exec"
)

// goArgs returns the go command line that runs cmd/classify with args.
func goArgs(args []string) []string {
	return append([]string{"run", "./cmd/classify"}, args...)
}

func main() {
	cmd := exec.Command("go", goArgs(os.Args[1:])...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}
