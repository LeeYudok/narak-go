package docx

import (
	"io"
	"strings"

	"narak/internal/docir"
)

// WriteMarkdown renders a parsed document to the supplied writer: headers,
// title, ordered blocks (paragraphs, tables, images), footnotes, endnotes,
// comments, and footers.
func WriteMarkdown(w io.Writer, doc *Document) error {
	for _, h := range doc.Headers {
		if txt := strings.TrimSpace(h); txt != "" {
			if _, err := io.WriteString(w, "> "+txt+"\n\n"); err != nil {
				return err
			}
		}
	}
	if doc.Title != "" {
		if _, err := io.WriteString(w, `# `+doc.Title+"\n\n"); err != nil {
			return err
		}
	}
	for _, b := range doc.Blocks {
		if b.Para != nil {
			if err := writeParagraph(w, b.Para); err != nil {
				return err
			}
		}
		if b.Table != nil {
			if err := writeTable(w, b.Table); err != nil {
				return err
			}
		}
		if b.Image != nil {
			if err := writeImage(w, b.Image); err != nil {
				return err
			}
		}
	}
	if len(doc.Footnotes) > 0 {
		for _, fn := range doc.Footnotes {
			if _, err := io.WriteString(w, "[^"+fn.ID+"]: "+fn.Text+"\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	if len(doc.Endnotes) > 0 {
		for _, en := range doc.Endnotes {
			if _, err := io.WriteString(w, "[^e"+en.ID+"]: "+en.Text+"\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	if len(doc.Comments) > 0 {
		if _, err := io.WriteString(w, "## Comments\n\n"); err != nil {
			return err
		}
		for _, c := range doc.Comments {
			line := "- " + c.Text + "\n"
			if c.Author != "" {
				line = "- **" + c.Author + "**: " + c.Text + "\n"
			}
			if _, err := io.WriteString(w, line); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	for _, ft := range doc.Footers {
		if txt := strings.TrimSpace(ft); txt != "" {
			if _, err := io.WriteString(w, "> "+txt+"\n\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeParagraph renders one paragraph as a heading, list item, or body line.
func writeParagraph(w io.Writer, p *Paragraph) error {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		return nil
	}
	if p.Heading > 0 {
		_, err := io.WriteString(w, strings.Repeat(`#`, p.Heading)+` `+text+"\n\n")
		return err
	}
	if p.List {
		marker := `- `
		if p.Ordered {
			marker = `1. `
		}
		if p.Indent > 0 {
			marker = strings.Repeat(`  `, p.Indent) + marker
		}
		_, err := io.WriteString(w, marker+text+"\n")
		return err
	}
	_, err := io.WriteString(w, text+"\n\n")
	return err
}

func writeImage(w io.Writer, img *ImageRef) error {
	alt := strings.ReplaceAll(strings.TrimSpace(img.Alt), "[", " ")
	alt = strings.ReplaceAll(alt, "]", " ")
	if alt == "" {
		alt = "image"
	}
	target := img.RelPath
	if target == "" {
		target = "image"
	}
	_, err := io.WriteString(w, "!["+alt+"]("+docir.FileTarget(target)+")\n\n")
	return err
}

// writeTable renders a Word table as a markdown table, padding every row to
// the widest row. Cells escape pipes so the table stays valid.
func writeTable(w io.Writer, t *Table) error {
	cols := 0
	for _, r := range t.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return nil
	}
	for i, r := range t.Rows {
		cells := make([]string, cols)
		for j, c := range r {
			cells[j] = escapeCell(c)
		}
		for j := len(r); j < cols; j++ {
			cells[j] = ``
		}
		if _, err := io.WriteString(w, `|`+strings.Join(cells, `|`)+`|`+"\n"); err != nil {
			return err
		}
		if i == 0 {
			sep := make([]string, cols)
			for j := range sep {
				sep[j] = `---`
			}
			if _, err := io.WriteString(w, `|`+strings.Join(sep, `|`)+`|`+"\n"); err != nil {
				return err
			}
		}
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// escapeCell makes a cell safe inside a markdown table pipe-delimited row.
func escapeCell(s string) string {
	s = strings.ReplaceAll(s, `|`, `\|`)
	s = strings.ReplaceAll(s, "\n", `<br>`)
	return strings.TrimSpace(s)
}
