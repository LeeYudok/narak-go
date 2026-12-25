package main

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPAE_NK_PartialFailurePreservesOutput_Spec(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	writeLogFixtures(t, in)
	previous := filepath.Join(out, "cut.hwp.md")
	if err := os.WriteFile(previous, []byte("old Markdown"), 0o600); err != nil {
		t.Fatal(err)
	}

	logPath := filepath.Join(out, "run.jsonl")
	cmd := exec.Command("go", "run", ".", "-j", "2", "-v", "-log", logPath, "-o", out, in)
	output, err := cmd.CombinedOutput()
	var status *exec.ExitError
	if !errors.As(err, &status) || status.ExitCode() != 1 {
		t.Fatalf("process exit = %v, want 1:\n%s", err, output)
	}
	records := readLog(t, logPath)
	if len(records) != 4 {
		t.Fatalf("records = %+v, want three files and a summary", records)
	}
	sum := records[3]
	if sum.Total != 3 || sum.OK != 1 || sum.Warn != 1 || sum.Fail != 1 {
		t.Fatalf("summary = %+v", sum)
	}
	for _, part := range []string{"total=3 ok=1 warn=1 fail=1", "broken.hwp", "cut.hwp", "ok.txt"} {
		if !strings.Contains(string(output), part) {
			t.Errorf("stderr did not include %q:\n%s", part, output)
		}
	}
	for _, record := range records[:3] {
		if record.Status == statusFail && (record.Error == "" || !strings.Contains(string(output), record.Error)) {
			t.Errorf("failure differs between JSONL and stderr: %+v", record)
		}
	}
	if got, err := os.ReadFile(previous); err != nil || string(got) != "old Markdown" {
		t.Fatalf("old output = %q, %v", got, err)
	}
	temps, err := filepath.Glob(filepath.Join(out, ".nk-*"))
	if err != nil || len(temps) != 0 {
		t.Fatalf("temporary outputs = %v, %v", temps, err)
	}
}

func TestPAE_NK_ArchiveFailureDoesNotSkipLaterMembers_Spec(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	file, err := os.Create(filepath.Join(dir, "batch.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	for _, fixture := range []struct{ name, body string }{
		{"a.txt", " \n"},
		{"b.txt", "good content"},
	} {
		w, err := z.Create(fixture.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, fixture.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runConvert([]string{"-r", "-o", out, file.Name()}); err == nil {
		t.Fatal("expected a partial archive failure")
	}
	if data, err := os.ReadFile(filepath.Join(out, "b.txt.md")); err != nil || string(data) != "good content\n" {
		t.Fatalf("later archive member = %q, %v", data, err)
	}
}
