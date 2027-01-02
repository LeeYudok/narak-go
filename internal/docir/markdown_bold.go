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
	if !strings.Contains(c.Text, "**") {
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
	if p.Kind == ParaCode || !strings.Contains(p.Text, "**") {
		return false
	}
	runs := markdownBoldRuns(p.Text)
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

func markdownBoldRuns(text string) []TextRun {
	var runs []TextRun
	from := 0
	for open := nextBoldMark(text, 0); open >= 0; {
		close := nextBoldMark(text, open+2)
		if close < 0 {
			break
		}
		content := text[open+2 : close]
		first, _ := utf8.DecodeRuneInString(content)
		last, _ := utf8.DecodeLastRuneInString(content)
		if content == "" || unicode.IsSpace(first) || unicode.IsSpace(last) || strings.ContainsRune(content, '\n') {
			open = close
			continue
		}
		if from < open {
			runs = append(runs, TextRun{Text: text[from:open]})
		}
		runs = append(runs, TextRun{Text: content, CharStyle: &CharStyle{Bold: true}})
		from = close + 2
		open = nextBoldMark(text, from)
	}
	if len(runs) > 0 && from < len(text) {
		runs = append(runs, TextRun{Text: text[from:]})
	}
	return runs
}

// nextBoldMark skips escaped characters and matching inline code fences.
func nextBoldMark(s string, i int) int {
	for i < len(s) {
		switch s[i] {
		case '\\':
			i += 2
		case '`':
			end := markerEnd(s, i)
			if close, ok := closingCodeMark(s, end, end-i); ok {
				i = close
			} else {
				i = end
			}
		case '*':
			end := markerEnd(s, i)
			if end-i == 2 {
				return i
			}
			i = end
		default:
			i++
		}
	}
	return -1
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
