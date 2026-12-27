// Package hwpx reads HWPX (한글 word processor XML container, an OWPML zip
// of XML files) documents and extracts their tables as Sheet values.
// The section files under Contents/ hold the body: each ht:tbl element is
// converted to a markdown-table-friendly Sheet using the existing model.
package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"narak/internal/docir"
	"narak/internal/xlsx/model"
)

// ParseFile opens an .hwpx zip and returns every table found in its
// Contents/sectionN.xml files as a Sheet. The Sheet name identifies the
// section and the 1-based table index inside it.
func ParseFile(path string) ([]model.Sheet, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf(`open zip %s: %w`, path, err)
	}
	defer zr.Close()
	if err := checkZipEntryCount(&zr.Reader, MaxZipEntries); err != nil {
		return nil, err
	}

	var sheets []model.Sheet
	for _, zf := range zr.File {
		if !isSectionEntry(zf.Name) {
			continue
		}
		secSheets, err := parseSection(zf)
		if err != nil {
			return nil, fmt.Errorf(`section %s: %w`, zf.Name, err)
		}
		sheets = append(sheets, secSheets...)
	}
	if len(sheets) == 0 {
		return nil, fmt.Errorf(`no table found in %s`, path)
	}
	return sheets, nil
}

// isSectionEntry matches Contents/sectionN.xml body files.
func isSectionEntry(name string) bool {
	base := name
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		base = name[i+1:]
	}
	return strings.HasPrefix(base, `section`) && strings.HasSuffix(base, `.xml`)
}

func parseSection(zf *zip.File) ([]model.Sheet, error) {
	data, err := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
	if err != nil {
		return nil, err
	}

	idx := 0
	var out []model.Sheet
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != `tbl` {
			continue
		}
		idx++
		sh, _, err := parseTable(dec, sectionLabel(zf.Name), idx)
		if err != nil {
			return nil, fmt.Errorf(`table %d: %w`, idx, err)
		}
		out = append(out, sh)
	}
	return out, nil
}

// sectionLabel turns "Contents/section0.xml" into "section0".
func sectionLabel(name string) string {
	base := name
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		base = name[i+1:]
	}
	return strings.TrimSuffix(base, `.xml`)
}

// parseTable reads a complete <tbl> subtree and returns it as a Sheet with
// its caption. The decoder is positioned just after the <tbl> start token.
func parseTable(dec *xml.Decoder, sec string, idx int) (model.Sheet, caption, error) {
	pt, err := parseTableData(dec, decodeRefs{})
	if err != nil {
		return model.Sheet{}, caption{}, err
	}
	return toSheet(fmt.Sprintf(`%s#table%d`, sec, idx), pt.cells), pt.caption, nil
}

// caption is the caption text of a table or picture. before reports whether it
// reads ahead of the object (side TOP or LEFT).
type caption struct {
	text   string
	before bool
}

// parseCaption reads a complete <caption> subtree, one line per paragraph.
// The decoder is positioned just after start.
func parseCaption(dec *xml.Decoder, start xml.StartElement) (caption, error) {
	side := xmlAttr(start, "side")
	c := caption{before: side == "TOP" || side == "LEFT"}
	var lines []string
	var line strings.Builder
	inT := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return c, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if elemName(t.Name, "t") == "t" {
				inT = true
			}
		case xml.CharData:
			if inT {
				line.Write(t)
			}
		case xml.EndElement:
			switch elemName(t.Name, "t", "p", "caption") {
			case "t":
				inT = false
			case "p":
				if s := strings.TrimSpace(line.String()); s != "" {
					lines = append(lines, s)
				}
				line.Reset()
			case "caption":
				c.text = strings.Join(lines, "\n")
				return c, nil
			}
		}
	}
}

type parsedTable struct {
	cells      []cell
	outMargin  *docir.BoxMargin
	inMargin   *docir.BoxMargin
	pageHiding *docir.PageHiding
	caption    caption
}

