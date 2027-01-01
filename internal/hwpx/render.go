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
	"narak/internal/eqedit"
	"narak/internal/xlsx/model"
)

// Block is one ordered unit of HWPX body content: either a body paragraph
// (Paragraph non-empty) or a table (Sheet non-nil). ParseFile returns tables
// only; ParseBlocks preserves the document order of paragraphs and tables so
// the markdown renderer can emit both.
type Block struct {
	Paragraph string
	Sheet     *model.Sheet
}

// ParseBlocks returns the body blocks (paragraphs and tables) of an .hwpx
// document, in document order. A paragraph reads as it does on the page: with
// the number or bullet in front of it and the text of the controls inside it.
// Text boxes follow the paragraph that anchors them, footnotes end their
// section and endnotes the document. Running headers and footers are used
// only if the entire document has no body blocks. Hidden comments are skipped; a file without any section is an error.
func ParseBlocks(path string) ([]Block, error) {
	blocks, _, err := ParseBlocksWarnings(path)
	return blocks, err
}

// ParseBlocksWarnings is ParseBlocks that also names the text it left out.
func ParseBlocksWarnings(path string) ([]Block, []string, error) {
	blocks, err := readBlocks(path)
	if err != nil {
		return nil, []string{}, err
	}
	dropped := 0
	for i := range blocks {
		if blocks[i].Sheet != nil {
			dropped += docir.ReadableSheet(blocks[i].Sheet)
		}
		text, n := docir.ReadableText(blocks[i].Paragraph)
		blocks[i].Paragraph = text
		dropped += n
	}
	if w := docir.UnreadableWarning("hwpx", dropped); w != "" {
		return blocks, []string{w}, nil
	}
	return blocks, []string{}, nil
}

func readBlocks(path string) ([]Block, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf(`open zip %s: %w`, path, err)
	}
	defer zr.Close()
	if err := checkZipEntryCount(&zr.Reader, MaxZipEntries); err != nil {
		return nil, err
	}

	var refs decodeRefs
	for _, zf := range zr.File {
		if zf.Name == "Contents/header.xml" {
			// A damaged header loses numbers and bullets, never the body text.
			refs, _ = readHeaderRefs(zf)
		}
	}
	b := bodyReader{refs: refs, counter: docir.NewListCounter(refs.numberings, refs.bullets)}
	var blocks []Block
	sections := 0
	for _, zf := range zr.File {
		if !isSectionEntry(zf.Name) {
			continue
		}
		sections++
		secBlocks, err := b.section(zf)
		if err != nil {
			return nil, fmt.Errorf(`section %s: %w`, zf.Name, err)
		}
		blocks = append(blocks, secBlocks...)
	}
	if sections == 0 {
		return nil, fmt.Errorf(`no section found in %s`, path)
	}
	blocks = append(blocks, b.endnotes...)
	if len(blocks) == 0 {
		return b.running, nil
	}
	return blocks, nil
}

// maxNesting bounds how deep paragraphs may sit inside each other (a table in
// a cell of a text box …). Hancom itself allows far less.
const maxNesting = 100

var errNesting = errors.New("hwpx: paragraphs are nested too deeply")

// bodyReader reads section bodies as text blocks.
type bodyReader struct {
	dec       *xml.Decoder
	refs      decodeRefs
	counter   *docir.ListCounter
	outlineID int    // numbering of the section's outline paragraphs
	label     string // section name for table names
	tables    int
	depth     int
	footnotes []Block
	endnotes  []Block
	running   []Block
}

