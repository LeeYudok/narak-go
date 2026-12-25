package rewrite

import (
	"encoding/json"
	"errors"
	"io"
	"narak/cmd/internal/testhttp"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRewrite(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr string
	}{
		{"plain answer", 200, `{"choices":[{"message":{"content":"# 보고서\n\n- 항목\n"}}]}`, "# 보고서\n\n- 항목", ""},
		{"think block and fence removed", 200, `{"choices":[{"message":{"content":"<think>고민</think>\n` + "```markdown\\n# 보고서\\n```" + `"}}]}`, "# 보고서", ""},
		{"empty content", 200, `{"choices":[{"message":{"content":"  \n"}}]}`, "", "no content"},
		{"no choices", 200, `{"choices":[]}`, "", "no content"},
		{"bad json", 200, `not json`, "", "decode response"},
		{"http error", 401, `{"error":{"message":"unauthorized"}}`, "", "status 401: {\"error\":{\"message\":\"unauthorized\"}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got chatRequest
			var auth, path string
			srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path, auth = r.URL.Path, r.Header.Get("Authorization")
				b, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(b, &got)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			out, err := Rewrite(Config{URL: srv.URL + "/v1/", Model: "m", APIKey: "k"}, "지시", "# 원문")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
			} else if err != nil || out != tt.want {
				t.Fatalf("Rewrite = %q, %v; want %q", out, err, tt.want)
			}
			if path != "/v1/chat/completions" || auth != "Bearer k" {
				t.Fatalf("path %q auth %q", path, auth)
			}
			want := chatRequest{Model: "m", Messages: []chatMessage{{"system", "지시"}, {"user", "# 원문"}}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request %+v, want %+v", got, want)
			}
		})
	}
}

func TestRewrite_EmptyIsErrEmpty(t *testing.T) {
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()
	if _, err := Rewrite(Config{URL: srv.URL + "/v1/chat/completions", Model: "m"}, "i", "x"); !errors.Is(err, ErrEmpty) {
		t.Fatalf("err = %v, want ErrEmpty", err)
	}
}

func TestRewrite_TemperatureZeroSent(t *testing.T) {
	var raw map[string]any
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &raw)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"}}]}`))
	}))
	defer srv.Close()
	if _, err := Rewrite(Config{URL: srv.URL, Model: "m"}, "i", "x"); err != nil {
		t.Fatal(err)
	}
	if v, ok := raw["temperature"]; !ok || v != float64(0) {
		t.Fatalf("temperature = %v (present %v), want 0", v, ok)
	}
}

func TestRewrite_RequiresURLAndModel(t *testing.T) {
	for _, cfg := range []Config{{Model: "m"}, {URL: "http://x"}} {
		if _, err := Rewrite(cfg, "i", "x"); err == nil {
			t.Fatalf("Rewrite(%+v) succeeded", cfg)
		}
	}
}

func TestInstruction(t *testing.T) {
	if got := Profiles(); !reflect.DeepEqual(got, []string{"report", "report-plain", "tidy"}) {
		t.Fatalf("Profiles = %v", got)
	}
	for _, p := range Profiles() {
		s, err := Instruction(p, "")
		if err != nil || !strings.Contains(s, "마크다운") {
			t.Fatalf("Instruction(%q) = %q, %v", p, s, err)
		}
	}
	if _, err := Instruction("nope", ""); err == nil || !strings.Contains(err.Error(), "report, report-plain, tidy") {
		t.Fatalf("unknown profile err = %v", err)
	}
	f := filepath.Join(t.TempDir(), "p.md")
	if err := os.WriteFile(f, []byte("내 지시"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Instruction("report", f); err != nil || s != "내 지시" {
		t.Fatalf("prompt file = %q, %v", s, err)
	}
	empty := filepath.Join(t.TempDir(), "e.md")
	if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Instruction("", empty); err == nil {
		t.Fatal("empty prompt file accepted")
	}
}

func TestCleanAnswer(t *testing.T) {
	tests := []struct{ in, want string }{
		{"# a", "# a"},
		{"```\n# a\n```", "# a"},
		{"```md\n# a\n```", "# a"},
		{"```go\nx\n```", "```go\nx\n```"},
		{"<think>\n생각\n</think>\n\n# a", "# a"},
		{"<think>닫히지 않음", "<think>닫히지 않음"},
	}
	for _, tt := range tests {
		if got := CleanAnswer(tt.in); got != tt.want {
			t.Errorf("CleanAnswer(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestMissingFacts(t *testing.T) {
	tests := []struct {
		name, src, out string
		want           []string
	}{
		{"all kept", "Go 1.26.2 와 `go vet`, 24편", "Go 1.26.2, go vet, 24편", nil},
		{"number dropped", "4단계 24편", "4단계", []string{"24"}},
		{"code span dropped once", "`internal` 과 `internal`", "내부", []string{"internal"}},
		{"thousands and decimals", "3,000원 0.5%", "3000원 0.5%", []string{"3,000"}},
		{"fenced code ignored", "```\nx := 42\n```\n본문", "본문", nil},
		{"trailing dot not part of number", "1. 항목 끝 2026.", "1 2026", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MissingFacts(tt.src, tt.out); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
