// Package odf extracts content from OpenDocument Spreadsheet (.ods) and
// Text (.odt) files. OpenDocument is a zip + XML container; the body lives in
// content.xml. Only the standard library (archive/zip, encoding/xml) is used.
//
// .ods -> each table:table becomes a Markdown table.
// .odt -> headings, lists, hyperlinks, footnotes, images, paragraphs and tables in reading order.
package odf

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"narak/internal/docir"
)

const maxRepeat = 256

// element is one node of the parsed XML tree. local is the tag name without
// its namespace prefix; name is the optional `...:name` attribute; attrs holds
// all local-name attributes. Text nodes (character data) are stored as child
// elements with local "#text", so the parts of a paragraph keep their original
// document order even when inline spans interleave with plain text.
type element struct {
	local string
	name  string
	attrs map[string]string
	text  string
	kids  []*element
}

func (e *element) attr(local string) string {
	if e == nil || e.attrs == nil {
		return ""
	}
	return e.attrs[local]
}

func (e *element) attrInt(local string, def int) int {
	v := strings.TrimSpace(e.attr(local))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// parseTree decodes an XML document into an element tree. Character data is
// kept in document order as "#text" children, not merged into the parent, so
// inline formatting runs are not reordered.
func parseTree(r io.Reader) (*element, error) {
	dec := xml.NewDecoder(r)
	root := &element{}
	stack := []*element{root}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			e := &element{local: t.Name.Local}
			if len(t.Attr) > 0 {
				e.attrs = make(map[string]string, len(t.Attr))
				for _, a := range t.Attr {
					e.attrs[a.Name.Local] = a.Value
					if a.Name.Local == "name" {
						e.name = a.Value
					}
				}
			}
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, e)
			stack = append(stack, e)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, &element{local: "#text", text: string(t)})
		}
	}
	if len(root.kids) == 0 {
		return nil, errors.New("odf: content.xml is empty")
	}
	return root, nil
}

// findElements returns every node (excluding text nodes) whose local tag name
// equals local, in document order.
func findElements(e *element, local string) []*element {
	var out []*element
	if e == nil {
		return out
	}
	var walk func(n *element)
	walk = func(n *element) {
		if n.local != "#text" && n.local == local {
			out = append(out, n)
		}
		for _, c := range n.kids {
			walk(c)
		}
	}
	walk(e)
	return out
}

type odfNote struct {
	id   string
	text string
}

type odfComment struct {
	author string
	text   string
}

// textOf concatenates the visible text of a node in document order. Inline
// break, tab and soft-hyphen nodes become spaces; links become Markdown links.
func textOf(e *element) string {
	return textOfWithNotes(e, nil, nil)
}

func textOfWithNotes(e *element, notes *[]odfNote, comments *[]odfComment) string {
	var b strings.Builder
	var walk func(n *element)
	walk = func(n *element) {
		if n.local == "#text" {
			b.WriteString(n.text)
			return
		}
		switch n.local {
		case "tab", "line-break", "s":
			b.WriteByte(' ')
			return
		case "a":
			href := strings.TrimSpace(n.attr("href"))
			var lb strings.Builder
			for _, c := range n.kids {
				lb.WriteString(textOfWithNotes(c, notes, comments))
			}
			label := collapseSpaces(strings.TrimSpace(lb.String()))
			if isSafeODFHref(href) && label != "" {
				b.WriteString("[" + label + "](" + docir.URLTarget(href) + ")")
			} else {
				b.WriteString(label)
			}
			return
		case "annotation":
			if comments != nil {
				var author string
				var bodyParts []string
				for _, c := range n.kids {
					switch c.local {
					case "creator":
						author = strings.TrimSpace(textOf(c))
					case "date":
						// metadata timestamp omitted from inline body
					case "p":
						if txt := textOf(c); txt != "" {
							bodyParts = append(bodyParts, txt)
						}
					}
				}
				if len(bodyParts) > 0 {
					*comments = append(*comments, odfComment{
						author: author,
						text:   strings.Join(bodyParts, " "),
					})
				}
			}
			return
		case "note":
			if notes != nil {
				id := ""
				var bodyParts []string
				for _, c := range n.kids {
					switch c.local {
					case "note-citation":
						id = strings.TrimSpace(textOf(c))
					case "note-body":
						if txt := textOf(c); txt != "" {
							bodyParts = append(bodyParts, txt)
						}
					}
				}
				if len(bodyParts) > 0 {
					if id == "" {
						id = strconv.Itoa(len(*notes) + 1)
					}
					*notes = append(*notes, odfNote{id: id, text: strings.Join(bodyParts, " ")})
					b.WriteString("[^" + id + "]")
				}
				return
			}
		}
		for _, c := range n.kids {
			walk(c)
		}
	}
	walk(e)
	return collapseSpaces(strings.TrimSpace(b.String()))
}

func isSafeODFHref(href string) bool {
	if href == "" || strings.HasPrefix(href, "#") {
		return false
	}
	lower := strings.ToLower(href)
	return !strings.HasPrefix(lower, "javascript:") && !strings.HasPrefix(lower, "vbscript:")
}