func (b *bodyReader) section(zf *zip.File) ([]Block, error) {
	data, err := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
	if err != nil {
		return nil, err
	}
	b.dec = xml.NewDecoder(bytes.NewReader(data))
	b.label, b.tables, b.footnotes = sectionLabel(zf.Name), 0, nil
	b.outlineID = outlineShapeID(data)
	var out []Block
	for {
		tok, err := b.dec.Token()
		if errors.Is(err, io.EOF) {
			return append(out, b.footnotes...), nil
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var blocks []Block
		switch elemName(se.Name, "tbl", "p") {
		case "tbl":
			blocks, err = b.tableBlocks()
		case "p":
			blocks, err = b.paragraph(se)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, blocks...)
	}
}

// outlineShapeID finds the outline numbering of a section. It sits inside the
// first paragraph, which may itself be numbered by it.
func outlineShapeID(section []byte) int {
	_, rest, ok := bytes.Cut(section, []byte(`outlineShapeIDRef="`))
	if !ok {
		return 0
	}
	value, _, _ := bytes.Cut(rest[:min(len(rest), 12)], []byte(`"`))
	id, err := strconv.Atoi(string(value))
	if err != nil {
		return 0
	}
	return id
}

// tableBlocks reads a <tbl> and returns it as a block, with its caption on the
// side it reads.
func (b *bodyReader) tableBlocks() ([]Block, error) {
	b.tables++
	name := fmt.Sprintf(`%s#table%d`, b.label, b.tables)
	cells, c, err := b.table()
	if err != nil {
		return nil, fmt.Errorf(`table %s: %w`, name, err)
	}
	sh := toSheet(name, cells)
	switch {
	case c.text == "":
		return []Block{{Sheet: &sh}}, nil
	case c.before:
		return []Block{{Paragraph: c.text}, {Sheet: &sh}}, nil
	}
	return []Block{{Sheet: &sh}, {Paragraph: c.text}}, nil
}

// paragraph consumes one <p> subtree (from just after its start token) and
// returns its blocks: the text, broken where a table stands in it, then the
// paragraphs of the text boxes and picture captions it anchors.
func (b *bodyReader) paragraph(start xml.StartElement) ([]Block, error) {
	if b.depth >= maxNesting {
		return nil, errNesting
	}
	b.depth++
	defer func() { b.depth-- }()
	mark := ""
	if ps, ok := b.refs.paraStyles[xmlAttr(start, "paraPrIDRef")]; ok {
		mark = b.counter.Marker(ps.HeadType, ps.HeadID, ps.HeadLevel, b.outlineID)
	}
	var blocks, anchored []Block
	var text strings.Builder
	flush := func() {
		if s := strings.TrimSpace(text.String()); s != "" {
			if mark != "" {
				s, mark = mark+" "+s, ""
			}
			blocks = append(blocks, Block{Paragraph: s})
		}
		text.Reset()
	}
	inText := false
	for {
		tok, err := b.dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch elemName(t.Name, "t", "p", "tbl", "header", "footer", "hiddenComment", "footNote", "endNote") {
			case "t":
				inText = true
			case "p":
				var sub []Block
				if sub, err = b.paragraph(t); err == nil {
					anchored = append(anchored, sub...)
				}
			case "tbl":
				flush()
				var sub []Block
				if sub, err = b.tableBlocks(); err == nil {
					blocks = append(blocks, sub...)
				}
			case "header", "footer":
				err = b.readRunningText(elemName(t.Name, "header", "footer"))
			case "hiddenComment":
				err = b.dec.Skip()
			case "footNote":
				err = b.note(t, "footNote", &text)
			case "endNote":
				err = b.note(t, "endNote", &text)
			default:
				err = b.inline(t, &text)
			}
			if err != nil {
				return nil, err
			}
		case xml.CharData:
			if inText {
				text.Write(t)
			}
		case xml.EndElement:
			switch elemName(t.Name, "t", "p") {
			case "t":
				inText = false
			case "p":
				flush()
				return append(blocks, anchored...), nil
			}
		}
	}
}

// inline writes what an element inside a run draws in the line. Elements that
// draw nothing, or whose text follows in their children, are left to the caller.
func (b *bodyReader) inline(t xml.StartElement, text *strings.Builder) error {
	switch elemName(t.Name, "tab", "nbSpace", "fwSpace", "lineBreak", "hyphen", "equation", "compose",
		"dutmal", "autoNum", "checkBtn", "radioBtn", "btn", "comboBox", "edit") {
	case "tab", "nbSpace", "fwSpace":
		text.WriteByte(' ')
	case "lineBreak":
		text.WriteByte('\n')
	case "hyphen":
		text.WriteByte('-')
	case "equation":
		script, err := b.childText(t, "script")
		if err != nil {
			return err
		}
		if md := eqedit.ToInlineMarkdown(script); md != "" {
			if text.Len() > 0 && !strings.HasSuffix(text.String(), " ") {
				text.WriteByte(' ')
			}
			text.WriteString(md)
		}
	case "compose": // 글자 겹침
		s, err := b.childText(t, "composeText")
		if err != nil {
			return err
		}
		text.WriteString(xmlAttr(t, "composeText") + s)
	case "dutmal": // 덧말: the base text is kept only here
		s, err := b.childText(t, "mainText")
		if err != nil {
			return err
		}
		text.WriteString(s)
	case "autoNum":
		// A page number is not body text, and a note is labelled by its own number.
		switch an := parseAutoNum(b.dec, t); an.NumType {
		case "picture", "table", "equation":
			text.WriteString(an.PrefixChar + docir.FormatNumber(an.Format, an.Num) + an.SuffixChar)
		}
	case "checkBtn", "radioBtn":
		box := "☐ "
		if xmlAttr(t, "value") == "CHECKED" {
			box = "☑ "
		}
		text.WriteString(box + xmlAttr(t, "caption"))
	case "btn":
		text.WriteString(xmlAttr(t, "caption"))
	case "comboBox":
		text.WriteString(xmlAttr(t, "selectedValue"))
	case "edit":
		s, err := b.childText(t, "text")
		if err != nil {
			return err
		}
		text.WriteString(s)
	}
	return nil
}