var (
	defaultTableOutMargin = docir.BoxMargin{Left: 283, Right: 283, Top: 283, Bottom: 283}
	defaultTableInMargin  = docir.BoxMargin{Left: 510, Right: 510, Top: 141, Bottom: 141}
	defaultCellMargin     = docir.BoxMargin{Left: 510, Right: 510, Top: 141, Bottom: 141}
)

func parseBoxMargin(se xml.StartElement, def docir.BoxMargin) *docir.BoxMargin {
	m := docir.BoxMargin{
		Left:   cellSize(xmlAttr(se, "left")),
		Right:  cellSize(xmlAttr(se, "right")),
		Top:    cellSize(xmlAttr(se, "top")),
		Bottom: cellSize(xmlAttr(se, "bottom")),
	}
	if m == def {
		return nil
	}
	return &m
}

// parseTableData reads a complete <tbl> subtree and returns its cells along
// with any non-default outMargin and inMargin. The decoder is positioned just
// after the <tbl> start token and returns as soon as </tbl> is seen.
func parseTableData(dec *xml.Decoder, refs decodeRefs) (parsedTable, error) {
	var pt parsedTable
	for {
		tok, err := dec.Token()
		if err != nil {
			return parsedTable{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch elemName(t.Name, "tc", "outMargin", "inMargin", "caption") {
			case "caption":
				c, err := parseCaption(dec, t)
				if err != nil {
					return parsedTable{}, err
				}
				pt.caption = c
			case "tc":
				c, err := parseCell(dec, xmlAttr(t, "borderFillIDRef"), refs)
				if err != nil {
					return parsedTable{}, err
				}
				pt.cells = append(pt.cells, c)
				if c.pageHiding != nil {
					pt.pageHiding = mergePageHiding(pt.pageHiding, c.pageHiding)
				}
			case "outMargin":
				pt.outMargin = parseBoxMargin(t, defaultTableOutMargin)
			case "inMargin":
				pt.inMargin = parseBoxMargin(t, defaultTableInMargin)
			}
		case xml.EndElement:
			if elemName(t.Name, "tbl") == "tbl" {
				return pt, nil
			}
		}
	}
}

type decodedBorderFill struct {
	bgColor string
	border  string
	borders *docir.CellBorders
}

// decodeRefs holds the header references a section body is decoded against.
type decodeRefs struct {
	styleNames  map[string]string            // hh:style id to name
	styleChar   map[string]string            // hh:style id to its charPrIDRef
	stylePara   map[string]string            // hh:style id to its paraPrIDRef
	charStyles  map[string]docir.CharStyle   // charPr id to its character style
	paraStyles  map[string]docir.ParaStyle   // paraPr id to its paragraph style
	borderFills map[string]decodedBorderFill // borderFill id to its fill and borders
	numberings  []docir.NumberingDef         // hh:numbering definitions in header order
	bullets     []docir.BulletDef            // hh:bullet definitions in header order
	tabs        []docir.TabDef               // hh:tabPr definitions in header order (excluding default 0)
	binMap      map[string]binItem           // binary item id to its data
}

type cell struct {
	row, col, rowSpan, colSpan int
	width, height              uint32 // cellSz in HWPUNIT, 0 when absent
	bgColor                    string
	border                     string
	borders                    *docir.CellBorders
	margin                     *docir.BoxMargin
	vertAlign                  string
	text                       string // every <hp:t> joined by line breaks, for the markdown sheet
	paras                      []docir.Paragraph
	tables                     []*docir.Table
	images                     []*docir.Image
	order                      []docir.CellPart // paras, tables and images as they appear
	pageHiding                 *docir.PageHiding
}

// parseCell extracts the address, spans, text and paragraphs of one <tc>.
// The decoder is positioned just after the <tc> start token and consumes
// tokens until the matching </tc>. Each paragraph of the cell's own list
// becomes one entry of paras: empty ones as blank paragraphs, while a
// paragraph that only anchors an object is left out. Nested tables and
// pictures are read in full, and order records how they interleave with the
// paragraphs.
func parseCell(dec *xml.Decoder, bfRef string, refs decodeRefs) (cell, error) {
	var c cell
	c.rowSpan, c.colSpan = 1, 1
	if bf, ok := refs.borderFills[bfRef]; ok {
		c.bgColor, c.border = bf.bgColor, bf.border
		if bf.borders != nil {
			cp := *bf.borders
			c.borders = &cp
		}
	}
	var textParts []string
	inT := false
	var tbuf strings.Builder
	var pt paraText
	pDepth, pObj, pHasObj := 0, false, false
	var styleRef, paraPrRef string
	// addPara ends the text gathered so far as a paragraph of the cell.
	addPara := func() {
		c.paras = append(c.paras, decodedParagraph(&pt, styleRef, paraPrRef, refs))
		c.order = append(c.order, docir.CellParagraph)
		pt.clearText()
		pHasObj = false
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return c, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case `t`:
				inT = true
				tbuf.Reset()
			case `tab`:
				if inT {
					tbuf.WriteByte('\t')
					pt.write("\t")
				}
			case `lineBreak`:
				if inT {
					tbuf.WriteByte('\n')
					pt.write("\n")
				}
			case `p`:
				pDepth++
				if pDepth == 1 {
					pt.newParagraph()
					pObj, pHasObj = false, false
					styleRef, paraPrRef = xmlAttr(t, "styleIDRef"), xmlAttr(t, "paraPrIDRef")
				} else {
					pObj = true
				}
			case `run`:
				pt.startRun(xmlAttr(t, "charPrIDRef"))
			case `subList`:
				if pDepth == 0 && c.vertAlign == "" {
					switch strings.ToLower(strings.TrimSpace(xmlAttr(t, "vertAlign"))) {
					case "top":
						c.vertAlign = "top"
					case "bottom":
						c.vertAlign = "bottom"
					}
				}
			case `pageHiding`:
				if ph := parsePageHiding(t); ph != nil {
					c.pageHiding = mergePageHiding(c.pageHiding, ph)
				}
			case `tbl`:
				inlinePrev := false
				inlineSep := ""
				if strings.TrimSpace(pt.String()) != "" {
					addPara()
				} else if pDepth == 1 && pHasObj {
					inlinePrev = true
					inlineSep = pt.String()
					pt.clearText()
				}
				pObj, pHasObj = true, true
				nested, err := parseTableData(dec, refs)
				if err != nil {
					return c, err
				}
				if nested.pageHiding != nil {
					c.pageHiding = mergePageHiding(c.pageHiding, nested.pageHiding)
				}
				if nested.caption.before && nested.caption.text != "" {
					textParts = append(textParts, nested.caption.text)
				}
				for _, nc := range nested.cells {
					if nc.text != "" {
						textParts = append(textParts, nc.text)
					}
				}
				if !nested.caption.before && nested.caption.text != "" {
					textParts = append(textParts, nested.caption.text)
				}
				tbl := cellsToTable(nested, t)
				tbl.ParaStyle = refs.paraStyleOf(paraPrRef)
				tbl.CharStyle = refs.charStyleOf(pt.charPr, styleRef)
				if inlinePrev {
					tbl.InlineWithPrev = true
					tbl.InlineSep = inlineSep
				}
				c.tables = append(c.tables, tbl)
				c.order = append(c.order, docir.CellTable)
			case `pic`:
				inlinePrev := false
				inlineSep := ""
				if strings.TrimSpace(pt.String()) != "" {
					addPara()
				} else if pDepth == 1 && pHasObj {
					inlinePrev = true
					inlineSep = pt.String()
					pt.clearText()
				}
				pObj = true
				img, picCaption := parsePic(dec, refs.binMap)
				if picCaption != "" {
					textParts = append(textParts, picCaption)
				}
				if img != nil {
					pHasObj = true
					img.ParaStyle = refs.paraStyleOf(paraPrRef)
					img.CharStyle = refs.charStyleOf(pt.charPr, styleRef)
					if inlinePrev {
						img.InlineWithPrev = true
						img.InlineSep = inlineSep
					}
					c.images = append(c.images, img)
					c.order = append(c.order, docir.CellImage)
				}
			case `rect`, `ellipse`, `line`, `container`, `equation`, `ole`:
				pObj = true
			case `cellAddr`:
				for _, a := range t.Attr {
					switch a.Name.Local {
					case `colAddr`:
						fmt.Sscanf(a.Value, `%d`, &c.col)
					case `rowAddr`:
						fmt.Sscanf(a.Value, `%d`, &c.row)
					}
				}
			case `cellSpan`:
				for _, a := range t.Attr {
					switch a.Name.Local {
					case `colSpan`:
						fmt.Sscanf(a.Value, `%d`, &c.colSpan)
					case `rowSpan`:
						fmt.Sscanf(a.Value, `%d`, &c.rowSpan)
					}
				}
			case `cellSz`:
				c.width, c.height = cellSize(xmlAttr(t, "width")), cellSize(xmlAttr(t, "height"))
			case `cellMargin`:
				c.margin = parseBoxMargin(t, defaultCellMargin)
			}
		case xml.CharData:
			if inT {
				tbuf.Write(t)
				pt.write(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case `t`:
				if inT {
					textParts = append(textParts, tbuf.String())
				}
				inT = false
			case `p`:
				if pDepth == 1 && (!pObj || strings.TrimSpace(pt.String()) != "") {
					addPara()
				}
				pDepth--
			case `tc`:
				c.text = strings.Join(textParts, "\n")
				return c, nil
			}
		}
	}
}

