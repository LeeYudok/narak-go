package html

import (
	"strings"
	"testing"
)

func TestToMarkdownRich(t *testing.T) {
	src := `<!doctype html>
<html>
<head>
  <title>Ignored Head Title</title>
  <style>.x { color: red; }</style>
  <script>var secret = "nope";</script>
</head>
<body>
  <h1>문서 제목</h1>
  <p>안 &amp; <b>굵게</b>, <em>기울임</em>, <del>취소</del>, <code>fmt.Println</code> 텍스트</p>
  <p><a href="https://example.com/doc">공식 문서</a> 및 <a href="javascript:alert(1)">위험 링크</a> 및 <a href="#sec">앵커</a></p>
  <img src="https://example.com/a.png" alt="구조도">
  <img src="data:image/png;base64,iVBORw0KGgo=" alt="인라인 그림">
  <img src="x.png" alt="숨김 그림" hidden>
  <hr>
  <ul>
    <li>항목 1</li>
    <li>항목 2
      <ol start="3">
        <li>하위 셋</li>
        <li>하위 넷</li>
      </ol>
    </li>
  </ul>
  <blockquote>인용문 내용</blockquote>
  <pre><code class="language-go">func main() {
    println("hi")
}</code></pre>
  <table>
    <tr><th>구분</th><th>항목|값</th></tr>
    <tr><td rowspan="2">A</td><td>1</td></tr>
    <tr><td>2</td></tr>
    <tr><td colspan="2">합계</td></tr>
  </table>
  <div style="display: none">숨긴 본문</div>
</body>
</html>`

	got := ToMarkdown([]byte(src))

	wants := []string{
		"# 문서 제목",
		"안 & **굵게**, *기울임*, ~~취소~~, `fmt.Println` 텍스트",
		"[공식 문서](https://example.com/doc)",
		"![구조도](https://example.com/a.png)",
		"![인라인 그림](image)",
		"---",
		"- 항목 1",
		"- 항목 2",
		"  3. 하위 셋",
		"  4. 하위 넷",
		"> 인용문 내용",
		"```go\nfunc main() {\n    println(\"hi\")\n}\n```",
		"|구분|항목\\|값|",
		"|---|---|",
		"|A|1|",
		"|A|2|",
		"|합계|합계|",
	}
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("ToMarkdown missing %q\ngot:\n%s", w, got)
		}
	}

	forbids := []string{
		"color: red",
		"secret",
		"javascript:alert",
		"(#sec)",
		"숨김 그림",
		"숨긴 본문",
		"data:image/png",
	}
	for _, f := range forbids {
		if strings.Contains(got, f) {
			t.Errorf("ToMarkdown leaked %q\ngot:\n%s", f, got)
		}
	}
}

func TestToMarkdownSlideDeck(t *testing.T) {
	got := ToMarkdown([]byte(deck))
	if !strings.Contains(got, "# 첫 장 제목") || !strings.Contains(got, "## 표 장") {
		t.Fatalf("missing slide headings:\n%s", got)
	}
	if !strings.Contains(got, "\n\n---\n\n") {
		t.Fatalf("missing slide separator:\n%s", got)
	}
	for _, leak := range []string{"목차", "꼬리", "숨김", "도형", "not text"} {
		if strings.Contains(got, leak) {
			t.Fatalf("slide chrome leaked %q:\n%s", leak, got)
		}
	}
}

func TestToMarkdownMalformed(t *testing.T) {
	for _, src := range []string{"", "<", "<p", "</div></p>text", "<table><td>x", "<!-- open", "<li>a<li>b", "<a href='x"} {
		_ = ToMarkdown([]byte(src))
	}
}
