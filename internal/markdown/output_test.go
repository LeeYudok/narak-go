package markdown

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPAE_Markdown_PreservesExistingOutput_Spec(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "report.txt")
	destination := filepath.Join(dir, "report.txt.md")
	writeOutputFixture(t, source, "new document")
	writeOutputFixture(t, destination, "old document")

	writeFailure := errors.New("simulated write failure")
	_, err := ConvertFileWithOutput(source, dir, true, nil, func(staged string) (string, error) {
		writeOutputFixture(t, staged, "partial output")
		return "", writeFailure
	})
	if !errors.Is(err, writeFailure) {
		t.Fatalf("prepare failure = %v, want %v", err, writeFailure)
	}
	checkOutputFixture(t, destination, "old document")
	checkNoOutputTemps(t, dir)

	// A directory can be opened but cannot be copied as a regular file.
	err = publishOutput(dir, destination, func() error {
		t.Fatal("publish attempted to proceed after write failure")
		return nil
	})
	if err == nil {
		t.Fatal("copying a directory must fail")
	}
	checkOutputFixture(t, destination, "old document")
	checkNoOutputTemps(t, dir)

	// Remove the sibling temp directly before rename to force a replace
	// failure on every OS while keeping the existing destination in place.
	err = publishOutput(source, destination, func() error {
		temps, err := filepath.Glob(filepath.Join(dir, ".nk-write-*"))
		if err != nil {
			return err
		}
		if len(temps) != 1 {
			t.Fatalf("sibling temporaries = %v, want one", temps)
		}
		return os.Remove(temps[0])
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replace failure = %v, want missing source", err)
	}
	checkOutputFixture(t, destination, "old document")
	checkNoOutputTemps(t, dir)

	if err := ConvertFile(source, dir); err != nil {
		t.Fatal(err)
	}
	checkOutputFixture(t, destination, "new document\n")
	checkNoOutputTemps(t, dir)
}

func TestPAE_Markdown_EmptyRetryPreservesOutput_Spec(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "report.txt")
	destination := filepath.Join(dir, "report.txt.md")
	writeOutputFixture(t, source, "  \n")
	writeOutputFixture(t, destination, "old document")
	if err := ConvertFile(source, dir); !errors.Is(err, ErrEmptyOutput) {
		t.Fatalf("conversion = %v, want empty output", err)
	}
	checkOutputFixture(t, destination, "old document")
	checkNoOutputTemps(t, dir)
}

func writeOutputFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkOutputFixture(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("output %s = %q, %v; want %q", filepath.Base(path), got, err, want)
	}
}

func checkNoOutputTemps(t *testing.T, dir string) {
	t.Helper()
	temps, err := filepath.Glob(filepath.Join(dir, ".nk-*"))
	if err != nil || len(temps) != 0 {
		t.Fatalf("temporary outputs = %v, %v", temps, err)
	}
}
