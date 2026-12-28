package convertmcp

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPAE_ConvertMCP_CallLog_Spec pins #27: every tools/call writes one JSON
// line to the injected log writer (never to the JSON-RPC output) with the
// time, tool, path argument, result, elapsed ms and error. Other argument
// values and document text are not logged.
func TestPAE_ConvertMCP_CallLog_Spec(t *testing.T) {
	root := t.TempDir()
	calls := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"convert_pdf","arguments":{"path":"없는_파일.pdf","out_dir":"secret-out"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"no_such_tool","arguments":{"path":"x.pdf"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":"bad"}`,
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`,
	}
	var in, out, logBuf bytes.Buffer
	for _, c := range calls {
		in.WriteString(c + "\n")
	}
	if err := NewServer(root, "", &logBuf).Run(&in, &out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(out.String(), `"tool":`) {
		t.Fatalf("log line leaked into the JSON-RPC output:\n%s", out.String())
	}
	lines := strings.Split(strings.TrimRight(logBuf.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("log lines = %d, want 3 (ping is not a tool call):\n%s", len(lines), logBuf.String())
	}
	want := []struct{ tool, path, result, errPrefix string }{
		{"convert_pdf", "없는_파일.pdf", "fail", ""},
		{"no_such_tool", "x.pdf", "fail", "unknown tool: no_such_tool"},
		{"", "", "fail", "invalid tools/call params"},
	}
	for i, l := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("line %d %q: %v", i, l, err)
		}
		if _, err := time.ParseInLocation(logTsLayout, rec["ts"].(string), time.Local); err != nil {
			t.Errorf("line %d ts: %v", i, err)
		}
		if _, ok := rec["elapsed_ms"].(float64); !ok {
			t.Errorf("line %d: elapsed_ms missing", i)
		}
		w := want[i]
		if rec["tool"] != w.tool || rec["path"] != w.path || rec["result"] != w.result {
			t.Errorf("line %d = %s, want %+v", i, l, w)
		}
		errText, _ := rec["error"].(string)
		if errText == "" || !strings.HasPrefix(errText, w.errPrefix) {
			t.Errorf("line %d error = %q, want prefix %q", i, errText, w.errPrefix)
		}
		if strings.Contains(l, "secret-out") {
			t.Errorf("line %d logs a non-path argument: %s", i, l)
		}
	}
}

// TestConvertMCPCallLogOK checks the ok line of a successful call and that
// the converted document text stays out of the log.
func TestConvertMCPCallLogOK(t *testing.T) {
	root := t.TempDir()
	const body = "로그에 남으면 안 되는 문서 본문"
	src := filepath.Join(root, "note.txt")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	s := NewServer(root, "", &logBuf)
	s.tools["echo_path"] = toolSpec{name: "echo_path", run: func(a map[string]any) (any, error) {
		return map[string]any{"markdown": body}, nil
	}}
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_path","arguments":{"path":"note.txt"}}}` + "\n")
	if err := s.Run(in, io.Discard); err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &rec); err != nil {
		t.Fatalf("log %q: %v", logBuf.String(), err)
	}
	if rec["tool"] != "echo_path" || rec["path"] != "note.txt" || rec["result"] != "ok" {
		t.Fatalf("log = %s", logBuf.String())
	}
	if _, has := rec["error"]; has {
		t.Fatalf("ok line carries an error: %s", logBuf.String())
	}
	if strings.Contains(logBuf.String(), body) {
		t.Fatalf("document text leaked into the log: %s", logBuf.String())
	}
}
