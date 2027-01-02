package docir

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// FromStyledMarkdown adds bold spans for office writers that support runs.
// Text extraction and plain Markdown parsing keep their existing behavior.
func FromStyledMarkdown(md string) *Document {
	doc := FromMarkdown(md)
	for i := range doc.Sections {
		for j := range doc.Sections[i].Blocks {
			b := &doc.Sections[i].Blocks[j]
			if b.Paragraph != nil {
				applyMarkdownBold(b.Paragraph)
			}
			if b.Table != nil {
				for k := range b.Table.Cells {
					applyMarkdownBoldToCell(&b.Table.Cells[k])
				}
			}
		}
	}
	return doc
}

func applyMarkdownBoldToCell(c *Cell) {
	if !strings.Contains(c.Text, "*") && !strings.Contains(c.Text, "++") {
		return
	}
	if !strings.ContainsRune(c.Text, '\n') {
		p := Paragraph{Text: c.Text}
		if applyMarkdownBold(&p) {
			c.Text = p.Text
			c.Paragraphs = []Paragraph{p}
		}
		return
	}
	lines := strings.Split(c.Text, "\n")
	plainLines := make([]string, len(lines))
	paras := make([]Paragraph, 0, len(lines))
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			plainLines[i] = ""
			paras = append(paras, Paragraph{Blank: true})
			continue
		}
		p := Paragraph{Text: trimmed}
		if applyMarkdownBold(&p) {
			changed = true
		}
		plainLines[i] = p.Text
		paras = append(paras, p)
	}
	if !changed {
		return
	}
	c.Text = strings.Join(plainLines, "\n")
	c.Paragraphs = paras
}

func applyMarkdownBold(p *Paragraph) bool {
	if p.Kind == ParaCode || (!strings.Contains(p.Text, "*") && !strings.Contains(p.Text, "++")) {
		return false
	}
	runs := markdownInlineRuns(p.Text)
	if len(runs) == 0 {
		return false
	}
	var plain strings.Builder
	for _, piece := range runs {
		plain.WriteString(piece.Text)
	}
	p.Text = plain.String()
	// Headings already inherit a bold face with the appropriate heading size.
	if p.Heading == 0 {
		if len(runs) == 1 {
			p.CharStyle = runs[0].CharStyle
		} else {
			p.Runs = runs
		}
	}
	return true
}

type inlineStyleMark struct {
	pos   int
	delim string
	style CharStyle
}

func markdownInlineRuns(text string) []TextRun {
	var runs []TextRun
	from := 0
	for open, ok := nextInlineMark(text, 0); ok; {
		closeIdx, found := findClosingInlineMark(text, open.pos+len(open.delim), open.delim)
		if !found {
			open, ok = nextInlineMark(text, open.pos+len(open.delim))
			continue
		}
		content := text[open.pos+len(open.delim) : closeIdx]
		first, _ := utf8.DecodeRuneInString(content)
		last, _ := utf8.DecodeLastRuneInString(content)
		if content == "" || unicode.IsSpace(first) || unicode.IsSpace(last) || strings.ContainsRune(content, '\n') {
			open, ok = nextInlineMark(text, closeIdx)
			continue
		}
		if from < open.pos {
			runs = append(runs, TextRun{Text: text[from:open.pos]})
		}
		cs := open.style
		runs = append(runs, TextRun{Text: content, CharStyle: &cs})
		from = closeIdx + len(open.delim)
		open, ok = nextInlineMark(text, from)
	}
	if len(runs) > 0 && from < len(text) {
		runs = append(runs, TextRun{Text: text[from:]})
	}
	return runs
}

func nextInlineMark(s string, i int) (inlineStyleMark, bool) {
	for i < len(s) {
		switch s[i] {
		case '\\':
			if i+1 < len(s) && (s[i+1] == '*' || s[i+1] == '+') {
				i = markerEnd(s, i+1)
			} else {
				i += 2
			}
		case '`':
			end := markerEnd(s, i)
			if closeIdx, ok := closingCodeMark(s, end, end-i); ok {
				i = closeIdx
			} else {
				i = end
			}
		case '*':
			end := markerEnd(s, i)
			n := end - i
			switch n {
			case 3:
				return inlineStyleMark{pos: i, delim: "***", style: CharStyle{Bold: true, Italic: true}}, true
			case 2:
				return inlineStyleMark{pos: i, delim: "**", style: CharStyle{Bold: true}}, true
			case 1:
				return inlineStyleMark{pos: i, delim: "*", style: CharStyle{Italic: true}}, true
			default:
				i = end
			}
		case '+':
			end := markerEnd(s, i)
			if end-i == 2 {
				return inlineStyleMark{pos: i, delim: "++", style: CharStyle{Underline: true}}, true
			}
			i = end
		default:
			i++
		}
	}
	return inlineStyleMark{}, false
}

func findClosingInlineMark(s string, start int, delim string) (int, bool) {
	for start < len(s) {
		switch s[start] {
		case '\\':
			start += 2
		case '`':
			end := markerEnd(s, start)
			if closeIdx, ok := closingCodeMark(s, end, end-start); ok {
				start = closeIdx
			} else {
				start = end
			}
		case delim[0]:
			end := markerEnd(s, start)
			if end-start == len(delim) {
				return start, true
			}
			start = end
		default:
			start++
		}
	}
	return 0, false
}

func markerEnd(s string, start int) int {
	end := start + 1
	for end < len(s) && s[end] == s[start] {
		end++
	}
	return end
}

func closingCodeMark(s string, start, length int) (int, bool) {
	for start < len(s) {
		offset := strings.IndexByte(s[start:], '`')
		if offset < 0 {
			break
		}
		pos := start + offset
		start = markerEnd(s, pos)
		if start-pos == length {
			return start, true
		}
	}
	return 0, false
}
