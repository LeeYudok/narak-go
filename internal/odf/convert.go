package odf

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"narak/internal/docir"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ConvertFile converts a .ods spreadsheet or .odt text document to Markdown
// and writes it to outDir. When outDir is empty the output is stored next to
// the source file.
func ConvertFile(path, outDir string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".ods":
		return ConvertSpreadsheet(path, outDir)
	case ".odt":
		return ConvertText(path, outDir)
	default:
		return fmt.Errorf("odf: unsupported extension %q", ext)
	}
}

// ConvertSpreadsheet renders every table:table in an .ods as a Markdown table.
// It does not look at the file extension.
func ConvertSpreadsheet(path, outDir string) error {
	root, zr, err := openDocument(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	tables := findElements(root, "table")
	if len(tables) == 0 {
		return errors.New("odf: spreadsheet has no table")
	}
	out := docir.MarkdownOutPath(path, outDir)
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create output %s: %w", out, err)
	}
	defer f.Close()
	for i, t := range tables {
		name := "표 " + strconv.Itoa(i+1)
		if strings.TrimSpace(t.name) != "" {
			name = t.name
		}
		if err := writeHeading(f, name); err != nil {
			return err
		}
		if err := writeTable(f, tableRows(t)); err != nil {
			return err
		}
	}
	return nil
}

// odtItem is one block of an .odt body: a paragraph/heading/list item, a table,
// or an embedded image.
type odtItem struct {
	isTable   bool
	isImage   bool
	heading   int
	listDepth int
	text      string
	table     *element
	mediaPath string
	alt       string
	relPath   string
}

// ConvertText renders the body paragraphs, headings, lists, footnotes, images,
// and tables of an .odt in order. It does not look at the file extension.
func ConvertText(path, outDir string) error {
	root, zr, err := openDocument(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	body := findBodyText(root)
	var items []odtItem
	var notes []odfNote
	var comments []odfComment

	var walk func(n *element, listDepth int)
	walk = func(n *element, listDepth int) {
		switch n.local {
		case "h":
			if text := textOfWithNotes(n, &notes, &comments); text != "" {
				lvl := n.attrInt("outline-level", 1)
				if lvl < 1 {
					lvl = 1
				}
				if lvl > 6 {
					lvl = 6
				}
				items = append(items, odtItem{heading: lvl, text: text})
			}
			return
		case "p":
			if text := textOfWithNotes(n, &notes, &comments); text != "" {
				items = append(items, odtItem{listDepth: listDepth, text: text})
			}
			for _, frame := range findElements(n, "frame") {
				if it, ok := frameImage(frame); ok {
					items = append(items, it)
				}
			}
			return
		case "list":
			for _, c := range n.kids {
				walk(c, listDepth+1)
			}
			return
		case "frame":
			if it, ok := frameImage(n); ok {
				items = append(items, it)
			}
			for _, c := range n.kids {
				if c.local == "text-box" {
					walk(c, listDepth)
				}
			}
			return
		case "table":
			items = append(items, odtItem{isTable: true, table: n})
			return
		}
		for _, c := range n.kids {
			walk(c, listDepth)
		}
	}
	if body != nil {
		for _, n := range body.kids {
			walk(n, 0)
		}
	}
	if len(items) == 0 {
		return errors.New("odf: text document has no paragraphs or tables")
	}

	out := docir.MarkdownOutPath(path, outDir)
	if err := extractODFImages(zr, out, items); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create output %s: %w", out, err)
	}
	defer f.Close()
	tableIdx := 0
	for _, it := range items {
		switch {
		case it.isTable:
			tableIdx++
			if err := writeHeading(f, "표 "+strconv.Itoa(tableIdx)); err != nil {
				return err
			}
			if err := writeTable(f, tableRows(it.table)); err != nil {
				return err
			}
		case it.isImage:
			alt := strings.ReplaceAll(strings.TrimSpace(it.alt), "[", " ")
			alt = strings.ReplaceAll(alt, "]", " ")
			if alt == "" {
				alt = "image"
			}
			target := it.relPath
			if target == "" {
				target = "image"
			}
			if _, err := io.WriteString(f, "!["+alt+"]("+docir.FileTarget(target)+")\n\n"); err != nil {
				return err
			}
		case it.heading > 0:
			if _, err := io.WriteString(f, strings.Repeat("#", it.heading)+" "+it.text+"\n\n"); err != nil {
				return err
			}
		case it.listDepth > 0:
			indent := strings.Repeat("  ", it.listDepth-1)
			if _, err := io.WriteString(f, indent+"- "+it.text+"\n"); err != nil {
				return err
			}
		default:
			if _, err := io.WriteString(f, it.text+"\n\n"); err != nil {
				return err
			}
		}
	}
	if len(notes) > 0 {
		if _, err := io.WriteString(f, "\n"); err != nil {
			return err
		}
		for _, n := range notes {
			if _, err := io.WriteString(f, "[^"+n.id+"]: "+n.text+"\n"); err != nil {
				return err
			}
		}
	}
	if len(comments) > 0 {
		if _, err := io.WriteString(f, "\n## Comments\n\n"); err != nil {
			return err
		}
		for _, c := range comments {
			line := "- " + c.text + "\n"
			if c.author != "" {
				line = "- **" + c.author + "**: " + c.text + "\n"
			}
			if _, err := io.WriteString(f, line); err != nil {
				return err
			}
		}
	}
	return nil
}

