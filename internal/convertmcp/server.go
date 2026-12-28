package convertmcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	serverName    = "mcp-convert"
	serverVersion = "0.1.0"
	protoVersion  = "2025-06-18"
)

// JSON-RPC 2.0 표준 오류 코드
const (
	errParseError     = -32700
	errInvalidRequest = -32600
	errMethodNotFound = -32601
	errInvalidParams  = -32602
	errInternalError  = -32603
)

// jsonRPC 는 stdio 로 오가는 JSON-RPC 2.0 메시지의 공통 골격이다.
// ID 는 응답에 원문 그대로 되돌리기 위해 rawMessage 로 보존한다.
type jsonRPC struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Server 는 stdio 기반 MCP 문서변환(나락 narak) 서버다.
// root 는 문서 접근을 허용하는 최상위 디렉토리(allowlist)다.
// log 는 도구 호출 로그를 받는다. stdout 은 JSON-RPC 전용이므로 실행 파일은
// os.Stderr 를 넘긴다.
type Server struct {
	root  string
	tools map[string]toolSpec
	log   io.Writer
}

// NewServer 는 허용 루트 root 로 서버를 구성한다. unlockTool 은 DRM 해제 실행
// 파일이며, 비어 있으면 보호 문서를 거부한다. 도구 호출마다 log 에
// JSON 한 줄을 쓴다(callLog). 로그가 필요 없으면 io.Discard 를 넘긴다.
func NewServer(root, unlockTool string, log io.Writer) *Server {
	s := &Server{root: root, tools: map[string]toolSpec{}, log: log}
	for _, t := range tools(root, unlockTool) {
		s.tools[t.name] = t
	}
	return s
}

// Run 은 r(보통 os.Stdin)에서 줄 단위 JSON-RPC 메시지를 읽고
// w(보통 os.Stdout)로 응답을 내보낸다.
func (s *Server) Run(r io.Reader, w io.Writer) error {
	enc := json.NewEncoder(w)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		if err := s.dispatch(enc, line); err != nil {
			return err
		}
	}
	return sc.Err()
}

// dispatch 는 한 줄을 메시지로 해석하고, 요청이면 응답을, 알림이면 처리만 한다.
func (s *Server) dispatch(enc *json.Encoder, line []byte) error {
	var msg jsonRPC
	if err := json.Unmarshal(line, &msg); err != nil {
		return writeErr(enc, nil, errParseError, "유효하지 않은 JSON 메시지")
	}
	// id 가 없으면 알림(notification)이다.
	if len(msg.ID) == 0 {
		s.handleNotification(msg)
		return nil
	}
	return s.handleRequest(enc, msg)
}

// handleNotification 은 응답을 쓰지 않는 알림만 처리한다.
func (s *Server) handleNotification(msg jsonRPC) {
	if msg.Method == "notifications/initialized" {
		// 초기화 완료 통지: 추가로 할 일이 없다.
	}
}

// handleRequest 는 요청 메서드를 분기하고 결과나 오류를 응답으로 쓴다.
func (s *Server) handleRequest(enc *json.Encoder, msg jsonRPC) error {
	switch msg.Method {
	case "initialize":
		return enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"protocolVersion": protoVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    serverName,
					"version": serverVersion,
				},
			},
		})
	case "ping":
		return enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result":  map[string]any{},
		})
	case "tools/list":
		return enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"tools": s.toolList(),
			},
		})
	case "tools/call":
		return s.callTool(enc, msg)
	default:
		return writeErr(enc, msg.ID, errMethodNotFound,
			fmt.Sprintf("알 수 없는 메서드: %s", msg.Method))
	}
}

// toolList 는 tools/list 응답에 실을 도구 메타데이터 목록을 만든다.
func (s *Server) toolList() []map[string]any {
	out := make([]map[string]any, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, map[string]any{
			"name":        t.name,
			"description": t.description,
			"inputSchema": t.inputSchema,
		})
	}
	return out
}

// callLog 는 도구 호출 한 번의 로그 한 줄이다. 대상 경로는 path 인자만
// 남기고, 다른 인자 값이나 문서 본문은 남기지 않는다.
type callLog struct {
	TS        string `json:"ts"`
	Tool      string `json:"tool"`
	Path      string `json:"path"`
	Result    string `json:"result"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Error     string `json:"error,omitempty"`
}

// logTsLayout 은 로그 시각 형식(로컬 시각)이다.
const logTsLayout = "2006-01-02 15:04:05.000"

// logCall 은 start 에 시작한 도구 호출의 결과를 s.log 에 JSON 한 줄로 쓴다.
// 로그 쓰기 실패는 JSON-RPC 응답을 막지 않도록 무시한다.
func (s *Server) logCall(start time.Time, tool, path string, err error) {
	now := time.Now()
	rec := callLog{
		TS:        now.Format(logTsLayout),
		Tool:      tool,
		Path:      path,
		Result:    "ok",
		ElapsedMS: now.Sub(start).Milliseconds(),
	}
	if err != nil {
		rec.Result, rec.Error = "fail", err.Error()
	}
	b, merr := json.Marshal(rec)
	if merr != nil {
		return
	}
	_, _ = s.log.Write(append(b, '\n'))
}

// callTool 은 tools/call 요청을 파싱해 도구를 실행하고 결과를 쓴다.
// 도구 호출마다 logCall 로 한 줄을 남긴다.
func (s *Server) callTool(enc *json.Encoder, msg jsonRPC) error {
	start := time.Now()
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(msg.Params, &params); err != nil {
		s.logCall(start, "", "", errors.New("invalid tools/call params"))
		return writeErr(enc, msg.ID, errInvalidParams, "tools/call 파라미터 형식 오류")
	}
	path, _ := params.Arguments["path"].(string)
	t, ok := s.tools[params.Name]
	if !ok {
		s.logCall(start, params.Name, path, fmt.Errorf("unknown tool: %s", params.Name))
		return writeErr(enc, msg.ID, errInvalidParams,
			fmt.Sprintf("알 수 없는 도구: %s", params.Name))
	}

	res, err := t.run(params.Arguments)
	if err != nil {
		s.logCall(start, params.Name, path, err)
		return enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"content": []map[string]any{{
					"type": "text",
					"text": err.Error(),
				}},
				"isError": true,
			},
		})
	}
	body, err := json.Marshal(res)
	if err != nil {
		s.logCall(start, params.Name, path, fmt.Errorf("marshal result: %w", err))
		return writeErr(enc, msg.ID, errInternalError, "결과 직렬화 실패")
	}
	s.logCall(start, params.Name, path, nil)
	return enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      msg.ID,
		"result": map[string]any{
			"content": []map[string]any{{
				"type": "text",
				"text": string(body),
			}},
		},
	})
}

// writeErr 는 JSON-RPC 오류 응답을 한 줄로 쓴다.
func writeErr(enc *json.Encoder, id json.RawMessage, code int, message string) error {
	return enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}
