package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/docir"
)

// validateOutputPaths checks that -log and -manifest paths don't collide with
// any input file, accounting for symlinks, hardlinks, and path aliases.
func validateOutputPaths(logPath, manifestPath string, inputs []convertInput) error {
	type output struct {
		abs  string
		info os.FileInfo
	}
	var outputs []output
	existing := false
	for _, p := range []string{logPath, manifestPath} {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		info, err := os.Stat(p)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil && info.IsDir() {
			return fmt.Errorf("output path is a directory: %s", p)
		}

		for _, o := range outputs {
			if o.abs == abs || (info != nil && o.info != nil && os.SameFile(info, o.info)) {
				return fmt.Errorf("log and manifest refer to the same file: %s", p)
			}
		}

		existing = existing || info != nil
		outputs = append(outputs, output{abs, info})
	}
	if !existing {
		return nil
	}
	for _, in := range inputs {
		inInfo, err := os.Stat(in.full)
		if err != nil {
			return err
		}
		for _, out := range outputs {
			if out.info != nil && os.SameFile(inInfo, out.info) {
				return fmt.Errorf("input %s is same file as output %s", in.full, out.abs)
			}
		}
	}
	return nil
}

func checkOutputNames(files []convertInput, opts convertOpts) error {
	seen := make(map[string]string)

	add := func(path, owner string) error {
		if path == "" {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		key := strings.ToLower(abs)
		if prev, ok := seen[key]; ok {
			return fmt.Errorf("path %q conflicts between %q and %q", path, owner, prev)
		}
		seen[key] = owner
		return nil
	}

	if err := add(opts.manifest, "manifest"); err != nil {
		return err
	}
	if err := add(opts.logPath, "log"); err != nil {
		return err
	}

	for _, f := range files {
		if err := add(f.full, f.full); err != nil {
			return err
		}
	}
	stems := make(map[string]string)
	for _, f := range files {
		out := formattedOutPath(docir.MarkdownOutPath(f.full, opts.outDir), opts.format)
		if err := add(out, f.full); err != nil {
			return err
		}
		if opts.images {
			base := filepath.Base(f.full)
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			key := strings.ToLower(filepath.Join(filepath.Dir(out), stem))
			if prev, ok := stems[key]; ok {
				return fmt.Errorf("image output collision between %q and %q", prev, f.full)
			}
			stems[key] = f.full
		}
	}
	return nil
}
