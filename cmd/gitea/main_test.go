package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"narak/cmd/internal/testhttp"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupGitCredentialConfig(t *testing.T, username string, authenticated bool) string {
	t.Helper()
	dir := t.TempDir()
	mockProof := ""
	script := fmt.Sprintf("f() { printf '%%s=%%s\\n' username %q", username)
	if authenticated {
		mockProof = filepath.Base(dir)
		script += fmt.Sprintf("; printf '%%s=%%s\\n' password %q", mockProof)
	}
	cfg := filepath.Join(dir, "gitconfig")
	content := fmt.Sprintf("[credential]\n\thelper =\n\thelper = %q\n", "!"+script+"; }; f")
	if err := os.WriteFile(cfg, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	return mockProof
}

func TestRunGiteaCreateIssueAndErrors(t *testing.T) {
	var gotPath, gotUser, gotPass, gotTitle, gotBody string
	statusCode := http.StatusCreated
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUser, gotPass, _ = r.BasicAuth()
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotTitle = r.FormValue("title")
		gotBody = r.FormValue("body")
		if statusCode >= 400 {
			http.Error(w, "server failure", statusCode)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   42,
			"title":    gotTitle,
			"state":    "open",
			"html_url": "http://" + r.Host + "/" + gotUser + "/narak/issues/42",
		})
	}))
	defer srv.Close()

	t.Run("creates issue with credential username and inline body", func(t *testing.T) {
		proof := setupGitCredentialConfig(t, "giteabot", true)
		statusCode = http.StatusCreated

		var stdout, stderr bytes.Buffer
		err := run([]string{
			"-server", srv.URL,
			"-repo", "narak",
			"-title", "한글 이슈 제목",
			"-body", "본문 내용",
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if gotPath != "/api/v1/repos/giteabot/narak/issues" {
			t.Errorf("path = %q, want /api/v1/repos/giteabot/narak/issues", gotPath)
		}
		if gotUser != "giteabot" || gotPass != proof {
			t.Errorf("unexpected Basic Auth for user %q", gotUser)
		}
		if gotTitle != "한글 이슈 제목" || gotBody != "본문 내용" {
			t.Errorf("form = (%q, %q)", gotTitle, gotBody)
		}
		out := stdout.String()
		if !strings.Contains(out, "#42  한글 이슈 제목") || !strings.Contains(out, "state: open") {
			t.Errorf("stdout = %q", out)
		}
	})

	t.Run("creates issue with explicit owner and body-file", func(t *testing.T) {
		setupGitCredentialConfig(t, "ignored", true)
		statusCode = http.StatusCreated
		bodyFile := filepath.Join(t.TempDir(), "body.txt")
		if err := os.WriteFile(bodyFile, []byte("파일 본문\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		err := run([]string{
			"-server", srv.URL,
			"-owner", "custom-owner",
			"-repo", "narak",
			"-title", "파일 이슈",
			"-body-file", bodyFile,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if gotPath != "/api/v1/repos/custom-owner/narak/issues" {
			t.Errorf("path = %q, want custom-owner path", gotPath)
		}
		if gotUser != "custom-owner" || gotBody != "파일 본문" {
			t.Errorf("user=%q body=%q", gotUser, gotBody)
		}
	})

	t.Run("server error propagates", func(t *testing.T) {
		setupGitCredentialConfig(t, "u", true)
		statusCode = http.StatusInternalServerError
		var stdout, stderr bytes.Buffer
		err := run([]string{"-server", srv.URL, "-repo", "narak", "-title", "t"}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
			t.Errorf("err = %v, want HTTP 500", err)
		}
	})

	t.Run("missing password in credential fails", func(t *testing.T) {
		setupGitCredentialConfig(t, "u", false)
		var stdout, stderr bytes.Buffer
		err := run([]string{"-server", srv.URL, "-repo", "narak", "-title", "t"}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "credential 조회 실패") {
			t.Errorf("err = %v, want credential lookup error", err)
		}
	})

	t.Run("missing server fails before credential lookup", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"-repo", "r", "-title", "t"}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "-server 는 필수") {
			t.Errorf("err = %v, want missing server error", err)
		}
	})

	t.Run("argument and body validation errors", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		cases := []struct {
			name string
			args []string
		}{
			{"invalid flag", []string{"-bad-flag"}},
			{"missing repo", []string{"-title", "t"}},
			{"missing title", []string{"-repo", "r"}},
			{"both body and body-file", []string{"-server", srv.URL, "-repo", "r", "-title", "t", "-body", "a", "-body-file", "b"}},
			{"missing body-file", []string{"-server", srv.URL, "-repo", "r", "-title", "t", "-body-file", filepath.Join(t.TempDir(), "nope.txt")}},
			{"invalid server url", []string{"-server", "://bad-url", "-repo", "r", "-title", "t"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stdout.Reset()
				stderr.Reset()
				if err := run(tc.args, &stdout, &stderr); err == nil {
					t.Errorf("expected error for args %v", tc.args)
				}
			})
		}
	})
}
