package docir

import (
	"testing"
)

func TestFromStyledMarkdown(t *testing.T) {
	t.Run("plain paragraph untouched", func(t *testing.T) {
		doc := FromStyledMarkdown("일반 문단입니다.")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Text != "일반 문단입니다." || p.CharStyle != nil || len(p.Runs) != 0 {
			t.Fatalf("got %+v", p)
		}
	})

	t.Run("full paragraph bold", func(t *testing.T) {
		doc := FromStyledMarkdown("**전체 굵게**")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Text != "전체 굵게" {
			t.Fatalf("text = %q, want %q", p.Text, "전체 굵게")
		}
		if p.CharStyle == nil || !p.CharStyle.Bold {
			t.Fatalf("charStyle = %+v, want Bold=true", p.CharStyle)
		}
		if len(p.Runs) != 0 {
			t.Fatalf("runs = %+v, want none", p.Runs)
		}
	})

	t.Run("partial and multiple bold spans", func(t *testing.T) {
		doc := FromStyledMarkdown("일반 **굵게** 중간 **강조** 끝")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Text != "일반 굵게 중간 강조 끝" {
			t.Fatalf("text = %q", p.Text)
		}
		want := []struct {
			text string
			bold bool
		}{
			{"일반 ", false},
			{"굵게", true},
			{" 중간 ", false},
			{"강조", true},
			{" 끝", false},
		}
		if len(p.Runs) != len(want) {
			t.Fatalf("runs len = %d, want %d: %+v", len(p.Runs), len(want), p.Runs)
		}
		for i, w := range want {
			gotBold := p.Runs[i].CharStyle != nil && p.Runs[i].CharStyle.Bold
			if p.Runs[i].Text != w.text || gotBold != w.bold {
				t.Errorf("run[%d] = (%q, bold=%v), want (%q, bold=%v)", i, p.Runs[i].Text, gotBold, w.text, w.bold)
			}
		}
	})

	t.Run("starting with bold", func(t *testing.T) {
		doc := FromStyledMarkdown("**굵게** 문장")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Text != "굵게 문장" || len(p.Runs) != 2 {
			t.Fatalf("got %+v", p)
		}
		if p.Runs[0].Text != "굵게" || p.Runs[0].CharStyle == nil || !p.Runs[0].CharStyle.Bold {
			t.Errorf("run[0] = %+v", p.Runs[0])
		}
		if p.Runs[1].Text != " 문장" || (p.Runs[1].CharStyle != nil && p.Runs[1].CharStyle.Bold) {
			t.Errorf("run[1] = %+v", p.Runs[1])
		}
	})

	t.Run("headings strip markers without overriding style", func(t *testing.T) {
		doc := FromStyledMarkdown("# **제목**\n\n## 핵심 **요약**")
		b0 := doc.Sections[0].Blocks[0].Paragraph
		if b0.Heading != 1 || b0.Text != "제목" || b0.CharStyle != nil || len(b0.Runs) != 0 {
			t.Errorf("h1 = %+v", b0)
		}
		b1 := doc.Sections[0].Blocks[1].Paragraph
		if b1.Heading != 2 || b1.Text != "핵심 요약" || b1.CharStyle != nil || len(b1.Runs) != 0 {
			t.Errorf("h2 = %+v", b1)
		}
	})

	t.Run("list items and blockquotes", func(t *testing.T) {
		doc := FromStyledMarkdown("- **항목**: 설명\n\n> **인용** 내용")
		li := doc.Sections[0].Blocks[0].Paragraph
		if li.Kind != ParaList || li.Text != "- 항목: 설명" || len(li.Runs) != 3 {
			t.Errorf("list = %+v", li)
		}
		if li.Runs[1].Text != "항목" || li.Runs[1].CharStyle == nil || !li.Runs[1].CharStyle.Bold {
			t.Errorf("list bold run = %+v", li.Runs[1])
		}
		q := doc.Sections[0].Blocks[1].Paragraph
		if q.Kind != ParaQuote || q.Text != "인용 내용" || len(q.Runs) != 2 {
			t.Errorf("quote = %+v", q)
		}
		if q.Runs[0].Text != "인용" || q.Runs[0].CharStyle == nil || !q.Runs[0].CharStyle.Bold {
			t.Errorf("quote bold run = %+v", q.Runs[0])
		}
	})

	t.Run("fenced code block preserves markers", func(t *testing.T) {
		doc := FromStyledMarkdown("```md\n**코드**\n```")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Kind != ParaCode || p.Text != "**코드**" || p.CharStyle != nil || len(p.Runs) != 0 {
			t.Fatalf("code block = %+v", p)
		}
	})

	t.Run("inline code preserves markers", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			in   string
			want string
			runs int
			bold bool
		}{
			{"single backtick", "`**코드**`", "`**코드**`", 0, false},
			{"double backtick", "``**코드 ` 안**``", "``**코드 ` 안**``", 0, false},
			{"mixed inline code and bold", "코드 `**유지**` 와 **강조**", "코드 `**유지**` 와 강조", 2, true},
			{"unclosed backtick", "미닫힘 ` **강조**", "미닫힘 ` 강조", 2, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				doc := FromStyledMarkdown(tc.in)
				p := doc.Sections[0].Blocks[0].Paragraph
				if p.Text != tc.want {
					t.Fatalf("text = %q, want %q", p.Text, tc.want)
				}
				if len(p.Runs) != tc.runs {
					t.Fatalf("runs len = %d, want %d: %+v", len(p.Runs), tc.runs, p.Runs)
				}
				if tc.bold {
					foundBold := false
					for _, r := range p.Runs {
						if r.CharStyle != nil && r.CharStyle.Bold {
							foundBold = true
						}
					}
					if !foundBold {
						t.Fatalf("expected bold run in %+v", p.Runs)
					}
				}
			})
		}
	})

	t.Run("escaped, extra, whitespace, unclosed markers", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			in   string
			want string
			runs int
		}{
			{"escaped", `\**유지\**`, `\**유지\**`, 0},
			{"escaped backslash before bold", `\\**강조**`, `\\강조`, 2},
			{"triple asterisks bold italic", `***유지***`, `유지`, 0},
			{"quad asterisks", `a **** b`, `a **** b`, 0},
			{"whitespace bordered then real bold", `** 여백 ** 그리고 **강조**`, `** 여백 ** 그리고 강조`, 2},
			{"unclosed", `**열림`, `**열림`, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				doc := FromStyledMarkdown(tc.in)
				p := doc.Sections[0].Blocks[0].Paragraph
				if p.Text != tc.want {
					t.Fatalf("text = %q, want %q", p.Text, tc.want)
				}
				if len(p.Runs) != tc.runs {
					t.Fatalf("runs len = %d, want %d: %+v", len(p.Runs), tc.runs, p.Runs)
				}
			})
		}
	})

	t.Run("table cells single and multiline", func(t *testing.T) {
		md := "| 항목 | 내용 |\n| --- | --- |\n" +
			"| **전체** | 일반 **부분** 끝 |\n" +
			"| `**코드셀**` | **첫줄**<br>일반 **둘째줄** |\n" +
			"| 평범 | **가**<br><br>나 |\n" +
			"| 미스타일 | 첫줄<br>둘째줄 |\n"
		doc := FromStyledMarkdown(md)
		tbl := doc.Sections[0].Blocks[0].Table
		cellAt := func(r, c int) Cell {
			for _, cell := range tbl.Cells {
				if cell.Row == r && cell.Col == c {
					return cell
				}
			}
			t.Fatalf("missing cell (%d,%d)", r, c)
			return Cell{}
		}

		c10 := cellAt(1, 0)
		if c10.Text != "전체" || len(c10.Paragraphs) != 1 || c10.Paragraphs[0].CharStyle == nil || !c10.Paragraphs[0].CharStyle.Bold {
			t.Errorf("full bold cell = %+v", c10)
		}

		c11 := cellAt(1, 1)
		if c11.Text != "일반 부분 끝" || len(c11.Paragraphs) != 1 || len(c11.Paragraphs[0].Runs) != 3 {
			t.Errorf("partial bold cell = %+v", c11)
		}

		c20 := cellAt(2, 0)
		if c20.Text != "`**코드셀**`" || len(c20.Paragraphs) != 0 {
			t.Errorf("inline code cell = %+v", c20)
		}

		c21 := cellAt(2, 1)
		if c21.Text != "첫줄\n일반 둘째줄" || len(c21.Paragraphs) != 2 {
			t.Fatalf("multiline bold cell = %+v", c21)
		}
		if c21.Paragraphs[0].Text != "첫줄" || c21.Paragraphs[0].CharStyle == nil || !c21.Paragraphs[0].CharStyle.Bold {
			t.Errorf("multiline para[0] = %+v", c21.Paragraphs[0])
		}
		if c21.Paragraphs[1].Text != "일반 둘째줄" || len(c21.Paragraphs[1].Runs) != 2 || c21.Paragraphs[1].Runs[1].CharStyle == nil || !c21.Paragraphs[1].Runs[1].CharStyle.Bold {
			t.Errorf("multiline para[1] = %+v", c21.Paragraphs[1])
		}

		c30 := cellAt(3, 0)
		if c30.Text != "평범" || len(c30.Paragraphs) != 0 {
			t.Errorf("plain cell = %+v", c30)
		}

		c31 := cellAt(3, 1)
		if c31.Text != "가\n\n나" || len(c31.Paragraphs) != 3 || !c31.Paragraphs[1].Blank {
			t.Errorf("multiline blank line cell = %+v", c31)
		}
		if c31.Paragraphs[0].CharStyle == nil || !c31.Paragraphs[0].CharStyle.Bold {
			t.Errorf("multiline blank para[0] = %+v", c31.Paragraphs[0])
		}

		c41 := cellAt(4, 1)
		if c41.Text != "첫줄\n둘째줄" || len(c41.Paragraphs) != 0 {
			t.Errorf("plain multiline cell = %+v", c41)
		}
	})

	t.Run("FromMarkdown keeps literal markers", func(t *testing.T) {
		doc := FromMarkdown("**전체 굵게**\n\n| **칸** |\n| --- |\n| **값** |")
		p := doc.Sections[0].Blocks[0].Paragraph
		if p.Text != "**전체 굵게**" || p.CharStyle != nil || len(p.Runs) != 0 {
			t.Errorf("FromMarkdown paragraph = %+v", p)
		}
		tbl := doc.Sections[0].Blocks[1].Table
		if tbl.Cells[0].Text != "**칸**" || len(tbl.Cells[0].Paragraphs) != 0 {
			t.Errorf("FromMarkdown cell = %+v", tbl.Cells[0])
		}
	})
}
