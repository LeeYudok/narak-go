package hwp

import (
	"fmt"
	"io"
	"strings"

	"narak/internal/docir"
)

// RenderOptions configures optional non-body controls included by RenderWithOptions.
type RenderOptions struct {
	// IncludeHeaders emits running header and footer paragraphs in reading order.
	IncludeHeaders bool
}

// Render writes the document body in reading order as Markdown: non-empty
// paragraphs become plain paragraphs, anchored tables (including tables nested
// inside cells or text boxes) become Markdown tables, text boxes ("gso ")
// render their paragraphs in reading order, and footnotes/endnotes render at
// section/document ends. Running headers/footers and hidden comments are
// omitted by default; use RenderWithOptions to include headers/footers.
func Render(w io.Writer, doc *Document) error {
	return RenderWithOptions(w, doc, RenderOptions{})
}

// RenderWithOptions renders doc as Markdown with the specified options.
func RenderWithOptions(w io.Writer, doc *Document, opts RenderOptions) error {
	r := &mdRenderer{w: w, marks: paragraphMarks(doc), includeHeaders: opts.IncludeHeaders}
	for si, section := range doc.Sections {
		paras, err := Paragraphs(section)
		if err != nil {
			return fmt.Errorf("hwp: section %d paragraphs: %w", si, err)
		}
		for _, p := range paras {
			r.renderParagraph(p)
		}
		r.flushNotes(r.footnotes, false)
		r.footnotes = nil
	}
	r.flushNotes(r.endnotes, true)
	return nil
}

type mdRenderer struct {
	w              io.Writer
	marks          paraMarks
	includeHeaders bool
	footnotes      []Note
	endnotes       []Note
}

func (r *mdRenderer) renderParagraph(p *Paragraph) {
	if txt := r.marks.text(p); txt != "" {
		fmt.Fprintf(r.w, "%s\n\n", txt)
	}
	r.renderNestedOnly(p)
}

func (r *mdRenderer) renderNestedOnly(p *Paragraph) {
	for _, t := range p.Tables {
		r.renderTable(t)
	}
	r.renderAnchoredControls(p)
}

func (r *mdRenderer) renderTable(t *Table) {
	before := t.Caption.Before()
	if before {
		r.writeCaption(t.Caption)
	}
	grid, merges := tableToGrid(t, r.marks)
	docir.WriteTable(r.w, grid, merges)
	if !before {
		r.writeCaption(t.Caption)
	}
	for _, c := range t.Cells {
		for _, cp := range c.Paragraphs {
			r.renderNestedOnly(cp)
		}
	}
}

func (r *mdRenderer) renderAnchoredControls(p *Paragraph) {
	if p.Record == nil {
		return
	}
	for _, c := range p.Record.Children {
		if c.Tag != TagCtrlHeader {
			continue
		}
		switch CtrlID(c.Data) {
		case "gso ":
			nested, err := listParagraphs(c.Children, nil)
			if err != nil {
				continue
			}
			for _, np := range nested {
				r.renderParagraph(np)
			}
		case "fn  ", "en  ":
			if note, ok := DecodeNote(c); ok {
				if note.IsEndNote {
					r.endnotes = append(r.endnotes, note)
				} else {
					r.footnotes = append(r.footnotes, note)
				}
			}
		case "head", "foot":
			if !r.includeHeaders {
				continue
			}
			label := "머리말"
			if CtrlID(c.Data) == "foot" {
				label = "꼬리말"
			}
			nested, err := listParagraphs(c.Children, nil)
			if err != nil {
				continue
			}
			for _, np := range nested {
				if txt := r.marks.text(np); txt != "" {
					fmt.Fprintf(r.w, "> [%s] %s\n\n", label, txt)
				}
			}
		}
	}
}

func (r *mdRenderer) flushNotes(notes []Note, isEndNote bool) {
	for i, n := range notes {
		num := int(n.Number)
		if num == 0 {
			num = i + 1
		}
		label := fmt.Sprintf("[^%d]", num)
		if isEndNote {
			label = fmt.Sprintf("[^endnote-%d]", num)
		}
		hasContent := false
		for _, np := range n.Paras {
			if r.marks.text(np) != "" || len(np.Tables) > 0 {
				hasContent = true
				break
			}
		}
		if !hasContent {
			continue
		}
		labeled := false
		for _, np := range n.Paras {
			if txt := r.marks.text(np); txt != "" {
				if !labeled {
					fmt.Fprintf(r.w, "%s: %s\n\n", label, txt)
					labeled = true
				} else {
					fmt.Fprintf(r.w, "%s\n\n", txt)
				}
			}
			if !labeled && len(np.Tables) > 0 {
				fmt.Fprintf(r.w, "%s:\n\n", label)
				labeled = true
			}
			r.renderNestedOnly(np)
		}
	}
}

func (r *mdRenderer) writeCaption(c Caption) {
	for _, p := range c.Paragraphs {
		if txt := r.marks.text(p); txt != "" {
			fmt.Fprintf(r.w, "%s\n\n", txt)
		}
	}
}

// docText normalises a paragraph's decoded text for Markdown: line, tab and
// non-breaking breaks become spaces, and private-use characters become the text
// they draw or, when that is unknown, are removed. It returns "" when the
// paragraph carried no visible text.
func docText(s string) string {
	return strings.TrimSpace(flattenText(s))
}

// flattenText is docText without the trimming, for pieces of a paragraph
// such as character-shape runs.
func flattenText(s string) string {
	s, _ = docir.ReadableText(s)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == 0xA0 {
			return ' '
		}
		return r
	}, s)
}

// UnreadableGlyphs counts the private-use characters of the text Render writes
// that have no Unicode equivalent and are left out.
func UnreadableGlyphs(doc *Document) int {
	total := 0
	for _, section := range doc.Sections {
		total += unreadableGlyphs(section)
	}
	return total
}

func unreadableGlyphs(recs []*Record) int {
	total := 0
	for _, r := range recs {
		if r.Tag == TagCtrlHeader {
			switch CtrlID(r.Data) {
			case "head", "foot", "tcmt":
				continue
			}
		}
		if r.Tag == TagParaText {
			if text, err := DecodeParaText(r.Data); err == nil {
				_, n := docir.ReadableText(text.Text)
				total += n
			}
		}
		total += unreadableGlyphs(r.Children)
	}
	return total
}

// isHWPFormat reports whether r is a private-use glyph HWP uses purely for
// layout: paragraph fill characters, merged-cell back-fills and unselected
// field placeholders. They carry no meaning and must not reach the output.
func isHWPFormat(r rune) bool {
	// BMP private use.
	if r >= 0xE000 && r <= 0xF8FF {
		return true
	}
	// Supplementary private-use planes A and B.
	return r >= 0xF0000 && r <= 0x10FFFD
}
