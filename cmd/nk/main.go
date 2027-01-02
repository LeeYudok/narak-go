package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"narak"
	"narak/internal/markdown"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "convert", "c":
		err = runConvert(os.Args[2:])
	case "classify", "f":
		err = runClassify(os.Args[2:])
	case "detect", "d":
		err = runDetect(os.Args[2:])
	case "check", "k":
		err = runCheck(os.Args[2:])
	case "edit":
		err = runEdit(os.Args[2:])
	case "compose":
		err = runCompose(os.Args[2:])
	case "preview":
		err = runPreview(os.Args[2:])
	case "validate":
		err = runValidate(os.Args[2:])
	case "version", "--version":
		fmt.Printf("nk %s\n", narak.Version())
		return
	case "help", "-h", "--help":
		printUsage()
		return
	default:
		err = runConvert(os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "nk:", err)
		os.Exit(1)
	}
}

func convert(arg, outDir string, workers int) error {
	info, err := os.Stat(arg)
	if err != nil {
		return fmt.Errorf(`stat %s: %w`, arg, err)
	}
	if info.IsDir() {
		return convertDir(arg, outDir, workers)
	}
	if err := markdown.ConvertFile(arg, outDir); err != nil {
		return fmt.Errorf(`convert %s: %w`, arg, err)
	}
	fmt.Println(`converted`, arg)
	return nil
}

// convertible reports whether a file name carries one of the formats narak
// can render to markdown. The extension set lives in markdown.Supported.
func convertible(name string) bool {
	return markdown.Supported(name)
}

func convertDir(dir, outDir string, workers int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf(`read dir %s: %w`, dir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !convertible(e.Name()) {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	if len(files) == 0 {
		return nil
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	errs := make(chan error, len(files))
	for _, f := range files {
		sem <- struct{}{}
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := markdown.ConvertFile(path, outDir); err != nil {
				errs <- fmt.Errorf(`convert %s: %w`, path, err)
				return
			}
			fmt.Println(`converted`, path)
		}(f)
	}
	wg.Wait()
	close(errs)
	nErr := 0
	for err := range errs {
		fmt.Fprintln(os.Stderr, `skip:`, err)
		nErr++
	}
	fmt.Printf(`done: %d converted, %d skipped\n`, len(files)-nErr, nErr)
	return nil
}
