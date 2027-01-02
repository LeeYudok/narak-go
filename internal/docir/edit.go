package docir

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TextReplacement replaces a literal string within one paragraph.
type TextReplacement struct {
	Find string
	With string
}

type EditErrorKind int

const (
	InvalidReplacement EditErrorKind = iota + 1
	UnmatchedReplacement
)

type EditError struct {
	Kind  EditErrorKind
	Index int
}

func (e *EditError) Error() string {
	if e.Kind == UnmatchedReplacement {
		return fmt.Sprintf("replacement %d did not match any text", e.Index+1)
	}
	return fmt.Sprintf("replacement %d requires a unique, nonempty key and single-line text", e.Index+1)
}

// TextEditor tracks matches across all paragraphs of one document.
type TextEditor struct {
	replacements []TextReplacement
	counts       []int
}

func NewTextEditor(replacements []TextReplacement) (*TextEditor, error) {
	if len(replacements) == 0 {
		return nil, &EditError{Kind: InvalidReplacement}
	}
	seen := make(map[string]bool, len(replacements))
	for i, edit := range replacements {
		if edit.Find == "" || seen[edit.Find] || !isSingleLineText(edit.Find) || !isSingleLineText(edit.With) {
			return nil, &EditError{Kind: InvalidReplacement, Index: i}
		}
		seen[edit.Find] = true
	}
	return &TextEditor{replacements: append([]TextReplacement{}, replacements...), counts: make([]int, len(replacements))}, nil
}

func isSingleLineText(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || r == 0xfffe || r == 0xffff
	}) < 0
}

func (e *TextEditor) Result() ([]int, error) {
	for i, count := range e.counts {
		if count == 0 {
			return nil, &EditError{Kind: UnmatchedReplacement, Index: i}
		}
	}
	return append([]int{}, e.counts...), nil
}

func (e *TextEditor) nextMatch(s string) (int, int) {
	start, selected := len(s), -1
	for i, edit := range e.replacements {
		next := strings.Index(s, edit.Find)
		if next >= 0 && (selected < 0 || next < start || (next == start && len(edit.Find) > len(e.replacements[selected].Find))) {
			start, selected = next, i
		}
	}
	return start, selected
}

// Replace chooses the leftmost, longest original match and never rescans
// inserted text. New text takes the style of the first affected run.
func (e *TextEditor) Replace(parts []string) ([]string, bool) {
	text := strings.Join(parts, "")
	match, edit := e.nextMatch(text)
	if edit < 0 {
		return parts, false
	}
	out := make([]strings.Builder, len(parts))
	part, offset, consumed := 0, 0, 0
	advance := func(until int, copyText bool) {
		for consumed < until {
			n := min(until-consumed, len(parts[part])-offset)
			if copyText {
				out[part].WriteString(parts[part][offset : offset+n])
			}
			offset += n
			consumed += n
			for part < len(parts) && offset == len(parts[part]) {
				part++
				offset = 0
			}
		}
	}
	for edit >= 0 {
		advance(consumed+match, true)
		for part < len(parts) && offset == len(parts[part]) {
			part++
			offset = 0
		}
		replacement := e.replacements[edit]
		if replacement.Find == replacement.With {
			advance(consumed+len(replacement.Find), true)
		} else {
			out[part].WriteString(replacement.With)
			advance(consumed+len(replacement.Find), false)
		}
		e.counts[edit]++
		match, edit = e.nextMatch(text[consumed:])
	}
	advance(len(text), true)
	result := make([]string, len(out))
	changed := false
	for i := range out {
		result[i] = out[i].String()
		changed = changed || result[i] != parts[i]
	}
	return result, changed
}

// ReplaceDocument edits the supported text held in the document IR.
func (e *TextEditor) ReplaceDocument(doc *Document) {
	for i := range doc.Sections {
		sec := &doc.Sections[i]
		for j := range sec.Blocks {
			b := &sec.Blocks[j]
			if b.Paragraph != nil {
				e.paragraph(b.Paragraph)
			}
			if b.Table != nil {
				e.table(b.Table)
			}
		}
		for j := range sec.Headers {
			e.paragraphs(sec.Headers[j].Paragraphs)
		}
		for j := range sec.Footers {
			e.paragraphs(sec.Footers[j].Paragraphs)
		}
		if len(sec.Headers) == 0 {
			sec.Header = e.single(sec.Header)
		}
		if len(sec.Footers) == 0 {
			sec.Footer = e.single(sec.Footer)
		}
	}
}

func (e *TextEditor) single(s string) string {
	out, _ := e.Replace([]string{s})
	return out[0]
}

func (e *TextEditor) paragraphs(paragraphs []Paragraph) {
	for i := range paragraphs {
		e.paragraph(&paragraphs[i])
	}
}

func (e *TextEditor) paragraph(p *Paragraph) {
	texts := make([]string, len(p.Runs))
	for i, run := range p.Runs {
		texts[i] = run.Text
	}
	if len(texts) > 0 && strings.Join(texts, "") == p.Text {
		start := 0
		for i := range p.Runs {
			if p.Runs[i].AutoNum != nil {
				e.replaceRuns(p.Runs[start:i])
				start = i + 1
			}
		}
		e.replaceRuns(p.Runs[start:])
		for i := range p.Runs {
			texts[i] = p.Runs[i].Text
		}
		p.Text = strings.Join(texts, "")
	} else {
		p.Text = e.single(p.Text)
	}
}

func (e *TextEditor) replaceRuns(runs []TextRun) {
	parts := make([]string, len(runs))
	for i, run := range runs {
		parts[i] = run.Text
	}
	result, _ := e.Replace(parts)
	for i := range runs {
		runs[i].Text = result[i]
	}
}

func (e *TextEditor) table(t *Table) {
	for i := range t.Cells {
		c := &t.Cells[i]
		if len(c.Paragraphs) == 0 {
			c.Text = e.single(c.Text)
		} else {
			parts := make([]string, len(c.Paragraphs))
			changed := false
			for j := range c.Paragraphs {
				p := &c.Paragraphs[j]
				before := p.Text
				e.paragraph(p)
				parts[j] = p.Text
				changed = changed || before != p.Text
			}
			if changed {
				c.Text = strings.Join(parts, "\n")
			}
		}
		for _, nested := range c.Tables {
			e.table(nested)
		}
	}
}