// childText consumes the element start and returns the text of its children
// called name.
func (b *bodyReader) childText(start xml.StartElement, name string) (string, error) {
	var text strings.Builder
	inside, depth := false, 1
	for depth > 0 {
		tok, err := b.dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			inside = elemName(t.Name, name) == name
		case xml.CharData:
			if inside {
				text.Write(t)
			}
		case xml.EndElement:
			depth--
			inside = false
		}
	}
	return text.String(), nil
}

// note reads a footnote or endnote, keeps its text for the end of the section
// or document and writes a reference to it into the line.
func (b *bodyReader) note(start xml.StartElement, name string, text *strings.Builder) error {
	lines, err := b.lines(name)
	if err != nil || len(lines) == 0 {
		return err
	}
	list, label := &b.footnotes, "[^%d]"
	if name == "endNote" {
		list, label = &b.endnotes, "[^endnote-%d]"
	}
	n, err := strconv.Atoi(xmlAttr(start, "number"))
	if err != nil || n < 1 {
		n = len(*list) + 1
	}
	ref := fmt.Sprintf(label, n)
	text.WriteString(ref)
	*list = append(*list, Block{Paragraph: ref + ": " + strings.Join(lines, " ")})
	return nil
}

// lines reads up to the end of the element name and returns the text of the
// paragraphs in it, one entry each. The cells of a table read as paragraphs.
func (b *bodyReader) lines(name string) ([]string, error) {
	var out []string
	for {
		tok, err := b.dec.Token()
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if elemName(t.Name, "p") == "p" {
				blocks, err := b.paragraph(t)
				if err != nil {
					return out, err
				}
				out = appendLines(out, blocks)
			}
		case xml.EndElement:
			if elemName(t.Name, name) == name {
				return out, nil
			}
		}
	}
}

func appendLines(out []string, blocks []Block) []string {
	for _, blk := range blocks {
		if blk.Sheet == nil {
			out = append(out, blk.Paragraph)
			continue
		}
		for _, row := range blk.Sheet.Rows {
			for _, c := range row {
				out = append(out, c.Text)
			}
		}
	}
	return out
}

// caption is the caption text of a table. before reports whether it reads
// ahead of the table (side TOP or LEFT).
type caption struct {
	text   string
	before bool
}

// table reads a complete <tbl> subtree, from just after its start token.
func (b *bodyReader) table() ([]cell, caption, error) {
	var cells []cell
	var cp caption
	for {
		tok, err := b.dec.Token()
		if err != nil {
			return cells, cp, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch elemName(t.Name, "caption", "tc") {
			case "caption":
				lines, err := b.lines("caption")
				if err != nil {
					return cells, cp, err
				}
				side := xmlAttr(t, "side")
				cp = caption{text: strings.Join(lines, "\n"), before: side == "TOP" || side == "LEFT"}
			case "tc":
				c, err := b.cell()
				if err != nil {
					return cells, cp, err
				}
				cells = append(cells, c)
			}
		case xml.EndElement:
			if elemName(t.Name, "tbl") == "tbl" {
				return cells, cp, nil
			}
		}
	}
}

// cell reads the address, spans and text of one <tc>.
func (b *bodyReader) cell() (cell, error) {
	c := cell{rowSpan: 1, colSpan: 1}
	var lines []string
	for {
		tok, err := b.dec.Token()
		if err != nil {
			return c, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if elemName(t.Name, "p") == "p" {
				blocks, err := b.paragraph(t)
				if err != nil {
					return c, err
				}
				lines = appendLines(lines, blocks)
				continue
			}
			c.place(t)
		case xml.EndElement:
			if elemName(t.Name, "tc") == "tc" {
				c.text = strings.Join(lines, "\n")
				return c, nil
			}
		}
	}
}

func (b *bodyReader) readRunningText(name string) error {
	nested := bodyReader{dec: b.dec, refs: b.refs, depth: b.depth, counter: docir.NewListCounter(b.refs.numberings, b.refs.bullets)}
	lines, err := nested.lines(name)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if s := strings.TrimSpace(line); s != "" {
			b.running = append(b.running, Block{Paragraph: s})
		}
	}
	return nil
}
