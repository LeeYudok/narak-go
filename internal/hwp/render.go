package hwp

import (
	"fmt"
	"io"
	"strings"

	"narak/internal/docir"
	"narak/internal/eqedit"
	"narak/internal/xlsx/model"
)

// Render writes the document body in reading order as Markdown: non-empty
// paragraphs become plain paragraphs, anchored tables (including tables nested
// inside cells or text boxes) become Markdown tables, text boxes ("gso ")
// render their paragraphs in reading order, and footnotes/endnotes render at
// section/document ends. Running headers/footers and hidden comments are
// omitted. Private-use glyphs HWP uses purely for layout (paragraph fills,
// merged-cell or field placeholders) are dropped, and paragraphs that decode
// to only those glyphs are skipped, so alignment-only paragraphs never leak
// garbage into output.
func Render(w io.Writer, doc *Document) error {
	r := &mdRenderer{w: w}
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
	w         io.Writer
	footnotes []Note
	endnotes  []Note
}

func (r *mdRenderer) renderParagraph(p *Paragraph) {
	if txt := docText(p.Text); txt != "" {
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
		writeCaption(r.w, t.Caption)
	}
	grid, merges := tableToGrid(t)
	writeTable(r.w, grid, merges)
	if !before {
		writeCaption(r.w, t.Caption)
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
		case "eqed":
			if script, ok := DecodeEqEdit(c); ok {
				if md := eqedit.ToInlineMarkdown(script); md != "" {
					fmt.Fprintf(r.w, "\n%s\n", md)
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
			if docText(np.Text) != "" || len(np.Tables) > 0 {
				hasContent = true
				break
			}
		}
		if !hasContent {
			continue
		}
		labeled := false
		for _, np := range n.Paras {
			if txt := docText(np.Text); txt != "" {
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

func writeCaption(w io.Writer, c Caption) {
	for _, p := range c.Paragraphs {
		if txt := docText(p.Text); txt != "" {
			fmt.Fprintf(w, "%s\n\n", txt)
		}
	}
}

// docText normalises a paragraph's decoded text for Markdown: line, tab and
// non-breaking breaks become spaces and private-use formatting glyphs are
// removed. It returns "" when the paragraph carried no visible text.
func docText(s string) string {
	return strings.TrimSpace(flattenText(s))
}

// flattenText is docText without the trimming, for pieces of a paragraph
// such as character-shape runs.
func flattenText(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch {
		case r == '\n', r == '\t', r == 0xA0:
			b.WriteByte(' ')
		case isHWPFormat(r):
			// formatting glyph; drop
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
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

func writeTable(w io.Writer, grid [][]string, merges []model.MergeRange) {
	cols := 0
	for _, row := range grid {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		cols = 1
	}
	if len(grid) == 0 {
		fmt.Fprintf(w, "|%s|\n", mdCells(make([]string, cols)))
		fmt.Fprintf(w, "|%s\n", separator(cols))
		fmt.Fprintln(w)
		return
	}
	if docir.HasMergedCells(len(grid), cols, merges) {
		docir.WriteHTMLTable(w, grid, merges)
		fmt.Fprint(w, "\n\n")
		return
	}
	// The first grid row is the table header.
	fmt.Fprintf(w, "|%s|\n", mdCells(rowCells(grid[0], cols)))
	fmt.Fprintf(w, "|%s\n", separator(cols))
	// Track continuation rows of populated cells that span multiple rows.
	spanChanges := make([]int, len(grid)+1)
	for _, merge := range merges {
		if merge.R1 > merge.R0 && docText(grid[merge.R0][merge.C0]) != "" {
			spanChanges[merge.R0+1]++
			spanChanges[merge.R1+1]--
		}
	}
	activeSpans := 0
	for row := 1; row < len(grid); row++ {
		activeSpans += spanChanges[row]
		if activeSpans > 0 && emptyRow(grid[row]) {
			continue
		}
		fmt.Fprintf(w, "|%s|\n", mdCells(rowCells(grid[row], cols)))
	}
	fmt.Fprintln(w)
}

func rowCells(row []string, cols int) []string {
	out := make([]string, cols)
	for i := 0; i < cols && i < len(row); i++ {
		out[i] = row[i]
	}
	return out
}

func separator(cols int) string { return strings.Repeat("---|", cols) }

func emptyRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func mdCells(cells []string) string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = mdCell(c)
	}
	return strings.Join(out, "|")
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}
