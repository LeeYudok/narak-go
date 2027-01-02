package hwp3

import (
	"fmt"
	"strings"

	"narak/internal/docir"
)

// Decode parses an HWP 3.0 document into a normalized docir.Document with
// one section.
func Decode(b []byte) (*docir.Document, error) {
	f, err := Parse(b)
	if err != nil {
		return nil, err
	}
	return f.Document(), nil
}

// Document converts the parsed file to the common IR. Each paragraph's text
// comes first, then the blocks of the objects anchored in it: tables (with
// their captions), the text of text boxes and footnotes, and picture
// captions. The first header and footer become the section's Header and
// Footer.
func (f File) Document() *docir.Document {
	sec := docir.Section{Name: "section0", PageDef: pageDef(f.Info)}
	var nc noteCollector
	sec.Blocks = appendBlocksWithNotes(nil, f.Paragraphs, &sec, &nc)
	sec.Blocks = nc.flush(sec.Blocks)
	doc := &docir.Document{Sections: []docir.Section{sec}}
	return doc.Normalize()
}

type noteEntry struct {
	isEndnote bool
	paras     []Paragraph
}

type noteCollector struct {
	footnotes []noteEntry
	endnotes  []noteEntry
}

func (nc *noteCollector) add(isEndnote bool, paras []Paragraph) {
	if isEndnote {
		nc.endnotes = append(nc.endnotes, noteEntry{isEndnote: true, paras: paras})
		return
	}
	nc.footnotes = append(nc.footnotes, noteEntry{paras: paras})
}

func (nc *noteCollector) flush(out []docir.Block) []docir.Block {
	flushList := func(list []noteEntry, endnote bool) {
		for i, n := range list {
			lines := textLines(n.paras)
			if len(lines) == 0 {
				continue
			}
			label := fmt.Sprintf("[^%d]", i+1)
			if endnote {
				label = fmt.Sprintf("[^endnote-%d]", i+1)
			}
			out = append(out, docir.Block{Paragraph: &docir.Paragraph{Text: label + ": " + strings.Join(lines, " ")}})
		}
	}
	flushList(nc.footnotes, false)
	flushList(nc.endnotes, true)
	nc.footnotes = nil
	nc.endnotes = nil
	return out
}

// pageDef converts the 문서 정보 page setup (1/1800 inch) to HWPUNIT
// (1/7200 inch). Like the other readers it leaves PageDef nil for the
// default A4 portrait layout.
func pageDef(d DocInfo) *docir.PageDef {
	pd := docir.PageDef{
		Width:        uint32(d.PaperWidth) * 4,
		Height:       uint32(d.PaperLength) * 4,
		MarginLeft:   uint32(d.LeftMargin) * 4,
		MarginRight:  uint32(d.RightMargin) * 4,
		MarginTop:    uint32(d.TopMargin) * 4,
		MarginBottom: uint32(d.BottomMargin) * 4,
		HeaderMargin: uint32(d.HeaderLength) * 4,
		FooterMargin: uint32(d.FooterLength) * 4,
		Landscape:    d.PaperDirection != 0,
	}
	if pd == defaultPageDef() {
		return nil
	}
	return &pd
}

// defaultPageDef is the A4 portrait layout the IR assumes when a section
// has no PageDef.
func defaultPageDef() docir.PageDef {
	return docir.PageDef{
		Width: 59528, Height: 84188,
		MarginLeft: 8504, MarginRight: 8504,
		MarginTop: 5668, MarginBottom: 4252,
		HeaderMargin: 4252, FooterMargin: 4252,
	}
}

// appendBlocks appends the blocks of paras to out. Header, footer and page
// number controls update sec instead.
func appendBlocks(out []docir.Block, paras []Paragraph, sec *docir.Section) []docir.Block {
	var nc noteCollector
	out = appendBlocksWithNotes(out, paras, sec, &nc)
	return nc.flush(out)
}

