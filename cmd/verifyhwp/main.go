package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/hwp/verify"
)

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verifyhwp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mdDir := fs.String("md", "D:\\tmp\\pi\\hwp-batchcheck", "folder with narak .md outputs")
	haDir := fs.String("hangle", "D:\\tmp\\pi\\hangle-raw", "folder with Hangul clipboard .hangle.txt files")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	mdByBase := map[string]string{}
	_ = filepath.WalkDir(*mdDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".md") {
			return nil
		}
		base := strings.TrimSuffix(name, ".md")
		base = strings.TrimSuffix(base, filepath.Ext(base))
		mdByBase[base] = p
		return nil
	})

	type row struct {
		base        string
		ok          bool
		missing     int
		missingList []string
	}
	var rows []row
	matched := 0
	totalOK := 0

	_ = filepath.WalkDir(*haDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".hangle.txt") {
			return nil
		}
		base := strings.TrimSuffix(name, ".hangle.txt")
		hangleBytes, err := os.ReadFile(p)
		if err != nil {
			rows = append(rows, row{base, false, -1, nil})
			return nil
		}
		mdPath, ok := mdByBase[base]
		if !ok {
			rows = append(rows, row{base, false, -1, nil})
			return nil
		}
		mdBytes, err := os.ReadFile(mdPath)
		if err != nil {
			rows = append(rows, row{base, false, -1, nil})
			return nil
		}
		res := verify.Compare(strings.Split(string(mdBytes), "\n"), string(hangleBytes))
		matched++
		if res.OK {
			totalOK++
		}
		rows = append(rows, row{base, res.OK, len(res.Missing), res.Missing})
		return nil
	})

	fmt.Fprintf(stdout, "=== verifyhwp: matched=%d OK=%d ===\n", matched, totalOK)
	for _, r := range rows {
		status := "OK"
		if !r.ok {
			if r.missing < 0 {
				status = "NO-MATCH/MISSING-FILE"
			} else {
				status = fmt.Sprintf("FAIL(missing=%d): %v", r.missing, r.missingList)
			}
		}
		fmt.Fprintf(stdout, "%-60s %s\n", r.base, status)
	}
	return 0
}
