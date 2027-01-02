package main

import (
	"path/filepath"
	"testing"
)

func TestComposePressAndMinutesFixtures(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"press", "minutes"} {
		t.Run(name, func(t *testing.T) {
			specPath := filepath.Join("testdata", "compose", name+".json")
			for _, ext := range []string{".hwpx", ".hwp"} {
				out := filepath.Join(dir, name+ext)
				if err := runCompose([]string{"-spec", specPath, "-o", out}); err != nil {
					t.Fatalf("runCompose(%s%s): %v", name, ext, err)
				}
				if err := runValidate([]string{out}); err != nil {
					t.Fatalf("runValidate(%s%s): %v", name, ext, err)
				}
			}
		})
	}
}
