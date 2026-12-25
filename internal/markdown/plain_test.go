package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
)

func TestHTMLToMarkdown(t *testing.T) {
	in := `<html><head><style>p { color: red; }</style></head><body>` +
		`<h1>제목</h1><p>안 &amp; <b>굵게</b> 문단</p><script>var x=1;</script></body></html>`
	got := htmlToMarkdown(in)
	for _, want := range []string{"# 제목", "안 & **굵게** 문단", "color: red", "var x"} {
		if want == "color: red" || want == "var x" {
			if containsStr(got, want) {
				t.Errorf("htmlToMarkdown leaked %q: %q", want, got)
			}
			continue
		}
		if !containsStr(got, want) {
			t.Errorf("htmlToMarkdown missing %q: %q", want, got)
		}
	}
}

func TestConvertFileHTM(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "report.htm")
	body := `<!doctype html><html><body><h2>요약</h2><ul><li>항목</li></ul><table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table><p><a href="https://example.com">링크</a></p></body></html>`
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Supported(src) {
		t.Fatalf("Supported(%s) = false, want true", src)
	}
	if err := ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile(.htm) failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "report.htm.md"))
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	for _, want := range []string{"## 요약", "- 항목", "|A|B|", "|1|2|", "[링크](https://example.com)"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in:\n%s", want, string(got))
		}
	}
}

func TestMarkdownFromCSV(t *testing.T) {
	if got := markdownFromCSV(nil); got != "" {
		t.Errorf("empty csv should be empty, got %q", got)
	}
	recs := [][]string{{"a", "b"}, {"1", "2|3"}}
	got := markdownFromCSV(recs)
	want := "|a|b|\n|---|---|\n|1|2\\|3|\n"
	if got != want {
		t.Errorf("markdownFromCSV mismatch:\ngot  %q\nwant %q", got, want)
	}
}

func TestConvertPlainTxt(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(src, []byte("첫줄\n\n\n세번째\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := convertPlain(src, out, detect.FormatText); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "a.txt.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "첫줄\n\n세번째\n" {
		t.Errorf("unexpected txt output: %q", string(b))
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestConvertFile_UnknownExtBOM 은 미지원 확장자 파일도 내용 감지로 변환하고,
// 앞에 붙은 UTF-8 BOM 이 있어도 RTF/HTML/XML 타입을 올바르게 찾는지 확인한다.
// ConvertFile 은 확장자가 아니라 매직바이트(BOM 제거 후)를 본다.
func TestConvertFile_UnknownExtBOM(t *testing.T) {
	const utf8BOM = "\xEF\xBB\xBF"
	cases := []struct {
		name     string
		ext      string // 미지원 확장자
		body     string
		wantType detect.Type
		snippet  string // 변환 결과에 반드시 포함될 텍스트
	}{
		{"rtf_with_bom", ".bin", utf8BOM + `{\rtf1\ansi\deff0 Hello\par world}`, detect.RTF, "Hello"},
		{"html_with_bom", ".xyz", utf8BOM + "<!DOCTYPE html><html><body><h1>hi</h1></body></html>", detect.HTML, "hi"},
		{"xml_with_bom", ".dat", utf8BOM + `<?xml version="1.0"?><root>value</root>`, detect.XML, "value"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "sample"+c.ext)
			if err := os.WriteFile(src, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			// 감지가 각 파일을 올바른 타입으로 잡는지 먼저 확인한다.
			got, derr := detect.FromFile(src)
			if derr != nil {
				t.Fatalf("detect.FromFile(%s) 오류: %v", src, derr)
			}
			if got != c.wantType {
				t.Fatalf("detect.FromFile(%s) = %v, want %v", src, got, c.wantType)
			}
			// 내용 기반 라우팅으로 변환이 실제로 성공하는지 확인한다.
			if err := ConvertFile(src, dir); err != nil {
				t.Fatalf("ConvertFile(%s) 오류: %v", src, err)
			}
			out := filepath.Join(dir, "sample"+c.ext+".md")
			b, rerr := os.ReadFile(out)
			if rerr != nil {
				t.Fatalf("마커 파일 생성 실패: %v", rerr)
			}
			if !strings.Contains(string(b), c.snippet) {
				t.Errorf("변환 결과에 %q 없음. 결과=%q", c.snippet, string(b))
			}
			t.Logf("OK %-16s -> %d bytes", c.name, len(b))
		})
	}
}

func TestPAE_CSV_LazyQuotes(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "badquote.csv")
	if err := os.WriteFile(src, []byte("name,desc\nfoo,bar \"baz\" qux\na,b,c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile(csv) failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "badquote.csv.md"))
	if err != nil {
		t.Fatalf("read md: %v", err)
	}
	if !strings.Contains(string(got), "baz") {
		t.Fatalf("expected baz in output:\n%s", string(got))
	}
}
