package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, `usage: dump dir substr`)
		return 2
	}
	dir := args[0]
	sub := args[1]
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), `.md`) {
			continue
		}
		if !strings.Contains(e.Name(), sub) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(full)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, `====`+e.Name()+`====`)
		fmt.Fprintln(stdout, string(b))
	}
	return 0
}
