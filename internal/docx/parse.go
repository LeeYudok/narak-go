package docx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"

	"narak/internal/docir"
)

// ParseFile opens a .docx archive and parses word/document.xml along with
// supporting parts (relationships, styles, numbering, headers, footers,
// footnotes, endnotes, comments) into a Document.
func ParseFile(path string) (*Document, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open docx %s: %w", path, err)
	}
	defer zr.Close()
	if err := docir.CheckZipLimits(&zr.Reader); err != nil {
		return nil, fmt.Errorf("open docx %s: %w", path, err)
	}

	byName := make(map[string]*zip.File, len(zr.File))
	var headerNames, footerNames []string
	for _, f := range zr.File {
		byName[f.Name] = f
		if strings.HasPrefix(f.Name, "word/header") && strings.HasSuffix(f.Name, ".xml") {
			headerNames = append(headerNames, f.Name)
		}
		if strings.HasPrefix(f.Name, "word/footer") && strings.HasSuffix(f.Name, ".xml") {
			footerNames = append(footerNames, f.Name)
		}
	}
	sort.Strings(headerNames)
	sort.Strings(footerNames)

	ctx := &parseCtx{
		rels:        parseRels(byName["word/_rels/document.xml.rels"], "word/document.xml"),
		styles:      parseStyles(byName["word/styles.xml"]),
		numbering:   parseNumbering(byName["word/numbering.xml"]),
		footnoteIDs: make(map[string]bool),
		endnoteIDs:  make(map[string]bool),
	}

	doc := &Document{
		Footnotes: parseNotes(byName["word/footnotes.xml"], "footnote"),
		Endnotes:  parseNotes(byName["word/endnotes.xml"], "endnote"),
		Comments:  parseComments(byName["word/comments.xml"]),
	}
	for _, n := range doc.Footnotes {
		ctx.footnoteIDs[n.ID] = true
	}
	for _, n := range doc.Endnotes {
		ctx.endnoteIDs[n.ID] = true
	}

	if coreFile := byName["docProps/core.xml"]; coreFile != nil {
		title, err := readTitle(coreFile)
		if err != nil {
			return nil, err
		}
		doc.Title = title
	}

	seenHeader := make(map[string]bool)
	for _, name := range headerNames {
		if txt := parseHeaderFooterText(byName[name], ctx); txt != "" && !seenHeader[txt] {
			seenHeader[txt] = true
			doc.Headers = append(doc.Headers, txt)
		}
	}
	seenFooter := make(map[string]bool)
	for _, name := range footerNames {
		if txt := parseHeaderFooterText(byName[name], ctx); txt != "" && !seenFooter[txt] {
			seenFooter[txt] = true
			doc.Footers = append(doc.Footers, txt)
		}
	}

	if docFile := byName["word/document.xml"]; docFile != nil {
		blocks, err := parseBodyWithCtx(docFile, ctx)
		if err != nil {
			return nil, err
		}
		doc.Blocks = blocks
	}
	return doc, nil
}

// readTitle extracts dc:title from docProps/core.xml. A missing core file is
// not an error; it yields an empty title.
func readTitle(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", fmt.Errorf("open core.xml: %w", err)
	}
	defer rc.Close()
	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("decode core.xml: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "title" {
			continue
		}
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return "", fmt.Errorf("decode title: %w", err)
		}
		return s, nil
	}
}

// parseBody streams the w:body element of document.xml without external context
// (used by Codec.Decode for self-contained IR roundtrip).
func parseBody(f *zip.File) ([]Block, error) {
	return parseBodyWithCtx(f, &parseCtx{})
}

func parseBodyWithCtx(f *zip.File, ctx *parseCtx) ([]Block, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", f.Name, err)
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	return parseBlockContainer(dec, "", ctx)
}

// parseBlockContainer reads w:p and w:tbl elements until endTag (or EOF when
// endTag is empty).
func parseBlockContainer(dec *xml.Decoder, endTag string, ctx *parseCtx) ([]Block, error) {
	var blocks []Block
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return blocks, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode docx xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				if err := skipElement(dec, "Fallback"); err != nil {
					return nil, err
				}
			case "p":
				p, extras, err := parseParagraph(dec, &t, ctx)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, Block{Para: p})
				blocks = append(blocks, extras...)
			case "tbl":
				tbl, err := parseTable(dec, &t)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, Block{Table: tbl})
			}
		case xml.EndElement:
			if endTag != "" && t.Name.Local == endTag {
				return blocks, nil
			}
		}
	}
}

func skipElement(dec *xml.Decoder, endTag string) error {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == endTag {
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == endTag {
				depth--
			}
		}
	}
	return nil
}