// collapseSpaces trims surrounding whitespace and collapses runs of ASCII
// spaces (the ODF soft-hyphen/break markers are already converted).
func collapseSpaces(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		b.WriteRune(r)
		space = false
	}
	return strings.TrimSpace(b.String())
}

type odfCell struct {
	text    string
	colSpan int
	rowSpan int
	covered bool
}

// tableRows extracts the cell texts of a table:table as a 2D slice, supporting
// number-columns-repeated, number-rows-repeated, number-columns-spanned, and
// number-rows-spanned, and dropping empty rows and columns.
func tableRows(t *element) [][]string {
	var rawRows [][]odfCell

	var walkRows func(n *element)
	walkRows = func(n *element) {
		for _, c := range n.kids {
			switch c.local {
			case "table-row":
				rowCells := parseODFRow(c)
				if len(rowCells) == 0 {
					continue
				}
				nonEmpty := false
				for _, cell := range rowCells {
					if cell.text != "" {
						nonEmpty = true
						break
					}
				}
				if !nonEmpty {
					continue
				}
				rep := c.attrInt("number-rows-repeated", 1)
				if rep < 1 {
					rep = 1
				}
				if rep > maxRepeat {
					rep = maxRepeat
				}
				for k := 0; k < rep; k++ {
					cp := make([]odfCell, len(rowCells))
					copy(cp, rowCells)
					rawRows = append(rawRows, cp)
				}
			case "table-header-rows", "table-row-group":
				walkRows(c)
			}
		}
	}
	walkRows(t)
	if len(rawRows) == 0 {
		return nil
	}

	cols := 0
	for _, r := range rawRows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return nil
	}
	grid := make([][]string, len(rawRows))
	filled := make([][]bool, len(rawRows))
	for i := range grid {
		grid[i] = make([]string, cols)
		filled[i] = make([]bool, cols)
	}
	for r, row := range rawRows {
		for c, cell := range row {
			if c >= cols {
				break
			}
			if cell.covered {
				continue
			}
			for dr := 0; dr < cell.rowSpan && r+dr < len(rawRows); dr++ {
				for dc := 0; dc < cell.colSpan && c+dc < cols; dc++ {
					if !filled[r+dr][c+dc] || (dr == 0 && dc == 0) {
						grid[r+dr][c+dc] = cell.text
						filled[r+dr][c+dc] = true
					}
				}
			}
		}
	}
	return pruneEmptyColumns(grid)
}

func parseODFRow(rowEl *element) []odfCell {
	var cells []odfCell
	for _, c := range rowEl.kids {
		if c.local != "table-cell" && c.local != "covered-table-cell" {
			continue
		}
		covered := c.local == "covered-table-cell"
		var parts []string
		if !covered {
			for _, p := range findElements(c, "p") {
				if txt := textOf(p); txt != "" {
					parts = append(parts, txt)
				}
			}
		}
		txt := strings.TrimSpace(strings.Join(parts, " "))
		rep := c.attrInt("number-columns-repeated", 1)
		if rep < 1 {
			rep = 1
		}
		if rep > maxRepeat {
			rep = maxRepeat
		}
		cs := c.attrInt("number-columns-spanned", 1)
		if cs < 1 {
			cs = 1
		}
		rs := c.attrInt("number-rows-spanned", 1)
		if rs < 1 {
			rs = 1
		}
		for k := 0; k < rep; k++ {
			cells = append(cells, odfCell{text: txt, colSpan: cs, rowSpan: rs, covered: covered})
		}
	}
	// Trim trailing empty cells (LibreOffice Calc writes repeated=1024 empty trailing cells).
	for len(cells) > 0 && cells[len(cells)-1].text == "" && !cells[len(cells)-1].covered {
		cells = cells[:len(cells)-1]
	}
	return cells
}

// pruneEmptyColumns removes columns where every row cell is empty.
func pruneEmptyColumns(rows [][]string) [][]string {
	if len(rows) == 0 {
		return rows
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	keep := make([]bool, cols)
	for j := 0; j < cols; j++ {
		for _, r := range rows {
			if j < len(r) && r[j] != "" {
				keep[j] = true
				break
			}
		}
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		var nr []string
		for j := 0; j < cols && j < len(r); j++ {
			if keep[j] {
				nr = append(nr, r[j])
			}
		}
		out[i] = nr
	}
	return out
}

// openDocument opens the .ods/.odt zip and returns the parsed content root and
// the zip handle (caller must Close it).
func openDocument(path string) (*element, *zip.ReadCloser, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, nil, err
	}
	if err := docir.CheckZipLimits(&zr.Reader); err != nil {
		zr.Close()
		return nil, nil, fmt.Errorf("odf: open %s: %w", path, err)
	}
	var rc io.ReadCloser
	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(f.Name), "content.xml") {
			rc, err = f.Open()
			break
		}
	}
	if err != nil {
		zr.Close()
		return nil, nil, err
	}
	if rc == nil {
		zr.Close()
		return nil, nil, errors.New("odf: content.xml not found")
	}
	root, perr := parseTree(rc)
	rc.Close()
	if perr != nil {
		zr.Close()
		return nil, nil, perr
	}
	return root, zr, nil
}
