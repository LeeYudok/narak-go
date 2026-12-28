package odf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"narak/internal/docir"
)

// Codec implements docir.Codec for OpenDocument Text (.odt) documents.
type Codec struct{}

func (Codec) Format() string { return "odt" }

// Encode serializes a Document IR into a deterministic ODF .odt archive.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// mimetype must be first and stored uncompressed per ODF spec.
	if err := docir.AddZipEntry(zw, "mimetype", zip.Store, []byte("application/vnd.oasis.opendocument.text")); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "META-INF/manifest.xml", zip.Deflate, []byte(odtManifestXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "content.xml", zip.Deflate, []byte(buildODTContentXML(nd))); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close odt zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode parses an .odt byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("open odt zip: %w", err)
	}
	if err := docir.CheckZipLimits(zr); err != nil {
		return nil, fmt.Errorf("open odt zip: %w", err)
	}
	var contentFile *zip.File
	for _, f := range zr.File {
		if f.Name == "content.xml" {
			contentFile = f
			break
		}
	}
	if contentFile == nil {
		return nil, fmt.Errorf("content.xml not found")
	}
	rc, err := contentFile.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	root, err := parseTree(rc)
	if err != nil {
		return nil, err
	}
	body := findBodyText(root)
	if body == nil {
		return nil, fmt.Errorf("office:text not found")
	}

	sec := docir.Section{Name: "section0"}
	for _, ch := range body.kids {
		switch ch.local {
		case "h", "p":
			txt := collapseSpaces(textOf(ch))
			if txt == "" {
				continue
			}
			sec.Blocks = append(sec.Blocks, docir.Block{
				Paragraph: &docir.Paragraph{Text: txt},
			})
		case "table":
			rows := tableRows(ch)
			if len(rows) == 0 {
				continue
			}
			sec.Blocks = append(sec.Blocks, docir.Block{
				Table: rowsToIRTable(rows),
			})
		}
	}
	return (&docir.Document{Sections: []docir.Section{sec}}).Normalize(), nil
}

// WriteFile encodes doc as .odt and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes an .odt file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromMarkdown(md))
}

func buildODTContentXML(doc *docir.Document) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" office:version="1.2">`)
	b.WriteString(`<office:body><office:text>`)
	for _, sec := range doc.Sections {
		for _, blk := range sec.Blocks {
			if blk.Paragraph != nil {
				if blk.Paragraph.Heading > 0 {
					fmt.Fprintf(&b, `<text:h text:outline-level="%d">%s</text:h>`, blk.Paragraph.Heading, docir.EscapeXML(blk.Paragraph.Text))
				} else {
					fmt.Fprintf(&b, `<text:p>%s</text:p>`, docir.EscapeXML(blk.Paragraph.Text))
				}
			} else if blk.Table != nil {
				writeODTTable(&b, blk.Table)
			}
		}
	}
	b.WriteString(`</office:text></office:body></office:document-content>` + "\n")
	return b.String()
}

func writeODTTable(b *strings.Builder, t *docir.Table) {
	b.WriteString(`<table:table>`)
	byRow := make(map[int][]docir.Cell)
	for _, c := range t.Cells {
		byRow[c.Row] = append(byRow[c.Row], c)
	}
	for r := 0; r < t.Rows; r++ {
		rowCells := byRow[r]
		sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
		b.WriteString(`<table:table-row>`)
		for _, c := range rowCells {
			fmt.Fprintf(b, `<table:table-cell><text:p>%s</text:p></table:table-cell>`, docir.EscapeXML(c.Text))
		}
		b.WriteString(`</table:table-row>`)
	}
	b.WriteString(`</table:table>`)
}

func rowsToIRTable(rows [][]string) *docir.Table {
	cols := 0
	for _, row := range rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	t := &docir.Table{
		Rows: len(rows),
		Cols: cols,
	}
	for r, row := range rows {
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(row) {
				txt = row[c]
			}
			t.Cells = append(t.Cells, docir.Cell{
				Row:     r,
				Col:     c,
				RowSpan: 1,
				ColSpan: 1,
				Text:    txt,
			})
		}
	}
	return t
}

const odtManifestXML = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">
  <manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>
  <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>
`