type runResult struct {
	text   string
	bold   bool
	italic bool
	strike bool
	extras []Block
}

// parseRun collects the content of one w:r run: text, emphasis, breaks,
// footnote/endnote references, drawings/images, and embedded text boxes.
func parseRun(dec *xml.Decoder, ctx *parseCtx) runResult {
	var out strings.Builder
	var res runResult
	var pendingAlt string

	for {
		tok, err := dec.Token()
		if err != nil {
			res.text = out.String()
			return res
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				_ = skipElement(dec, "Fallback")
			case "delText":
				_ = skipElement(dec, "delText")
			case "b":
				res.bold = isToggleOn(attrVal(t, "val"))
			case "i":
				res.italic = isToggleOn(attrVal(t, "val"))
			case "strike":
				res.strike = isToggleOn(attrVal(t, "val"))
			case "t":
				var s string
				if err := dec.DecodeElement(&s, &t); err == nil {
					out.WriteString(s)
				}
			case "tab":
				out.WriteByte(' ')
			case "br", "cr":
				out.WriteByte('\n')
			case "footnoteReference":
				id := attrVal(t, "id")
				if id != "" && ctx != nil && ctx.footnoteIDs[id] {
					out.WriteString("[^" + id + "]")
				}
			case "endnoteReference":
				id := attrVal(t, "id")
				if id != "" && ctx != nil && ctx.endnoteIDs[id] {
					out.WriteString("[^e" + id + "]")
				}
			case "docPr":
				if descr := strings.TrimSpace(attrVal(t, "descr")); descr != "" {
					pendingAlt = descr
				} else if name := strings.TrimSpace(attrVal(t, "name")); name != "" {
					pendingAlt = name
				}
			case "blip":
				rID := attrVal(t, "embed")
				if rID == "" {
					rID = attrVal(t, "link")
				}
				if rID != "" && ctx != nil {
					if rel, ok := ctx.rels[rID]; ok && rel.Target != "" {
						alt := pendingAlt
						if alt == "" {
							alt = "image"
						}
						res.extras = append(res.extras, Block{
							Image: &ImageRef{MediaPath: rel.Target, Alt: alt},
						})
						pendingAlt = ""
					}
				}
			case "imagedata":
				rID := attrVal(t, "id")
				if rID != "" && ctx != nil {
					if rel, ok := ctx.rels[rID]; ok && rel.Target != "" {
						alt := strings.TrimSpace(attrVal(t, "title"))
						if alt == "" {
							alt = "image"
						}
						res.extras = append(res.extras, Block{
							Image: &ImageRef{MediaPath: rel.Target, Alt: alt},
						})
					}
				}
			case "txbxContent":
				if nested, err := parseBlockContainer(dec, "txbxContent", ctx); err == nil {
					res.extras = append(res.extras, nested...)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "r" {
				res.text = out.String()
				return res
			}
		}
	}
}

// parseHyperlink reads all child runs inside a w:hyperlink element and wraps
// the combined text in a Markdown link when its r:id resolves to a URL.
func parseHyperlink(dec *xml.Decoder, start *xml.StartElement, ctx *parseCtx) (string, []Block) {
	rID := attrVal(*start, "id")
	var url string
	if rID != "" && ctx != nil {
		if rel, ok := ctx.rels[rID]; ok && strings.EqualFold(rel.TargetMode, "External") {
			url = strings.TrimSpace(rel.Target)
		}
	}

	var out strings.Builder
	var extras []Block
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "del":
				_ = skipElement(dec, "del")
			case "r":
				rr := parseRun(dec, ctx)
				writeEmph(&out, rr.text, rr.bold, rr.italic, rr.strike)
				extras = append(extras, rr.extras...)
			}
		case xml.EndElement:
			if t.Name.Local == "hyperlink" {
				label := out.String()
				if url != "" && strings.TrimSpace(label) != "" {
					return "[" + label + "](" + docir.URLTarget(url) + ")", extras
				}
				return label, extras
			}
		}
	}
	return out.String(), extras
}

