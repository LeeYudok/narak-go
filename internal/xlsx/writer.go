// Package xlsx provides a deterministic OOXML spreadsheet (.xlsx) Codec
// backed by the shared docir IR.
package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"narak/internal/docir"
	"narak/internal/xlsx/parser"
)

// Codec implements docir.Codec for OOXML Spreadsheet (.xlsx) files.
type Codec struct{}

func (Codec) Format() string { return "xlsx" }

// Encode serializes a Document IR into a deterministic OOXML .xlsx archive.
// Each section becomes its own worksheet, in order, so multi-sheet workbooks
// survive a round trip. Tables become rows of cells; standalone paragraphs
// become single-cell rows. A document without sections still gets one empty
// worksheet, because a workbook needs at least one.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	sheetCount := len(nd.Sections)
	if sheetCount == 0 {
		sheetCount = 1
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	if err := docir.AddZipEntry(zw, "[Content_Types].xml", zip.Deflate, []byte(buildContentTypesXML(sheetCount))); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "_rels/.rels", zip.Deflate, []byte(rootRelsXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "xl/workbook.xml", zip.Deflate, []byte(buildWorkbookXML(sheetCount))); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "xl/_rels/workbook.xml.rels", zip.Deflate, []byte(buildWorkbookRelsXML(sheetCount))); err != nil {
		return nil, err
	}
	for i := 0; i < sheetCount; i++ {
		var sec docir.Section
		if i < len(nd.Sections) {
			sec = nd.Sections[i]
		}
		name := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		if err := docir.AddZipEntry(zw, name, zip.Deflate, []byte(buildSheetXML(&sec))); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close xlsx zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode parses an .xlsx byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	tmp, err := os.CreateTemp("", "narak-xlsx-*.xlsx")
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

	wb, err := parser.Open(name)
	if err != nil {
		return nil, err
	}
	doc := &docir.Document{}
	for i, sh := range wb.Sheets {
		sec := docir.Section{Name: fmt.Sprintf("section%d", i)}
		if len(sh.Rows) > 0 {
			// parser.Open uses 1-based Col indices (A=1); normalize to 0-based.
			for r := range sh.Rows {
				for c := range sh.Rows[r] {
					if sh.Rows[r][c].Col > 0 {
						sh.Rows[r][c].Col--
					}
				}
			}
			sec.Blocks = append(sec.Blocks, docir.Block{
				Table: docir.SheetToTable(&sh),
			})
		}
		doc.Sections = append(doc.Sections, sec)
	}
	return doc.Normalize(), nil
}

// WriteFile encodes doc as .xlsx and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func buildSheetXML(sec *docir.Section) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	rowNum := 1
	var merges []string
	for _, blk := range sec.Blocks {
		if blk.Paragraph != nil {
			fmt.Fprintf(&b, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>%s</t></is></c></row>`,
				rowNum, rowNum, docir.EscapeXML(blk.Paragraph.Text))
			rowNum++
		} else if blk.Table != nil {
			byRow := make(map[int][]docir.Cell)
			for _, c := range blk.Table.Cells {
				byRow[c.Row] = append(byRow[c.Row], c)
				if c.RowSpan > 1 || c.ColSpan > 1 {
					top := rowNum + c.Row
					merges = append(merges, fmt.Sprintf("%s%d:%s%d",
						colLetters(c.Col), top, colLetters(c.Col+c.ColSpan-1), top+c.RowSpan-1))
				}
			}
			for r := 0; r < blk.Table.Rows; r++ {
				rowCells := byRow[r]
				sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
				fmt.Fprintf(&b, `<row r="%d">`, rowNum)
				for _, c := range rowCells {
					ref := fmt.Sprintf("%s%d", colLetters(c.Col), rowNum)
					fmt.Fprintf(&b, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, docir.EscapeXML(c.Text))
				}
				b.WriteString(`</row>`)
				rowNum++
			}
		}
	}
	b.WriteString(`</sheetData>`)
	if len(merges) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(merges))
		for _, ref := range merges {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, ref)
		}
		b.WriteString(`</mergeCells>`)
	}
	b.WriteString(`</worksheet>` + "\n")
	return b.String()
}

func colLetters(col int) string {
	var out []byte
	for c := col; c >= 0; c = c/26 - 1 {
		out = append(out, byte('A'+c%26))
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func buildContentTypesXML(sheets int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `  <Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
`, i)
	}
	b.WriteString("</Types>\n")
	return b.String()
}

func buildWorkbookXML(sheets int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `<sheet name="Sheet%d" sheetId="%d" r:id="rId%d"/>`, i, i, i)
	}
	b.WriteString("</sheets>\n</workbook>\n")
	return b.String()
}

func buildWorkbookRelsXML(sheets int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `  <Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>
`, i, i)
	}
	b.WriteString("</Relationships>\n")
	return b.String()
}

const rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>
`
