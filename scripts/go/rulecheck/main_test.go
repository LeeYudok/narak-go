package main

import (
	"bytes"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDefaultBaseline(t *testing.T) {
	tests := []struct {
		root, baseline, want string
	}{
		{".", "", filepath.Join("scripts", "go", "rulecheck", "baseline.list")},
		{"/repo", "", filepath.Join("/repo", "scripts", "go", "rulecheck", "baseline.list")},
		{"/repo", "custom.txt", "custom.txt"},
	}
	for _, tt := range tests {
		if got := defaultBaseline(tt.root, tt.baseline); got != tt.want {
			t.Errorf("defaultBaseline(%q, %q) = %q, want %q", tt.root, tt.baseline, got, tt.want)
		}
	}
}

func TestExecute(t *testing.T) {
	const pdf = "package pdf\n\nimport \"regexp\"\n\nvar _ = regexp.QuoteMeta\n"
	const r3 = "R3 internal/pdf/p.go core regexp"
	tests := []struct {
		name      string
		edit      func(files map[string]string)
		prev      bool
		wantCode  int
		wantOut   []string // lines expected in stdout, in order
		wantErr   string   // substring expected in stderr
		noSummary bool
	}{
		{
			name:     "clean tree passes",
			edit:     func(map[string]string) {},
			wantCode: 0,
			wantOut:  []string{"rulecheck: PASS files={files} new=0 accepted=0 stale=0 grown=0"},
		},
		{
			name:     "new violation fails",
			edit:     func(f map[string]string) { f["internal/pdf/p.go"] = pdf },
			wantCode: 1,
			wantOut: []string{
				"NEW    " + r3,
				"rulecheck: FAIL files={files} new=1 accepted=0 stale=0 grown=0",
			},
		},
		{
			name: "accepted violation passes",
			edit: func(f map[string]string) {
				f["internal/pdf/p.go"] = pdf
				f["baseline.list"] = bl(r3 + " # legacy\n")
			},
			wantCode: 0,
			wantOut:  []string{"rulecheck: PASS files={files} new=0 accepted=1 stale=0 grown=0"},
		},
		{
			name:     "stale entry fails",
			edit:     func(f map[string]string) { f["baseline.list"] = bl(r3 + " # legacy\n") },
			wantCode: 1,
			wantOut: []string{
				"STALE  " + r3 + " (no longer occurs: remove)",
				"rulecheck: FAIL files={files} new=0 accepted=0 stale=1 grown=0",
			},
		},
		{
			name: "grown baseline fails",
			edit: func(f map[string]string) {
				f["internal/pdf/p.go"] = pdf
				f["baseline.list"] = bl(r3 + " # legacy\n")
				f["prev.txt"] = bl("# empty\n")
			},
			prev:     true,
			wantCode: 1,
			wantOut: []string{
				"GROWN  " + r3 + " (added) - baseline is frozen; fix the code or change the allowlist in check.go",
				"rulecheck: FAIL files={files} new=0 accepted=1 stale=0 grown=1",
			},
		},
		{
			name:      "unreadable baseline cannot run",
			edit:      func(f map[string]string) { delete(f, "baseline.list") },
			wantCode:  2,
			wantErr:   "rulecheck: ERROR:",
			noSummary: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := cleanTree()
			tt.edit(files)
			dir := writeTree(t, files)
			prev := ""
			if tt.prev {
				prev = filepath.Join(dir, "prev.txt")
			}
			// The file count comes from the checker itself; this test is
			// about how execute reports it.
			nFiles := 0
			if rep, err := Check(dir, filepath.Join(dir, "baseline.list"), prev); err == nil {
				nFiles = rep.Files
			}
			if tt.wantCode != 2 && nFiles == 0 {
				t.Fatal("Check found no files in the synthetic tree")
			}
			var stdout, stderr bytes.Buffer
			code := execute(dir, filepath.Join(dir, "baseline.list"), prev, &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stdout %q, stderr %q)", code, tt.wantCode, stdout.String(), stderr.String())
			}
			if got, want := strings.TrimSuffix(stdout.String(), "\n"), strings.ReplaceAll(strings.Join(tt.wantOut, "\n"), "{files}", strconv.Itoa(nFiles)); got != want {
				t.Errorf("stdout =\n%s\nwant\n%s", got, want)
			}
			if tt.wantErr == "" && stderr.Len() != 0 {
				t.Errorf("unexpected stderr %q", stderr.String())
			}
			if tt.wantErr != "" && !strings.Contains(stderr.String(), tt.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantErr)
			}
			if tt.noSummary && strings.Contains(stdout.String(), "rulecheck:") {
				t.Errorf("summary printed on error: %q", stdout.String())
			}
		})
	}
}

func TestExecute_DefaultBaselinePath(t *testing.T) {
	files := cleanTree()
	files["scripts/go/rulecheck/baseline.list"] = files["baseline.list"]
	delete(files, "baseline.list")
	dir := writeTree(t, files)
	var stdout, stderr bytes.Buffer
	if code := execute(dir, "", "", &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stdout %q, stderr %q)", code, stdout.String(), stderr.String())
	}
}