// parseParagraph decodes a w:p element into text, heading, list info, and any
// nested blocks (images or text boxes).
func parseParagraph(dec *xml.Decoder, start *xml.StartElement, ctx *parseCtx) (*Paragraph, []Block, error) {
	p := &Paragraph{}
	var out strings.Builder
	var extras []Block
	var numID string
	var pendingAlt string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return p, extras, fmt.Errorf("unexpected EOF in w:p")
		}
		if err != nil {
			return nil, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				if err := skipElement(dec, "Fallback"); err != nil {
					return nil, nil, err
				}
			case "del":
				if err := skipElement(dec, "del"); err != nil {
					return nil, nil, err
				}
			case "pStyle":
				val := attrVal(t, "val")
				if ctx != nil && ctx.styles != nil {
					if lvl, ok := ctx.styles[val]; ok && lvl > 0 {
						p.Heading = lvl
					}
				}
				if p.Heading == 0 {
					p.Heading = headingLevel(val)
				}
			case "outlineLvl":
				if p.Heading == 0 {
					if v := intVal(attrVal(t, "val")); v >= 0 && v <= 5 {
						p.Heading = v + 1
					}
				}
			case "numPr":
				p.List = true
			case "ilvl":
				p.Indent = intVal(attrVal(t, "val"))
			case "numId":
				numID = attrVal(t, "val")
			case "docPr":
				if descr := strings.TrimSpace(attrVal(t, "descr")); descr != "" {
					pendingAlt = descr
				} else if name := strings.TrimSpace(attrVal(t, "name")); name != "" {
					pendingAlt = name
				}
			case "blip":
				if img := blipImage(t, pendingAlt, ctx); img != nil {
					extras = append(extras, Block{Image: img})
					pendingAlt = ""
				}
			case "imagedata":
				if img := imagedataImage(t, ctx); img != nil {
					extras = append(extras, Block{Image: img})
				}
			case "txbxContent":
				if nested, err := parseBlockContainer(dec, "txbxContent", ctx); err == nil {
					extras = append(extras, nested...)
				}
			case "r":
				rr := parseRun(dec, ctx)
				writeEmph(&out, rr.text, rr.bold, rr.italic, rr.strike)
				extras = append(extras, rr.extras...)
			case "hyperlink":
				linkText, linkExtras := parseHyperlink(dec, &t, ctx)
				out.WriteString(linkText)
				extras = append(extras, linkExtras...)
			}
		case xml.EndElement:
			if t.Name.Local == "p" {
				if p.List && numID != "" && ctx != nil && ctx.numbering != nil {
					if lvls, ok := ctx.numbering[numID]; ok {
						if ordered, ok := lvls[p.Indent]; ok {
							p.Ordered = ordered
						}
					}
				}
				p.Text = out.String()
				return p, extras, nil
			}
		}
	}
}

func blipImage(t xml.StartElement, pendingAlt string, ctx *parseCtx) *ImageRef {
	rID := attrVal(t, "embed")
	if rID == "" {
		rID = attrVal(t, "link")
	}
	if rID == "" || ctx == nil {
		return nil
	}
	rel, ok := ctx.rels[rID]
	if !ok || rel.Target == "" {
		return nil
	}
	alt := pendingAlt
	if alt == "" {
		alt = "image"
	}
	return &ImageRef{MediaPath: rel.Target, Alt: alt}
}

func imagedataImage(t xml.StartElement, ctx *parseCtx) *ImageRef {
	rID := attrVal(t, "id")
	if rID == "" || ctx == nil {
		return nil
	}
	rel, ok := ctx.rels[rID]
	if !ok || rel.Target == "" {
		return nil
	}
	alt := strings.TrimSpace(attrVal(t, "title"))
	if alt == "" {
		alt = "image"
	}
	return &ImageRef{MediaPath: rel.Target, Alt: alt}
}

// parseTable decodes a w:tbl element into a merged grid. Cells may contain
// multiple paragraphs (joined with '\n') or nested tables (flattened safely
// without terminating the outer table). Horizontal (gridSpan) and vertical
// (vMerge) merged cells are expanded so no cell text is lost.
func parseTable(dec *xml.Decoder, start *xml.StartElement) (*Table, error) {
	var grid [][]tcell
	var curRow []tcell
	var cellLines []string
	var curPara strings.Builder
	var cur tcell
	inCell := false
	inDel := 0
	tblDepth := 1

	flushPara := func() {
		if s := strings.TrimSpace(curPara.String()); s != "" {
			cellLines = append(cellLines, s)
		}
		curPara.Reset()
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, fmt.Errorf("unexpected EOF in w:tbl")
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				if err := skipElement(dec, "Fallback"); err != nil {
					return nil, err
				}
			case "del":
				inDel++
			case "tbl":
				tblDepth++
			case "tr":
				if tblDepth == 1 {
					curRow = nil
				}
			case "tc":
				if tblDepth == 1 {
					inCell = true
					cellLines = nil
					curPara.Reset()
					cur = tcell{span: 1}
				}
			case "gridSpan":
				if tblDepth == 1 && inCell {
					if n := intVal(attrVal(t, "val")); n > 1 {
						cur.span = n
					}
				}
			case "vMerge":
				if tblDepth == 1 && inCell {
					cur.vMerge = vmRestart
					if attrVal(t, "val") == "continue" {
						cur.vMerge = vmContinue
					}
				}
			case "p":
				if inCell {
					curPara.Reset()
				}
			case "t":
				if inCell && inDel == 0 {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						curPara.WriteString(s)
					}
				}
			case "tab":
				if inCell && inDel == 0 {
					curPara.WriteByte(' ')
				}
			case "br", "cr":
				if inCell && inDel == 0 {
					curPara.WriteByte('\n')
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "del":
				if inDel > 0 {
					inDel--
				}
			case "p":
				if inCell {
					flushPara()
				}
			case "tc":
				if tblDepth == 1 && inCell {
					flushPara()
					cur.text = strings.Join(cellLines, "\n")
					curRow = append(curRow, cur)
					inCell = false
				}
			case "tr":
				if tblDepth == 1 && len(curRow) > 0 {
					grid = append(grid, curRow)
					curRow = nil
				}
			case "tbl":
				tblDepth--
				if tblDepth == 0 {
					if len(curRow) > 0 {
						grid = append(grid, curRow)
					}
					return toMergedTable(grid), nil
				}
			}
		}
	}
}

