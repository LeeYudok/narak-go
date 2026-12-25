package filedel

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fileResponse struct {
	ID     string
	Result struct {
		IsError bool
		Content []struct{ Text string }
	}
	Error *struct{ Code int }
}

func TestFileToolsOverStdio(t *testing.T) {
	root := filepath.Join(t.TempDir(), "allowed")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report.md", "../outside.md", "folder/child.txt"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	requests := `
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":"list","method":"tools/list"}
{"jsonrpc":"2.0","id":"before","method":"tools/call","params":{"name":"file_exists","arguments":{"path":"report.md"}}}
{"jsonrpc":"2.0","id":"delete","method":"tools/call","params":{"name":"file_delete","arguments":{"path":"report.md"}}}
{"jsonrpc":"2.0","id":"after","method":"tools/call","params":{"name":"file_exists","arguments":{"path":"report.md"}}}
{"jsonrpc":"2.0","id":"directory","method":"tools/call","params":{"name":"file_delete","arguments":{"path":"folder"}}}
{"jsonrpc":"2.0","id":"recursive","method":"tools/call","params":{"name":"file_delete","arguments":{"path":"folder","recursive":true}}}
{"jsonrpc":"2.0","id":"outside","method":"tools/call","params":{"name":"file_delete","arguments":{"path":"../outside.md"}}}
{"jsonrpc":"2.0","id":"missing","method":"tools/call","params":{"name":"file_delete","arguments":{"path":"report.md"}}}
{"jsonrpc":"2.0","id":"empty","method":"tools/call","params":{"name":"file_delete","arguments":{}}}
`
	var out bytes.Buffer
	if err := NewServer(root).Run(strings.NewReader(requests), &out); err != nil {
		t.Fatal(err)
	}
	decode := json.NewDecoder(&out)
	var list struct {
		ID     string
		Result struct{ Tools []struct{ Name string } }
	}
	if err := decode.Decode(&list); err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool)
	for _, tool := range list.Result.Tools {
		names[tool.Name] = true
	}
	if list.ID != "list" || len(names) != 2 || !names["file_delete"] || !names["file_exists"] {
		t.Fatalf("tool listing = %+v", list)
	}
	for _, tc := range []struct {
		id, field string
		isError   bool
		want      bool
	}{
		{"before", "exists", false, true},
		{"delete", "directory", false, false},
		{"after", "exists", false, false},
		{"directory", "", true, false},
		{"recursive", "directory", false, true},
		{"outside", "", true, false},
		{"missing", "", true, false},
		{"empty", "", true, false},
	} {
		var res fileResponse
		if err := decode.Decode(&res); err != nil {
			t.Fatalf("%s: %v", tc.id, err)
		}
		if res.ID != tc.id || res.Error != nil || res.Result.IsError != tc.isError || len(res.Result.Content) != 1 {
			t.Fatalf("%s: unexpected response %+v", tc.id, res)
		}
		if tc.field != "" {
			var record map[string]json.RawMessage
			if err := json.Unmarshal([]byte(res.Result.Content[0].Text), &record); err != nil {
				t.Fatal(err)
			}
			var got bool
			if err := json.Unmarshal(record[tc.field], &got); err != nil || got != tc.want {
				t.Errorf("%s: %s = %v, %v, want %v", tc.id, tc.field, got, err, tc.want)
			}
		}
	}
	if err := decode.Decode(new(fileResponse)); err != io.EOF {
		t.Errorf("unexpected extra responses: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "folder")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("recursive deletion left folder: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "..", "outside.md")); err != nil || string(b) != "test" {
		t.Errorf("outside file = %q, %v", b, err)
	}
}

func TestServerProtocolErrors(t *testing.T) {
	for _, tc := range []struct {
		input string
		code  int
	}{
		{`{`, errParseError},
		{`{"jsonrpc":"2.0","id":"x","method":"other"}`, errMethodNotFound},
		{`{"jsonrpc":"2.0","id":"x","method":"tools/call","params":[]}`, errInvalidParams},
		{`{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"other"}}`, errInvalidParams},
	} {
		var out bytes.Buffer
		if err := NewServer(t.TempDir()).Run(strings.NewReader(tc.input), &out); err != nil {
			t.Fatal(err)
		}
		var res fileResponse
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.Error == nil || res.Error.Code != tc.code {
			t.Errorf("input %q returned %q, %v, want error %d", tc.input, out.String(), err, tc.code)
		}
	}
}
