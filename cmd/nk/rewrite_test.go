package main

import (
	"bytes"
	"encoding/json"
	"fmt"

	"io"
	"narak/cmd/internal/testhttp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/cmd/internal/rewrite"
	"narak/internal/docir"
)

// fakeLLM answers every chat request with answer and records the user message.
func fakeLLM(t *testing.T, answer string, gotUser *string) *httptest.Server {
	t.Helper()
	return testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		for _, m := range req.Messages {
			if m.Role == "user" {
				*gotUser = m.Content
			}
		}
		resp, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
		_, _ = w.Write(resp)
	}))
}

func TestConvertWithRewrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.md")
	if err := os.WriteFile(src, []byte("+++\ntitle = \"x\"\n+++\n# 원문\n\n24편 중 4편을 `go vet` 으로 검사했다.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var user string
	srv := fakeLLM(t, "```markdown\n# 보고서\n\n## 1. 개요\n\n- 4편 검사함\n```", &user)
	defer srv.Close()

	dst := filepath.Join(dir, "out.hwpx")
	mdOut := filepath.Join(dir, "llm.md")
	var warn bytes.Buffer
	o := rewriteOpts{profile: "report", mdOut: mdOut, cfg: rewrite.Config{URL: srv.URL + "/v1", Model: "m"}}
	if err := convertWithRewrite([]string{src}, dst, o, &warn); err != nil {
		t.Fatal(err)
	}
	// The model gets the IR's Markdown: front matter gone, text kept.
	if want := "# 원문\n\n24편 중 4편을 `go vet` 으로 검사했다.\n"; user != want {
		t.Fatalf("user message %q, want %q", user, want)
	}
	if got, _ := os.ReadFile(mdOut); string(got) != "# 보고서\n\n## 1. 개요\n\n- 4편 검사함\n" {
		t.Fatalf("llm md = %q", got)
	}
	if w := warn.String(); !strings.Contains(w, "2 source facts") || !strings.Contains(w, "24, go vet") {
		t.Fatalf("warning = %q", w)
	}
	doc, err := narak.Read(dst)
	if err != nil {
		t.Fatal(err)
	}
	blocks := doc.Sections[0].Blocks
	if len(blocks) != 3 || blocks[0].Paragraph.Heading != 1 || blocks[1].Paragraph.Heading != 2 || blocks[2].Paragraph.Text != "- 4편 검사함" {
		t.Fatalf("hwpx blocks = %+v", blocks)
	}
}

func TestConvertWithRewrite_Errors(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.md")
	if err := os.WriteFile(src, []byte("본문\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var user string
	srv := fakeLLM(t, "  ", &user)
	defer srv.Close()
	dst := filepath.Join(dir, "out.hwpx")
	tests := []struct {
		name, want string
		o          rewriteOpts
	}{
		{"unknown profile", "unknown profile", rewriteOpts{profile: "x", cfg: rewrite.Config{URL: srv.URL, Model: "m"}}},
		{"no endpoint", "-llm-url", rewriteOpts{profile: "tidy"}},
		{"empty answer", "no content", rewriteOpts{profile: "tidy", cfg: rewrite.Config{URL: srv.URL, Model: "m"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := convertWithRewrite([]string{src}, dst, tt.o, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
			if _, serr := os.Stat(dst); serr == nil {
				t.Fatal("output written despite error")
			}
		})
	}
}

func TestRunConvert_RewriteNeedsTarget(t *testing.T) {
	err := runConvert([]string{"-rewrite", "report", "x.md"})
	if err == nil || !strings.Contains(err.Error(), "need -t") {
		t.Fatalf("err = %v", err)
	}
}

func TestConvertWithRewrite_MultiInput(t *testing.T) {
	dir := t.TempDir()
	src1 := filepath.Join(dir, "a.md")
	src2 := filepath.Join(dir, "b.md")
	if err := os.WriteFile(src1, []byte("# Doc A\n\nAlpha 100.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src2, []byte("# Doc B\n\nBeta 200.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var user string
	srv := fakeLLM(t, "# Combined\n\nAlpha 100 and Beta 200.\n", &user)
	defer srv.Close()

	dst := filepath.Join(dir, "out.hwpx")
	o := rewriteOpts{profile: "tidy", cfg: rewrite.Config{URL: srv.URL, Model: "m"}}
	if err := convertWithRewrite([]string{src1, src2}, dst, o, io.Discard); err != nil {
		t.Fatalf("convertWithRewrite: %v", err)
	}
	if !strings.Contains(user, "<!-- source: a.md -->") || !strings.Contains(user, "<!-- source: b.md -->") {
		t.Fatalf("combined user prompt missing source markers:\n%s", user)
	}
	if !strings.Contains(user, "Alpha 100.") || !strings.Contains(user, "Beta 200.") {
		t.Fatalf("combined user prompt missing source content:\n%s", user)
	}
}

func TestRunConvert_RewriteScannedPDF(t *testing.T) {
	var data bytes.Buffer
	data.WriteString("%PDF-1.4\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Resources << /XObject << /Im0 5 0 R >> >> /Contents 4 0 R >>",
		"<< /Length 7 >>\nstream\n/Im0 Do\nendstream",
		"<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /Filter [/DCTDecode] /Length 4 >>\nstream\n\xff\xd8\xff\xd9\nendstream",
	}
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, data.Len())
		fmt.Fprintf(&data, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := data.Len()
	fmt.Fprintf(&data, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&data, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&data, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)

	const transcript = "스캔 원문"
	server := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Messages []struct{ Content json.RawMessage }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		content := string(req.Messages[len(req.Messages)-1].Content)
		switch req.Model {
		case "vision":
			if !strings.Contains(content, "data:image/jpeg;base64,/9j/2Q==") || !strings.Contains(content, "워터마크") {
				t.Errorf("unexpected OCR request: %s", content)
			}
		case "writer":
			if !strings.Contains(content, transcript) {
				t.Errorf("rewrite did not receive OCR text: %s", content)
			}
		default:
			t.Errorf("unexpected model %q", req.Model)
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, transcript)
	}))
	defer server.Close()
	dir := t.TempDir()
	src := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(src, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	// OCR without -i must still read the scan, leaving only the transcript.
	out := t.TempDir()
	if err := runConvert([]string{"-o", out, "-ocr-url", server.URL, "-ocr-model", "vision", src}); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(out)
	if err != nil || len(files) != 1 {
		t.Fatalf("OCR files: %v, %v", files, err)
	}
	md, err := os.ReadFile(filepath.Join(out, "scan.pdf.md"))
	if err != nil || !strings.Contains(string(md), transcript) || !strings.Contains(string(md), "<!-- Page 1 -->") || strings.Contains(string(md), "![") {
		t.Fatalf("OCR without -i: %s, %v", md, err)
	}
	dst := filepath.Join(dir, "out.md")
	err = runConvert([]string{"-t", dst, "-rewrite", "report", "-llm-url", server.URL, "-llm-model", "writer", "-ocr-model", "vision", src})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !strings.Contains(string(got), transcript) {
		t.Fatalf("output = %q, err = %v", got, err)
	}
}

func TestRewriteFillsCoverAndAppendsBody(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "cover.hwpx")
	src := filepath.Join(dir, "source.md")
	dst := filepath.Join(dir, "report.hwpx")
	md := filepath.Join(dir, "report.md")
	if err := narak.WriteMarkdown(template, "사업명 {{project}}"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("원본 자료"), 0o600); err != nil {
		t.Fatal(err)
	}
	const body = "작성된 본문"
	server := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		answer := body
		for _, msg := range req.Messages {
			if msg.Role == "system" && strings.Contains(msg.Content, "mapping these fields") {
				answer = `{"project":"테스트 사업"}`
			}
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	defer server.Close()
	if err := runConvert([]string{"-t", dst, "-rewrite", "report", "-template", template, "-template-fill", "-llm-url", server.URL, "-llm-model", "writer", "-llm-md", md, src}); err != nil {
		t.Fatal(err)
	}
	doc, err := narak.Read(dst)
	if err != nil {
		t.Fatal(err)
	}
	got := docir.ToMarkdown(doc)
	coverAt, bodyAt := strings.Index(got, "사업명 테스트 사업"), strings.Index(got, body)
	if coverAt < 0 || bodyAt <= coverAt {
		t.Fatalf("expected filled cover then body, got %q", got)
	}
	saved, err := os.ReadFile(md)
	if err != nil || strings.TrimSpace(string(saved)) != body {
		t.Fatalf("saved body = %q, err = %v", saved, err)
	}
}