func appendBlocksWithNotes(out []docir.Block, paras []Paragraph, sec *docir.Section, nc *noteCollector) []docir.Block {
	for _, p := range paras {
		out = appendParagraph(out, p.Text)
		for _, c := range p.Controls {
			if c.CaptionTop {
				out = appendBlocksWithNotes(out, c.Caption, sec, nc)
			}
			switch c.Kind {
			case CtrlTable:
				out = append(out, docir.Block{Table: tableToIR(c.Table)})
			case CtrlTextBox, CtrlPicture:
				out = appendBlocksWithNotes(out, c.Paragraphs, sec, nc)
			case CtrlNote:
				nc.add(c.IsEndnote, c.Paragraphs)
			case CtrlHeader:
				if sec.Header == "" {
					sec.Header = strings.Join(textLines(c.Paragraphs), " ")
				}
			case CtrlFooter:
				if sec.Footer == "" {
					sec.Footer = strings.Join(textLines(c.Paragraphs), " ")
				}
			case CtrlPageNumber:
				sec.PageNum = true
			}
			if !c.CaptionTop {
				out = appendBlocksWithNotes(out, c.Caption, sec, nc)
			}
		}
	}
	return out
}

func appendParagraph(out []docir.Block, text string) []docir.Block {
	if t := cleanText(text); t != "" {
		out = append(out, docir.Block{Paragraph: &docir.Paragraph{Text: t}})
	}
	return out
}

// tableToIR converts a table. A cell's text is its non-empty lines joined by
// newlines; a cell with more than one line also lists them as Paragraphs,
// as the HWP 5.0 reader does. Tables nested in a cell contribute their text
// lines to it.
func tableToIR(t Table) *docir.Table {
	out := &docir.Table{Rows: t.Rows, Cols: t.Cols, Cells: make([]docir.Cell, 0, len(t.Cells))}
	for _, c := range t.Cells {
		lines := textLines(c.Paragraphs)
		cell := docir.Cell{
			Row: c.Row, Col: c.Col, RowSpan: c.RowSpan, ColSpan: c.ColSpan,
			Text: strings.Join(lines, "\n"),
		}
		if len(lines) > 1 {
			cell.Paragraphs = make([]docir.Paragraph, len(lines))
			for i, l := range lines {
				cell.Paragraphs[i] = docir.Paragraph{Text: l}
			}
		}
		out.Cells = append(out.Cells, cell)
	}
	return out
}

// textLines returns the cleaned non-empty text of paras and of everything
// anchored in them, one entry per paragraph.
func textLines(paras []Paragraph) []string {
	var lines []string
	for _, p := range paras {
		for _, c := range p.Controls {
			if c.CaptionTop {
				lines = append(lines, textLines(c.Caption)...)
			}
		}
		if t := cleanText(p.Text); t != "" {
			lines = append(lines, t)
		}
		for _, c := range p.Controls {
			switch c.Kind {
			case CtrlTable:
				for _, cell := range c.Table.Cells {
					lines = append(lines, textLines(cell.Paragraphs)...)
				}
			case CtrlTextBox, CtrlNote, CtrlPicture:
				lines = append(lines, textLines(c.Paragraphs)...)
			}
			if !c.CaptionTop {
				lines = append(lines, textLines(c.Caption)...)
			}
		}
	}
	return lines
}

// cleanText turns private-use characters into the text they draw, drops the
// ones that draw no known text, flattens tabs, newlines and no-break spaces to
// spaces, and trims the result.
func cleanText(s string) string {
	s, _ = docir.ReadableText(s)
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || r == 0xA0 {
			return ' '
		}
		return r
	}, s))
}

// unreadable counts the private-use characters cleanText leaves out of paras
// and of everything anchored in them that Document keeps.
func unreadable(paras []Paragraph) int {
	total := 0
	for _, p := range paras {
		_, n := docir.ReadableText(p.Text)
		total += n
		for _, c := range p.Controls {
			if c.Kind == CtrlComment {
				continue
			}
			total += unreadable(c.Paragraphs) + unreadable(c.Caption)
			for _, cell := range c.Table.Cells {
				total += unreadable(cell.Paragraphs)
			}
		}
	}
	return total
}