// cellSize reads a cellSz dimension in HWPUNIT; a missing or invalid value is 0.
func cellSize(s string) uint32 {
	v, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(v)
}

// toSheet places cells into a dense grid and returns a Sheet. Merged cells
// store their text only at the top-left origin; the spanning region stays
// empty so the markdown table still carries the correct column count.
func toSheet(name string, cells []cell) model.Sheet {
	var rows, cols int
	for _, c := range cells {
		if c.row+c.rowSpan > rows {
			rows = c.row + c.rowSpan
		}
		if c.col+c.colSpan > cols {
			cols = c.col + c.colSpan
		}
	}
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	grid := make([][]string, rows)
	for r := 0; r < rows; r++ {
		grid[r] = make([]string, cols)
	}
	var merges []model.MergeRange
	for _, c := range cells {
		if c.row < 0 || c.row >= rows || c.col < 0 || c.col >= cols {
			continue
		}
		if grid[c.row][c.col] == `` {
			grid[c.row][c.col] = c.text
		}
		if c.rowSpan > 1 || c.colSpan > 1 {
			r1, c1 := c.row+c.rowSpan-1, c.col+c.colSpan-1
			if r1 >= rows {
				r1 = rows - 1
			}
			if c1 >= cols {
				c1 = cols - 1
			}
			merges = append(merges, model.MergeRange{R0: c.row, C0: c.col, R1: r1, C1: c1})
		}
	}
	return sheetFromGrid(name, grid, merges)
}

func sheetFromGrid(name string, grid [][]string, merges []model.MergeRange) model.Sheet {
	sh := model.Sheet{Name: name, Merges: merges}
	for _, gcol := range grid {
		row := make(model.Row, 0, len(gcol))
		for col, tv := range gcol {
			if tv == `` {
				continue
			}
			row = append(row, model.Cell{Col: col, Text: tv})
		}
		// 병합 범위는 원래 행 번호를 쓴다. 빈 행을 빼면 병합이 다른 행의 글을 덮는다.
		if len(row) > 0 || len(merges) > 0 {
			sh.Rows = append(sh.Rows, row)
		}
	}
	if len(sh.Rows) == 0 {
		sh.Rows = append(sh.Rows, model.Row{})
	}
	return sh
}
