package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("forced stdin error") }

func TestRunMCPConvert(t *testing.T) {
	t.Run("version flag prints version", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-version"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout.String(), "mcp-convert 0.1.0 (MCP 2025-06-18)") {
			t.Errorf("stdout = %q", stdout.String())
		}
	})

	t.Run("serves initialize and tools/list over stdio with explicit root", func(t *testing.T) {
		root := t.TempDir()
		req := strings.Join([]string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		}, "\n") + "\n"

		var stdout, stderr bytes.Buffer
		code := run([]string{"-root", root}, strings.NewReader(req), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("got %d JSON-RPC responses, want 2:\n%s", len(lines), stdout.String())
		}
		var initResp, toolsResp map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
			t.Fatalf("unmarshal initialize response: %v", err)
		}
		if err := json.Unmarshal([]byte(lines[1]), &toolsResp); err != nil {
			t.Fatalf("unmarshal tools/list response: %v", err)
		}
		if !strings.Contains(lines[0], `"mcp-convert"`) {
			t.Errorf("initialize response = %s, want server name mcp-convert", lines[0])
		}
		if !strings.Contains(lines[1], `"convert_pdf"`) {
			t.Errorf("tools/list response = %s, want convert_pdf tool", lines[1])
		}
	})

	t.Run("defaults root to cwd when omitted", func(t *testing.T) {
		t.Chdir(t.TempDir())
		var stdout, stderr bytes.Buffer
		code := run(nil, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"result":{}`) {
			t.Errorf("stdout = %q, want ping result", stdout.String())
		}
	})

	t.Run("stdin read error returns exit 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-root", t.TempDir()}, errReader{}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "mcp-convert:") {
			t.Errorf("code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("help and invalid flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-h"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Errorf("-h exit code = %d, want 0", code)
		}
		stderr.Reset()
		if code := run([]string{"-unknown"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
			t.Errorf("unknown flag exit code = %d, want 2", code)
		}
	})
}
