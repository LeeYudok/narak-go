package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"narak/internal/docir"
)

// Codec implements docir.Codec for OOXML Presentation (.pptx) files.
type Codec struct{}

func (Codec) Format() string { return "pptx" }

// Encode serializes a Document IR into a deterministic OOXML .pptx archive.
// Each Section maps to one slide containing text shapes and/or tables.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	if len(nd.Sections) == 0 {
		nd.Sections = []docir.Section{{Name: "section0"}}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	if err := docir.AddZipEntry(zw, "[Content_Types].xml", zip.Deflate, []byte(buildPPTXContentTypes(len(nd.Sections)))); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "_rels/.rels", zip.Deflate, []byte(pptxRootRelsXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "ppt/presentation.xml", zip.Deflate, []byte(buildPresentationXML(len(nd.Sections)))); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "ppt/_rels/presentation.xml.rels", zip.Deflate, []byte(buildPresentationRelsXML(len(nd.Sections)))); err != nil {
		return nil, err
	}
	for i, sec := range nd.Sections {
		name := fmt.Sprintf("ppt/slides/slide%d.xml", i+1)
		if err := docir.AddZipEntry(zw, name, zip.Deflate, []byte(buildSlideXML(sec))); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close pptx zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode parses a .pptx byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	tmp, err := os.CreateTemp("", "narak-pptx-*.pptx")
	if err != nil {
		return nil, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}

	pdoc, err := OpenFile(name)
	if err != nil {
		return nil, err
	}
	out := &docir.Document{
		Sections: make([]docir.Section, 0, len(pdoc.Slides)),
	}
	for i, sl := range pdoc.Slides {
		sec := docir.Section{Name: fmt.Sprintf("section%d", i)}
		for _, sh := range sl.Shapes {
			if sh.Kind == ShapeTable && len(sh.Rows) > 0 {
				sec.Blocks = append(sec.Blocks, docir.Block{Table: pptxRowsToIR(sh.Rows)})
				continue
			}
			for _, line := range strings.Split(sh.Text, "\n") {
				txt := strings.TrimSpace(line)
				if txt == "" {
					continue
				}
				sec.Blocks = append(sec.Blocks, docir.Block{
					Paragraph: &docir.Paragraph{Text: txt},
				})
			}
		}
		out.Sections = append(out.Sections, sec)
	}
	return out.Normalize(), nil
}

// WriteFile encodes doc as .pptx and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func buildPPTXContentTypes(nSlides int) string {
	var overrides strings.Builder
	for i := 1; i <= nSlides; i++ {
		fmt.Fprintf(&overrides, `  <Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`+"\n", i)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n" +
		`  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` + "\n" +
		`  <Default Extension="xml" ContentType="application/xml"/>` + "\n" +
		`  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>` + "\n" +
		overrides.String() +
		`</Types>` + "\n"
}

func buildPresentationXML(nSlides int) string {
	var ids strings.Builder
	for i := 1; i <= nSlides; i++ {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<p:sldIdLst>` + ids.String() + `</p:sldIdLst></p:presentation>` + "\n"
}

func buildPresentationRelsXML(nSlides int) string {
	var rels strings.Builder
	for i := 1; i <= nSlides; i++ {
		fmt.Fprintf(&rels, `  <Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`+"\n", i, i)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + "\n" +
		rels.String() +
		`</Relationships>` + "\n"
}

func buildSlideXML(sec docir.Section) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>`)
	shapeID := 2
	for _, blk := range sec.Blocks {
		if blk.Paragraph != nil {
			fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`,
				shapeID, shapeID, docir.EscapeXML(blk.Paragraph.Text))
			shapeID++
		} else if blk.Table != nil {
			fmt.Fprintf(&b, `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="%d" name="Table %d"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><a:graphic><a:graphicData><a:tbl>`, shapeID, shapeID)
			byRow := make(map[int][]docir.Cell)
			for _, c := range blk.Table.Cells {
				byRow[c.Row] = append(byRow[c.Row], c)
			}
			for r := 0; r < blk.Table.Rows; r++ {
				rowCells := byRow[r]
				sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
				b.WriteString(`<a:tr>`)
				for _, c := range rowCells {
					fmt.Fprintf(&b, `<a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>%s</a:t></a:r></a:p></a:txBody></a:tc>`, docir.EscapeXML(c.Text))
				}
				b.WriteString(`</a:tr>`)
			}
			b.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
			shapeID++
		}
	}
	b.WriteString(`</p:spTree></p:cSld></p:sld>` + "\n")
	return b.String()
}

func pptxRowsToIR(rows [][]string) *docir.Table {
	cols := 0
	for _, row := range rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	out := &docir.Table{Rows: len(rows), Cols: cols}
	for r, row := range rows {
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(row) {
				txt = row[c]
			}
			out.Cells = append(out.Cells, docir.Cell{
				Row: r, Col: c, RowSpan: 1, ColSpan: 1, Text: txt,
			})
		}
	}
	return out
}

const pptxRootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>
`
