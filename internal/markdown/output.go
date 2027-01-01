package markdown

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/docir"
)

// ConvertFileWithOutput stages a conversion and its post-processing before
// publishing the primary file. attach, which may be nil, adds document content
// the converter leaves out (such as extracted images) to the staged Markdown;
// it runs before the blank check, so a document that has only pictures is not
// blank. prepare receives the staged Markdown path and returns the path of the
// primary output in the same staging directory.
func ConvertFileWithOutput(path, outDir string, pdfImages bool, attach func(string) error, prepare func(string) (string, error)) (Report, error) {
	r, err := Probe(path)
	rep := Report{Format: r.Format, ExtMismatch: r.ExtMismatch}
	if r.ExtMismatch {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("detect: content is %s, extension %s",
			r.Format, strings.ToLower(filepath.Ext(path))))
	}
	if err != nil {
		return rep, err
	}
	destination := filepath.Dir(docir.MarkdownOutPath(path, outDir))
	stage, err := os.MkdirTemp(destination, ".nk-output-*")
	if err != nil {
		return rep, fmt.Errorf("stage output: %w", err)
	}
	defer os.RemoveAll(stage)

	if err := convertAs(path, stage, r.Format, pdfImages, &rep); err != nil {
		return rep, err
	}
	mdPath := docir.MarkdownOutPath(path, stage)
	if attach != nil {
		if err := attach(mdPath); err != nil {
			return rep, err
		}
	}
	if err := checkOutput(mdPath); err != nil {
		return rep, err
	}
	primary, err := prepare(mdPath)
	if err != nil {
		return rep, err
	}
	if filepath.Dir(primary) != filepath.Clean(stage) {
		return rep, fmt.Errorf("primary output must be in the staging directory")
	}
	final := filepath.Join(destination, filepath.Base(primary))
	err = publishOutput(primary, final, func() error {
		return publishAssets(stage, destination, primary)
	})
	return rep, err
}

func publishAssets(stage, destination, primary string) error {
	return filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == stage || path == primary {
			return err
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		return os.Rename(path, dest)
	})
}

// publishOutput closes the sibling temporary file before replacement. The
// destination is never removed or truncated to make the replacement work.
func publishOutput(source, destination string, beforeReplace func() error) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	current, err := os.Lstat(destination)
	switch {
	case err == nil:
		if !current.Mode().IsRegular() {
			return fmt.Errorf("replace output %s: %w", destination, fs.ErrInvalid)
		}
		mode = current.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".nk-write-*")
	if err != nil {
		return fmt.Errorf("create temporary output: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := io.Copy(tmp, input)
	if writeErr == nil {
		writeErr = tmp.Chmod(mode)
	}
	closeErr := tmp.Close()
	if writeErr != nil {
		return fmt.Errorf("write temporary output: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close temporary output: %w", closeErr)
	}
	if err := beforeReplace(); err != nil {
		return fmt.Errorf("publish output assets: %w", err)
	}
	if err := os.Rename(tmp.Name(), destination); err != nil {
		return fmt.Errorf("replace output: %w", err)
	}
	return nil
}
