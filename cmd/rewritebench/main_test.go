package main

import (
	"bytes"
	"encoding/json"
	"narak/cmd/internal/testhttp"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunRewriteBenchEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "src.md")
	srcContent := "# 사업 검토\n\n총 예산은 120억원이며 기간은 2026-01-01 ~ 2026-12-31이다.\n\n| 항목 | 금액 |\n| --- | --- |\n| 개발비 | 120억원 |\n"
	if err := os.WriteFile(srcPath, []byte(srcContent), 0o644); err != nil {
		t.Fatal(err)
	}
	promptFile := filepath.Join(tmp, "custom.txt")
	if err := os.WriteFile(promptFile, []byte("간결한 보고서로 정리하라."), 0o644); err != nil {
		t.Fatal(err)
	}

	// Local OpenAI-compatible mock server: model "good-model" succeeds, "fail/model" returns 500.
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model == "fail/model" {
			http.Error(w, "upstream boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "# 사업 검토 보고서\n\n## 1. 개요\n\n총 예산은 120억원이고 기간은 2026-01-01 ~ 2026-12-31이다.\n\n| 항목 | 금액 |\n| --- | --- |\n| 개발비 | 120억원 |\n",
				},
			}},
		})
	}))
	defer srv.Close()

	outDir := filepath.Join(tmp, "bench-out")
	var stdout, stderr bytes.Buffer
	err := run([]string{
		"run",
		"-src", srcPath,
		"-out", outDir,
		"-url", srv.URL,
		"-models", "good-model,fail/model",
		"-prompt", "p1=report-plain",
		"-prompt", "p2=" + promptFile,
		"-j", "2",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run bench failed: %v", err)
	}

	runsBytes, err := os.ReadFile(filepath.Join(outDir, "runs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var runs []Run
	if err := json.Unmarshal(runsBytes, &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 4 {
		t.Fatalf("len(runs) = %d, want 4", len(runs))
	}
	goodMD := filepath.Join(outDir, "p1-good-model.md")
	goodHWPX := filepath.Join(outDir, "p1-good-model.hwpx")
	if _, err := os.Stat(goodMD); err != nil {
		t.Errorf("expected %s: %v", goodMD, err)
	}
	if _, err := os.Stat(goodHWPX); err != nil {
		t.Errorf("expected %s: %v", goodHWPX, err)
	}
	if !strings.Contains(stderr.String(), "good-model") || !strings.Contains(stderr.String(), "fail/model") {
		t.Errorf("stderr missing run log lines:\n%s", stderr.String())
	}

	// Create a fake writer-kr checker script that returns exit 1 with {"errors": 2}
	if runtime.GOOS == "windows" {
		t.Skip("checker script test requires POSIX bash")
	}
	checkerOK := filepath.Join(tmp, "checker_exit1.sh")
	if err := os.WriteFile(checkerOK, []byte("#!/usr/bin/env bash\necho '{\"errors\": 2}'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	jsonOut := filepath.Join(tmp, "scores.json")
	stdout.Reset()
	stderr.Reset()
	err = run([]string{
		"score",
		"-src", srcPath,
		"-checker", checkerOK,
		"-json", jsonOut,
		goodMD,
		filepath.Join(outDir, "p2-good-model.md"),
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run score failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "p1-good-model") || !strings.Contains(stdout.String(), "| 순위 |") {
		t.Errorf("score table unexpected:\n%s", stdout.String())
	}
	if _, err := os.Stat(jsonOut); err != nil {
		t.Errorf("scores.json missing: %v", err)
	}
}

func TestRunRewriteBenchErrorsAndHelpers(t *testing.T) {
	var lf listFlag
	if err := lf.Set("a=b"); err != nil {
		t.Fatal(err)
	}
	if err := lf.Set("c=d"); err != nil {
		t.Fatal(err)
	}
	if got := lf.String(); got != "a=b,c=d" {
		t.Errorf("listFlag.String() = %q, want a=b,c=d", got)
	}

	var stdout, stderr bytes.Buffer
	cases := [][]string{
		nil,
		{"unknown"},
		{"run"},
		{"run", "-src", "a.md", "-out", "o", "-url", "http://127.0.0.1:1", "-models", "m", "-prompt", "badformat"},
		{"score"},
		{"score", "-src", filepath.Join(t.TempDir(), "missing.md"), "a.md"},
	}
	for _, args := range cases {
		if err := run(args, &stdout, &stderr); err == nil {
			t.Errorf("run(%v) expected error, got nil", args)
		}
	}

	// checkWriting error cases: exit 2 failure and invalid JSON
	tmp := t.TempDir()
	badExit := filepath.Join(tmp, "exit2.sh")
	_ = os.WriteFile(badExit, []byte("#!/usr/bin/env bash\nexit 2\n"), 0o755)
	if _, err := checkWriting(badExit, "x.md"); err == nil {
		t.Error("checkWriting exit 2 expected error")
	}
	badJSON := filepath.Join(tmp, "badjson.sh")
	_ = os.WriteFile(badJSON, []byte("#!/usr/bin/env bash\necho 'not-json'\nexit 0\n"), 0o755)
	if _, err := checkWriting(badJSON, "x.md"); err == nil {
		t.Error("checkWriting invalid json expected error")
	}
}
