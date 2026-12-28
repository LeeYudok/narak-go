package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"narak/internal/docir"
)

// Codec implements docir.Codec for OOXML Word (.docx) documents.
type Codec struct{}

func (Codec) Format() string { return "docx" }

// Encode serializes a Document IR into a deterministic OOXML .docx archive.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	if err := docir.AddZipEntry(zw, "[Content_Types].xml", zip.Deflate, []byte(contentTypesXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "_rels/.rels", zip.Deflate, []byte(rootRelsXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "word/_rels/document.xml.rels", zip.Deflate, []byte(docRelsXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "word/document.xml", zip.Deflate, []byte(buildDocumentXML(nd))); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close docx zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode parses a .docx byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("open docx zip: %w", err)
	}
	if err := docir.CheckZipLimits(zr); err != nil {
		return nil, fmt.Errorf("open docx zip: %w", err)
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("word/document.xml not found")
	}
	blocks, err := parseBody(docFile)
	if err != nil {
		return nil, err
	}
	sec := docir.Section{Name: "section0"}
	for _, blk := range blocks {
		if blk.Para != nil {
			sec.Blocks = append(sec.Blocks, docir.Block{
				Paragraph: &docir.Paragraph{
					Text:    blk.Para.Text,
					Heading: blk.Para.Heading,
				},
			})
		} else if blk.Table != nil {
			sec.Blocks = append(sec.Blocks, docir.Block{
				Table: docxTableToIR(blk.Table),
			})
		}
	}
	return (&docir.Document{Sections: []docir.Section{sec}}).Normalize(), nil
}

// WriteFile encodes doc as .docx and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes a .docx file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromMarkdown(md))
}

func buildDocumentXML(doc *docir.Document) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, sec := range doc.Sections {
		for _, blk := range sec.Blocks {
			if blk.Paragraph != nil {
				writeDocxParagraph(&b, blk.Paragraph)
			} else if blk.Table != nil {
				writeDocxTable(&b, blk.Table)
			}
		}
	}
	b.WriteString(`</w:body></w:document>` + "\n")
	return b.String()
}

func writeDocxParagraph(b *strings.Builder, p *docir.Paragraph) {
	b.WriteString(`<w:p>`)
	if p.Heading >= 1 && p.Heading <= 6 {
		fmt.Fprintf(b, `<w:pPr><w:pStyle w:val="Heading%d"/></w:pPr>`, p.Heading)
	}
	fmt.Fprintf(b, `<w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, docir.EscapeXML(p.Text))
}

func writeDocxTable(b *strings.Builder, t *docir.Table) {
	b.WriteString(`<w:tbl>`)
	byRow := make(map[int][]docir.Cell)
	for _, c := range t.Cells {
		byRow[c.Row] = append(byRow[c.Row], c)
	}
	for r := 0; r < t.Rows; r++ {
		rowCells := byRow[r]
		sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
		b.WriteString(`<w:tr>`)
		for _, c := range rowCells {
			b.WriteString(`<w:tc>`)
			if c.ColSpan > 1 {
				fmt.Fprintf(b, `<w:tcPr><w:gridSpan w:val="%d"/></w:tcPr>`, c.ColSpan)
			}
			fmt.Fprintf(b, `<w:p><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`, docir.EscapeXML(c.Text))
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
}

func docxTableToIR(t *Table) *docir.Table {
	cols := 0
	for _, row := range t.Rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	out := &docir.Table{
		Rows: len(t.Rows),
		Cols: cols,
	}
	for r, row := range t.Rows {
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(row) {
				txt = row[c]
			}
			out.Cells = append(out.Cells, docir.Cell{
				Row:     r,
				Col:     c,
				RowSpan: 1,
				ColSpan: 1,
				Text:    txt,
			})
		}
	}
	return out
}

const contentTypesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>
`

const rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>
`

const docRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>
`
