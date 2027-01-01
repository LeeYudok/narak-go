package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"narak/cmd/internal/frontmatter"
)

type manifestWriter struct {
	mu    sync.Mutex
	f     *os.File
	err   error
	count int
}

func (w *manifestWriter) append(m frontmatter.Meta) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	enc := json.NewEncoder(w.f)
	if err := enc.Encode(m); err != nil {
		w.err = err
		return err
	}
	w.count++
	return nil
}

// Publish successful rows together. Keep the previous index if none succeeded.
func runWithManifest(path string, run func(*manifestWriter) error) error {
	if path == "" {
		return run(nil)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".manifest-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	w := &manifestWriter{f: tmp}
	runErr := run(w)
	closeErr := tmp.Close()

	if w.err != nil || closeErr != nil {
		return errors.Join(runErr, w.err, closeErr)
	}
	if w.count > 0 {
		if err := os.Rename(tmp.Name(), path); err != nil {
			return errors.Join(runErr, err)
		}
	}
	return runErr
}
