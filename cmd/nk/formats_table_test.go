package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const mergedTable = "<table>\n  <tr>\n    <th colspan=\"2\">A &amp; B</th>\n  </tr>\n  <tr>\n    <td>x<br>y</td>\n    <td>z</td>\n  </tr>\n</table>"

func TestSplitTableRow(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{`|a|b|`, []string{"a", "b"}},
		{`||y|`, []string{"", "y"}},
		{`|x||`, []string{"x", ""}},
		{`|a\|b|c|`, []string{"a|b", "c"}},
		{`|a|b\|`, []string{"a", "b|"}},
	} {
		if got := splitTableRow(tc.line); strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Errorf("splitTableRow(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestMDToHTMLTablesHeadingsAndCode(t *testing.T) {
	out := mdToHTML("t", "#### Deep\n\n|a\\|b|c|\n|---|---|\n||y|\n\n"+mergedTable+"\n\n```sh\n# comment\n| x |\n```\n\nend\n")
	for _, want := range []string{
		"<h4>Deep</h4>",
		"<th>a|b</th><th>c</th>",
		"<tr><td></td><td>y</td></tr>",
		`<tr><th colspan="2">A &amp; B</th></tr>`,
		"<tr><td>x<br>y</td><td>z</td></tr>",
		"<pre><code># comment\n| x |</code></pre>",
		"<p>end</p>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// Only the table shape narak writes passes through; other markup is text.
func TestMDToHTMLEscapesForeignTables(t *testing.T) {
	for _, md := range []string{
		"<table>\n<tr>\n<td><script>alert(1)</script></td>\n</tr>\n</table>",
		"<table>\n<tr>\n<td onclick=\"x()\">a</td>\n</tr>\n</table>",
		"<table>\n<tr>\n<td colspan=\"2\" onclick=\"1\">a</td>\n</tr>\n</table>",
		"<table>\n<script>x</script>\n</table>",
		"<table>\n<tr>\n<td>open",
	} {
		out := mdToHTML("t", md)
		body := out[strings.Index(out, "<body>"):]
		if strings.Contains(body, "<script") || strings.Contains(body, "<td") || !strings.Contains(body, "&lt;table&gt;") {
			t.Errorf("markup was not escaped for %q:\n%s", md, body)
		}
	}
}

func TestMDToPlainTextTables(t *testing.T) {
	got := mdToPlainText("|a\\|b|c|\n|---|---|\n||y|\n\n" + mergedTable + "\n\n```\n# keep\n```\n")
	want := "a|b\tc\n\ty\nA & B\nx y\tz\n```\n# keep\n```\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A worksheet is written as a heading with its table on the next line.
func TestMDToChunksKeepsTextUnderHeading(t *testing.T) {
	raw, err := mdToChunksJSON("s.xlsx", "## Sheet1\n|a|b|\n|---|---|\n|1|2|\n\n```\nx\n\n# comment\n```\n\nafter\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []ragChunk
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := []string{"|a|b|\n|---|---|\n|1|2|", "```\nx\n\n# comment\n```", "after"}
	if len(got) != len(want) {
		t.Fatalf("chunks = %+v, want %d", got, len(want))
	}
	for i, c := range got {
		if c.Text != want[i] || c.Heading != "Sheet1" {
			t.Errorf("chunk %d = %+v, want text %q under Sheet1", i, c, want[i])
		}
	}
}