func frameImage(frame *element) (odtItem, bool) {
	var mediaPath, alt string
	for _, c := range frame.kids {
		switch c.local {
		case "image":
			if href := strings.TrimSpace(c.attr("href")); href != "" {
				mediaPath = strings.TrimPrefix(href, "./")
			}
		case "title", "desc":
			if alt == "" {
				alt = strings.TrimSpace(textOf(c))
			}
		}
	}
	if mediaPath == "" {
		return odtItem{}, false
	}
	if alt == "" {
		alt = strings.TrimSpace(frame.name)
	}
	if alt == "" {
		alt = "image"
	}
	return odtItem{isImage: true, mediaPath: mediaPath, alt: alt}, true
}

func extractODFImages(zr *zip.ReadCloser, mdOut string, items []odtItem) error {
	byName := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		byName[zf.Name] = zf
	}
	assetDir := strings.TrimSuffix(mdOut, ".md") + "_assets"
	assetBase := filepath.Base(assetDir)
	created := false
	seq := 0
	for i := range items {
		if !items[i].isImage || items[i].mediaPath == "" {
			continue
		}
		zf := byName[items[i].mediaPath]
		if zf == nil {
			continue
		}
		if !created {
			if err := os.MkdirAll(assetDir, 0o755); err != nil {
				return fmt.Errorf("create asset dir: %w", err)
			}
			created = true
		}
		seq++
		ext := filepath.Ext(items[i].mediaPath)
		if ext == "" {
			ext = ".bin"
		}
		name := fmt.Sprintf("image%d%s", seq, ext)
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		dst, err := os.Create(filepath.Join(assetDir, name))
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(dst, rc)
		_ = rc.Close()
		_ = dst.Close()
		if copyErr != nil {
			return copyErr
		}
		items[i].relPath = assetBase + "/" + name
	}
	return nil
}

// findBodyText returns the office:text node that holds the .odt body. It is
// the "text" element that contains paragraph/table descendants (style and
// header/footer elements do not).
func findBodyText(root *element) *element {
	for _, e := range findElements(root, "text") {
		has := false
		for _, l := range []string{"p", "h", "table", "list"} {
			if len(findElements(e, l)) > 0 {
				has = true
				break
			}
		}
		if has {
			return e
		}
	}
	return nil
}

// writeHeading writes a markdown heading.
func writeHeading(w io.Writer, name string) error {
	_, err := io.WriteString(w, "\n## "+name+"\n")
	return err
}

// writeTable writes a 2D cell slice as a markdown table, first row as header.
func writeTable(w io.Writer, rows [][]string) error {
	if len(rows) == 0 {
		return nil
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	for i, r := range rows {
		cells := make([]string, cols)
		for j, c := range r {
			cells[j] = mdCell(c)
		}
		if _, err := io.WriteString(w, "|"+strings.Join(cells, "|")+"|\n"); err != nil {
			return err
		}
		if i == 0 {
			if _, err := io.WriteString(w, "|"+strings.Repeat("---|", cols)+"\n"); err != nil {
				return err
			}
		}
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// mdCell escapes a cell value for a markdown table row.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}
