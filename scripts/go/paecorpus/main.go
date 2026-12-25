// Command paecorpus checks reviewed Markdown expectations for local HWP and HWPX files.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"narak"
)

func main() {
	root := flag.String("root", "", "directory containing HWP/HWPX documents and <filename>.want.md expectations")
	flag.Parse()
	if *root == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := checkCorpus(*root, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func checkCorpus(root string, out io.Writer) error {
	var checked, failed int
	var elapsed time.Duration
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !entry.Type().IsRegular() || (ext != ".hwp" && ext != ".hwpx") {
			return nil
		}
		checked++
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		duration, err := checkDocument(path)
		elapsed += duration
		if err != nil {
			failed++
			fmt.Fprintf(out, "[FAIL] %s: %v\n", rel, err)
			return nil
		}
		fmt.Fprintf(out, "[PASS] %s (%s)\n", rel, duration.Round(time.Microsecond))
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk corpus: %w", err)
	}
	if checked == 0 {
		return errors.New("corpus contains no HWP/HWPX documents")
	}
	fmt.Fprintf(out, "Corpus: %d passed, %d failed, conversion time %s\n", checked-failed, failed, elapsed.Round(time.Microsecond))
	if failed > 0 {
		return fmt.Errorf("%d corpus checks failed", failed)
	}
	return nil
}

func checkDocument(path string) (time.Duration, error) {
	wantPath := path + ".want.md"
	want, err := os.ReadFile(wantPath)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", filepath.Base(wantPath), err)
	}
	start := time.Now()
	got, err := narak.ToMarkdown(path)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, err
	}
	// Editors may add a final newline or use CRLF for the expectation file.
	expected := normalizeMarkdown(string(want))
	actual := normalizeMarkdown(got)
	if actual != expected {
		offset := 0
		for offset < min(len(actual), len(expected)) && actual[offset] == expected[offset] {
			offset++
		}
		line := strings.Count(expected[:offset], "\n") + 1
		return elapsed, fmt.Errorf("%s differs at line %d (byte %d)", filepath.Base(wantPath), line, offset+1)
	}
	return elapsed, nil
}

func normalizeMarkdown(markdown string) string {
	return strings.TrimSuffix(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
}
