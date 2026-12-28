package convertmcp

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/xlsx"
)

// runServer 는 lines 를 개행 구분으로 Server.Run 에 입력하고, 출력된 JSON-RPC
// 응답 객체 목록을 돌려준다.
func runServer(t *testing.T, root string, lines ...string) []map[string]any {
	t.Helper()
	s := NewServer(root, "", io.Discard)
	var in, out bytes.Buffer
	for _, l := range lines {
		in.WriteString(l + "\n")
	}
	if err := s.Run(&in, &out); err != nil {
		t.Fatalf("Server.Run 오류: %v", err)
	}

	var resps []map[string]any
	for _, p := range strings.Split(out.String(), "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(p), &m); err != nil {
			t.Fatalf("응답 파싱 실패: %v (%q)", err, p)
		}
		resps = append(resps, m)
	}
	return resps
}

// TestServerInitialize 는 initialize 요청에 서버 정보가 담긴 응답을 주는지 검증한다.
func TestServerInitialize(t *testing.T) {
	resps := runServer(t, t.TempDir(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if len(resps) != 1 {
		t.Fatalf("응답 수 = %d, want 1", len(resps))
	}
	result, ok := resps[0]["result"].(map[string]any)
	if !ok {
		t.Fatalf("result 없음: %v", resps[0])
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != serverName {
		t.Errorf("serverInfo.name = %v, want %s", info["name"], serverName)
	}
	if info["version"] != serverVersion {
		t.Errorf("serverInfo.version = %v, want %s", info["version"], serverVersion)
	}
}

// TestServerPing 은 ping 에 id 를 그대로 돌려받는 빈 result 를 응답한다.
func TestServerPing(t *testing.T) {
	resps := runServer(t, t.TempDir(), `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if len(resps) != 1 {
		t.Fatalf("응답 수 = %d, want 1", len(resps))
	}
	// id 는 JSON 숫자 문자열로 2 로 보존된다.
	id, ok := resps[0]["id"].(float64)
	if !ok || int(id) != 2 {
		t.Errorf("id = %v, want 2", resps[0]["id"])
	}
	if _, ok := resps[0]["result"]; !ok {
		t.Errorf("ping result 없음: %v", resps[0])
	}
}

// TestServerToolList 는 tools/list 에 convert_pdf/convert_office 도구가 있는지 검증한다.
func TestServerToolList(t *testing.T) {
	resps := runServer(t, t.TempDir(), `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	if len(resps) != 1 {
		t.Fatalf("응답 수 = %d, want 1", len(resps))
	}
	result := resps[0]["result"].(map[string]any)
	toolsArr, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("tools 목록 없음: %v", result)
	}
	if len(toolsArr) != 2 {
		t.Errorf("도구 수 = %d, want 2", len(toolsArr))
	}
	names := map[string]bool{}
	for _, tt := range toolsArr {
		m, ok := tt.(map[string]any)
		if !ok {
			t.Fatalf("도구 항목 형식 오류: %v", tt)
		}
		names[m["name"].(string)] = true
	}
	if !names["convert_pdf"] || !names["convert_office"] {
		t.Errorf("도구 이름 누락: %v", names)
	}
}

// TestServerUnknownMethod 는 알 수 없는 메서드에 MethodNotFound 오류를 응답한다.
func TestServerUnknownMethod(t *testing.T) {
	resps := runServer(t, t.TempDir(), `{"jsonrpc":"2.0","id":9,"method":"bogus"}`)
	errobj, ok := resps[0]["error"].(map[string]any)
	if !ok {
		t.Fatalf("오류 응답 없음: %v", resps[0])
	}
	code, _ := errobj["code"].(float64)
	if int(code) != errMethodNotFound {
		t.Errorf("오류 코드 = %v, want %d", errobj["code"], errMethodNotFound)
	}
}

// TestServerCallConvertPDFMissing 는 convert_pdf 로 없는 파일을 호출하면
// isError 응답을 주는지 검증한다(변환 실패가 JSON-RPC 오류가 아닌 결과로 전달됨).
func TestServerCallConvertPDFMissing(t *testing.T) {
	root := t.TempDir()
	body := `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":` +
		`{"name":"convert_pdf","arguments":{"path":"없는_파일.pdf"}}}`
	resps := runServer(t, root, body)
	if len(resps) != 1 {
		t.Fatalf("응답 수 = %d, want 1", len(resps))
	}
	result, ok := resps[0]["result"].(map[string]any)
	if !ok {
		t.Fatalf("result 없음(JSON-RPC 오류?): %v", resps[0])
	}
	if isErr, _ := result["isError"].(bool); !isErr {
		t.Errorf("isError = %v, want true(없는 파일은 변환 실패)", result["isError"])
	}
}

func TestServerCallInvalidParams(t *testing.T) {
	for _, params := range []string{`[]`, `{"name":"unknown"}`} {
		resps := runServer(t, t.TempDir(), `{"jsonrpc":"2.0","id":"request","method":"tools/call","params":`+params+`}`)
		if len(resps) != 1 || resps[0]["id"] != "request" {
			t.Fatalf("unexpected responses: %v", resps)
		}
		body, ok := resps[0]["error"].(map[string]any)
		if !ok || body["code"] != float64(errInvalidParams) {
			t.Errorf("error = %v, want %d", body, errInvalidParams)
		}
	}
}

func TestServerCallConvertOffice(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.xlsx")
	sheet := docir.FromMarkdown("| Report |\n| --- |\n| Quarterly results |")
	data, err := (xlsx.Codec{}).Encode(sheet)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	resps := runServer(t, root, `{"jsonrpc":"2.0","id":"report","method":"tools/call","params":{"name":"convert_office","arguments":{"path":"notes.xlsx"}}}`)
	data, err = json.Marshal(resps)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []struct {
		ID     string
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal(data, &decoded); err != nil || len(decoded) != 1 {
		t.Fatalf("unexpected responses: %s (%v)", data, err)
	}
	got := decoded[0]
	if got.ID != "report" || got.Result.IsError || len(got.Result.Content) != 1 {
		t.Fatalf("unexpected response: %s", data)
	}
	if !strings.Contains(got.Result.Content[0].Text, "Quarterly results") {
		t.Errorf("tool response omitted converted content: %s", data)
	}
}