// vMergeState tracks the Word vMerge attribute of a table cell.
type vMergeState int

const (
	vmNone     vMergeState = 0 // ordinary cell
	vmRestart  vMergeState = 1 // top cell of a vertical merge
	vmContinue vMergeState = 2 // cell continuing a vertical merge
)

// tcell is a parsed Word table cell before it is stamped into a rectangle.
type tcell struct {
	text   string
	span   int // gridSpan (>=1)
	vMerge vMergeState
}

// toMergedTable expands a list of rows of tcell into a dense rectangular
// grid: horizontal spans repeat the cell across the extra columns, and a
// vertical-merge restart value is copied down into its continue cells so
// merged text is not lost.
func toMergedTable(grid [][]tcell) *Table {
	width := 0
	for _, row := range grid {
		total := 0
		for _, c := range row {
			total += c.span
		}
		if total > width {
			width = total
		}
	}
	if width == 0 {
		width = 1
	}
	rows := make([][]string, len(grid))
	mergeVal := make([][]string, len(grid))
	for i := range rows {
		rows[i] = make([]string, width)
		mergeVal[i] = make([]string, width)
	}
	for ri, row := range grid {
		col := 0
		for _, c := range row {
			if col >= width {
				break
			}
			for k := 0; k < c.span && col+k < width; k++ {
				rows[ri][col+k] = c.text
				if c.vMerge == vmRestart {
					mergeVal[ri][col+k] = c.text
				}
			}
			col += c.span
		}
	}
	for ri := 0; ri < len(grid); ri++ {
		col := 0
		for _, c := range grid[ri] {
			if col >= width {
				break
			}
			if c.vMerge == vmContinue {
				for k := 0; k < c.span && col+k < width; k++ {
					for up := ri - 1; up >= 0; up-- {
						if mergeVal[up][col+k] != "" {
							rows[ri][col+k] = mergeVal[up][col+k]
							break
						}
					}
				}
			}
			col += c.span
		}
	}
	return &Table{Rows: rows}
}

func isToggleOn(val string) bool {
	v := strings.ToLower(strings.TrimSpace(val))
	return v != "0" && v != "false"
}

// writeEmph appends text to out with markdown bold/italic/strikethrough markers
// when the run is styled.
func writeEmph(out *strings.Builder, text string, bold, italic, strike bool) {
	if text == "" {
		return
	}
	wrapped := text
	if bold && italic {
		wrapped = "***" + wrapped + "***"
	} else if bold {
		wrapped = "**" + wrapped + "**"
	} else if italic {
		wrapped = "*" + wrapped + "*"
	}
	if strike {
		wrapped = "~~" + wrapped + "~~"
	}
	out.WriteString(wrapped)
}

// headingLevel maps a Word style name/id to a markdown heading depth.
func headingLevel(style string) int {
	s := strings.TrimSpace(style)
	if s == "" {
		return 0
	}
	lower := strings.ToLower(s)
	switch lower {
	case "title":
		return 1
	case "subtitle":
		return 2
	}
	var rest string
	if after, ok := strings.CutPrefix(lower, "heading"); ok {
		rest = strings.TrimSpace(after)
	} else {
		return 0
	}
	if rest == "" {
		return 0
	}
	n := 0
	for _, c := range rest {
		if c < '1' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	if n > 6 {
		return 6
	}
	return n
}

// attrVal returns the val attribute of an element start.
func attrVal(se xml.StartElement, name string) string {
	for _, a := range se.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// intVal parses an attribute string to int, returning 0 on bad input.
func intVal(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
