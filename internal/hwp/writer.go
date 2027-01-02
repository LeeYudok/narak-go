package hwp

import (
	"bytes"
	"compress/flate"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/xls/cfb"
)

//go:embed template_docinfo.bin
var templateDocInfo []byte

//go:embed template_secdef.bin
var templateSecDef []byte

// Codec implements docir.Codec for binary HWP 5.x (.hwp) documents.
type Codec struct{}

func (Codec) Format() string { return "hwp" }

// EncodeRecord serializes a single HWP record (TagID:10 | Level:10 | Size:12 + payload).
func EncodeRecord(tag, level uint16, data []byte) []byte {
	var buf bytes.Buffer
	size := len(data)
	hdrSize := uint32(size)
	if size >= 0xFFF {
		hdrSize = 0xFFF
	}
	hdr := uint32(tag&0x3FF) | (uint32(level&0x3FF) << 10) | (hdrSize << 20)
	var b4 [4]byte
	binary.LittleEndian.PutUint32(b4[:], hdr)
	buf.Write(b4[:])
	if size >= 0xFFF {
		binary.LittleEndian.PutUint32(b4[:], uint32(size))
		buf.Write(b4[:])
	}
	buf.Write(data)
	return buf.Bytes()
}

// Encode serializes a Document IR into a deterministic binary HWP 5.x file.
//
// DocInfo is the golden template plus the faces, character shapes,
// paragraph shapes, border fills and binary items the document uses,
// appended after the template's own entries in first-use order. Entry 0 of
// each kind (and border fills 1–2) keep the template's meaning, which the
// decoder reads back as "no style".
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	if len(nd.Sections) == 0 {
		nd.Sections = []docir.Section{{Name: "section0"}}
	}

	tmpl, err := templateDocInfoRecords()
	if err != nil {
		return nil, err
	}
	st, err := newStyleTable(tmpl)
	if err != nil {
		return nil, err
	}

	// BodyText first: it decides which DocInfo entries exist.
	sections := make([][]byte, 0, len(nd.Sections))
	enc := &sectionEncoder{st: st}
	for i, sec := range nd.Sections {
		raw, err := enc.section(sec)
		if err != nil {
			return nil, fmt.Errorf("hwp: section%d: %w", i, err)
		}
		comp, err := compressRawDeflate(raw)
		if err != nil {
			return nil, err
		}
		sections = append(sections, comp)
	}
	docInfo, err := st.buildDocInfo(tmpl, len(nd.Sections))
	if err != nil {
		return nil, err
	}
	docInfoComp, err := compressRawDeflate(docInfo)
	if err != nil {
		return nil, err
	}

	w := cfb.NewWriter()

	// 1. FileHeader (256 bytes, version 5.0.5.0, compressed=true).
	hdr := make([]byte, 256)
	copy(hdr[0:32], []byte("HWP Document File"))
	// Version 5.0.5.0 -> 0x05000500
	binary.LittleEndian.PutUint32(hdr[32:36], 0x05000500)
	// Flags: bit 0 = compressed
	binary.LittleEndian.PutUint32(hdr[36:40], 1)
	if err := w.AddStream("FileHeader", hdr); err != nil {
		return nil, err
	}

	// 2. DocInfo.
	if err := w.AddStream("DocInfo", docInfoComp); err != nil {
		return nil, err
	}

	// 3. BodyText/SectionN streams.
	for i, comp := range sections {
		if err := w.AddStream(fmt.Sprintf("BodyText/Section%d", i), comp); err != nil {
			return nil, err
		}
	}

	// 4. BinData streams, compressed as the FileHeader says.
	for k, b := range st.bins {
		comp, err := compressRawDeflate(b.Data)
		if err != nil {
			return nil, err
		}
		if err := w.AddStream(binDataStreamName(st.base[idmBinData]+uint32(k)+1, b.Ext), comp); err != nil {
			return nil, err
		}
	}

	return w.Bytes()
}

// Decode parses a binary .hwp byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	doc, err := Parse(b)
	if err != nil {
		return nil, err
	}
	styles := DecodeDocStyles(doc.DocInfo)
	out := &docir.Document{
		Sections: make([]docir.Section, 0, len(doc.Sections)),
	}
	for i, secRecs := range doc.Sections {
		paras, err := Paragraphs(secRecs)
		if err != nil {
			return nil, fmt.Errorf("section%d: %w", i, err)
		}
		sec := docir.Section{Name: fmt.Sprintf("section%d", i)}
		extractSectionMeta(secRecs, &sec)
		sec.Blocks = appendHWPParagraphs(sec.Blocks, paras, styles, doc.BinData, doc.Header.Compressed())
		if !sectionHasImage(sec.Blocks) {
			// Fallback: extract embedded images referenced by SHAPE_COMPONENT_PICTURE records.
			for _, img := range extractSectionImages(secRecs, styles, doc.BinData, doc.Header.Compressed()) {
				sec.Blocks = append(sec.Blocks, docir.Block{Image: img})
			}
		}
		out.Sections = append(out.Sections, sec)
	}
	return out.Normalize(), nil
}

func sectionHasImage(blocks []docir.Block) bool {
	for _, b := range blocks {
		if b.Image != nil {
			return true
		}
		if b.Table != nil && tableHasImage(b.Table) {
			return true
		}
	}
	return false
}

func tableHasImage(t *docir.Table) bool {
	for _, c := range t.Cells {
		if len(c.Images) > 0 {
			return true
		}
		for _, sub := range c.Tables {
			if sub != nil && tableHasImage(sub) {
				return true
			}
		}
	}
	return false
}

// appendHWPParagraphs appends paragraphs, their direct images, and their tables to blocks.
func appendHWPParagraphs(blocks []docir.Block, paras []*Paragraph, styles DocStyles, binMap map[string][]byte, docCompressed bool) []docir.Block {
	for _, p := range paras {
		if irp := hwpParaToIR(p, styles); irp != nil {
			blocks = append(blocks, docir.Block{Paragraph: irp})
		}
		for _, img := range ExtractDirectImages(p.Record, styles, binMap, docCompressed) {
			blocks = append(blocks, docir.Block{Image: img})
		}
		for _, tab := range p.Tables {
			blocks = appendHWPTable(blocks, tab, styles, binMap, docCompressed)
		}
	}
	return blocks
}

func appendHWPTable(blocks []docir.Block, tab *Table, styles DocStyles, binMap map[string][]byte, docCompressed bool) []docir.Block {
	before := tab.Caption.Before()
	if before {
		blocks = appendCaption(blocks, tab.Caption, styles)
	}
	blocks = append(blocks, docir.Block{Table: hwpTableToIR(tab, styles, binMap, docCompressed)})
	if !before {
		blocks = appendCaption(blocks, tab.Caption, styles)
	}
	return blocks
}

// appendCaption appends a table caption's paragraphs as body paragraphs:
// the IR has no caption node, and dropping them would lose the text.
func appendCaption(blocks []docir.Block, c Caption, styles DocStyles) []docir.Block {
	for _, p := range c.Paragraphs {
		if irp := hwpParaToIR(p, styles); irp != nil {
			blocks = append(blocks, docir.Block{Paragraph: irp})
		}
	}
	return blocks
}

// WriteFile encodes doc as binary .hwp and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes a binary .hwp file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromStyledMarkdown(md))
}

func compressRawDeflate(b []byte) ([]byte, error) {
	var out bytes.Buffer
	fw, err := flate.NewWriter(&out, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(b); err != nil {
		return nil, err
	}
	if err := fw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// defaultTextWidth is the body width of the template's A4 page (210 mm less
// two 30 mm margins) in HWPUNIT.
const defaultTextWidth = 42520

// sectionEncoder writes BodyText records, registering the styles and
// binary items it uses in st.
type sectionEncoder struct {
	st       *styleTable
	maxWidth uint32 // body width of the current section
	pictures uint32 // pictures written so far, for z-order and instance IDs
	tables   uint32 // tables written so far, for unique instance IDs
	segWidth uint32 // active line-segment width (0 = 42520)
}

// textSpan is a piece of paragraph text with one character shape.
type textSpan struct {
	Text    string
	ShapeID uint32
}

// paraBody is the content of one paragraph: its text spans and paragraph
// shape, and at most one table or picture anchored in it.
type paraBody struct {
	Spans       []textSpan
	ParaShapeID uint16
	Table       *docir.Table
	Picture     *docir.Image
}

func (e *sectionEncoder) section(sec docir.Section) ([]byte, error) {
	e.maxWidth = defaultTextWidth
	if pd := sec.PageDef; pd != nil {
		width := pd.Width
		if pd.Landscape && pd.Height > width {
			width = pd.Height
		}
		if width > pd.MarginLeft+pd.MarginRight {
			e.maxWidth = width - pd.MarginLeft - pd.MarginRight
		}
	}
	var out bytes.Buffer
	if len(sec.Blocks) == 0 {
		b, err := e.paragraph(0, paraBody{}, &sec, true)
		if err != nil {
			return nil, err
		}
		out.Write(b)
		return out.Bytes(), nil
	}
	for i, blk := range sec.Blocks {
		var first *docir.Section
		if i == 0 {
			first = &sec
		}
		var body paraBody
		switch {
		case blk.Paragraph != nil:
			var err error
			if body, err = e.paraBodyOf(blk.Paragraph); err != nil {
				return nil, err
			}
		case blk.Table != nil:
			body.Table = blk.Table
		case blk.Image != nil:
			body.Picture = blk.Image
		}
		b, err := e.paragraph(0, body, first, i == len(sec.Blocks)-1)
		if err != nil {
			return nil, err
		}
		out.Write(b)
	}
	return out.Bytes(), nil
}

// paraBodyOf maps an IR paragraph onto text spans. Runs are written one
// span each when they spell the paragraph text; otherwise the whole text is
// one span in the paragraph's character style.
func (e *sectionEncoder) paraBodyOf(p *docir.Paragraph) (paraBody, error) {
	var body paraBody
	var err error
	if body.ParaShapeID, err = e.st.paraShapeID(p.ParaStyle); err != nil {
		return paraBody{}, err
	}
	if len(p.Runs) > 1 {
		var sb strings.Builder
		for _, r := range p.Runs {
			sb.WriteString(r.Text)
		}
		if docText(sb.String()) == p.Text {
			if !sameCharStyle(p.CharStyle, p.Runs[0].CharStyle) {
				// The decoder reads the paragraph style from the first
				// span, which then covers only the leading controls.
				id, err := e.st.charShapeID(p.CharStyle)
				if err != nil {
					return paraBody{}, err
				}
				body.Spans = append(body.Spans, textSpan{ShapeID: id})
			}
			for _, r := range p.Runs {
				id, err := e.st.charShapeID(r.CharStyle)
				if err != nil {
					return paraBody{}, err
				}
				body.Spans = append(body.Spans, textSpan{Text: r.Text, ShapeID: id})
			}
			return body, nil
		}
	}
	cs := p.CharStyle
	if cs == nil && p.Heading > 0 {
		sizes := [...]float64{16.0, 13.0, 11.0, 10.0}
		idx := p.Heading - 1
		if idx >= len(sizes) {
			idx = len(sizes) - 1
		}
		cs = &docir.CharStyle{Bold: true, SizePt: sizes[idx]}
	}
	id, err := e.st.charShapeID(cs)
	if err != nil {
		return paraBody{}, err
	}
	body.Spans = []textSpan{{Text: p.Text, ShapeID: id}}
	return body, nil
}

// sameCharStyle reports whether two optional character styles are equal.
func sameCharStyle(a, b *docir.CharStyle) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// cellBodies returns the paragraphs of a table cell: its styled paragraphs
// when it has them, otherwise its text as one plain paragraph.
//
// The decoder keeps a cell's Text raw (line breaks and tabs inside a
// paragraph survive, paragraphs are joined by newlines) while each of its
// Paragraphs is flattened. When the raw text lines up with the paragraphs
// it is written instead, so both read back unchanged; lines that belong to
// no paragraph (text with nothing visible) become plain paragraphs.
func (e *sectionEncoder) cellBodies(c docir.Cell) ([]paraBody, error) {
	if len(c.Paragraphs) == 0 {
		return []paraBody{{Spans: []textSpan{{Text: c.Text}}}}, nil
	}
	styled := make([]paraBody, 0, len(c.Paragraphs))
	for i := range c.Paragraphs {
		b, err := e.paraBodyOf(&c.Paragraphs[i])
		if err != nil {
			return nil, err
		}
		styled = append(styled, b)
	}
	bodies := styled
	if parts, ok := cellRawParts(c); ok {
		bodies = make([]paraBody, 0, len(parts))
		for _, pt := range parts {
			if pt.Para < 0 {
				bodies = append(bodies, paraBody{Spans: []textSpan{{Text: pt.Raw}}})
				continue
			}
			bodies = append(bodies, withRawText(styled[pt.Para], pt.Raw))
		}
	}
	// A lone plain paragraph reads back as a plain cell. The decoder keeps
	// Paragraphs for a cell with more than one paragraph, so add an empty one.
	if len(bodies) == 1 && bodies[0].plain() {
		bodies = append(bodies, paraBody{})
	}
	return bodies, nil
}

// plain reports whether the paragraph carries no style the decoder reads.
func (b paraBody) plain() bool {
	return b.ParaShapeID == 0 && len(b.Spans) <= 1 && (len(b.Spans) == 0 || b.Spans[0].ShapeID == 0)
}

// rawPart is one paragraph of a cell's raw text: the index of the IR
// paragraph it spells, or -1 for text with nothing visible.
type rawPart struct {
	Para int
	Raw  string
}

// cellRawParts splits a cell's raw Text into its paragraphs, matching each
// IR paragraph to the newline-joined lines whose flattened text it is.
func cellRawParts(c docir.Cell) ([]rawPart, bool) {
	lines := strings.Split(c.Text, "\n")
	var parts []rawPart
	j := 0
	for pi, p := range c.Paragraphs {
		matched := false
		for !matched && j < len(lines) {
			acc := lines[j]
			k := j + 1
			for docText(acc) != p.Text && k < len(lines) {
				acc += "\n" + lines[k]
				k++
			}
			if docText(acc) == p.Text {
				parts = append(parts, rawPart{Para: pi, Raw: acc})
				j = k
				matched = true
				break
			}
			if docText(lines[j]) != "" {
				return nil, false
			}
			parts = append(parts, rawPart{Para: -1, Raw: lines[j]})
			j++
		}
		if !matched {
			return nil, false
		}
	}
	for ; j < len(lines); j++ {
		if docText(lines[j]) != "" {
			return nil, false
		}
		parts = append(parts, rawPart{Para: -1, Raw: lines[j]})
	}
	return parts, true
}

// withRawText rewrites a paragraph's spans to carry raw, the unflattened
// form of their text, keeping each span's share. It returns b unchanged
// when raw does not flatten to the spans' text.
func withRawText(b paraBody, raw string) paraBody {
	var sb strings.Builder
	for _, sp := range b.Spans {
		sb.WriteString(sp.Text)
	}
	flat := sb.String()
	if len(b.Spans) == 1 {
		// One span: the decoder trims the text, so raw may carry more.
		if docText(raw) != docText(flat) {
			return b
		}
		out := b
		out.Spans = []textSpan{{Text: raw, ShapeID: b.Spans[0].ShapeID}}
		return out
	}
	// raw lost the spaces the decoder trimmed around it; take them back
	// from the spans.
	fr := flattenText(raw)
	leadMax := len(flat) - len(strings.TrimLeftFunc(flat, unicode.IsSpace))
	at := -1
	for i := 0; i <= leadMax; i++ {
		if strings.HasPrefix(flat[i:], fr) && strings.TrimSpace(flat[i+len(fr):]) == "" {
			at = i
			break
		}
	}
	if at < 0 || strings.TrimSpace(flat) == "" {
		return b
	}
	w := []rune(flat[:at] + raw + flat[at+len(fr):])
	if flattenText(string(w)) != flat {
		return b
	}
	out := b
	out.Spans = make([]textSpan, len(b.Spans))
	k, left := 0, len([]rune(b.Spans[0].Text))
	var cur []rune
	for _, r := range w {
		if n := len([]rune(flattenText(string(r)))); n > 0 {
			for left <= 0 && k+1 < len(b.Spans) {
				out.Spans[k] = textSpan{Text: string(cur), ShapeID: b.Spans[k].ShapeID}
				cur = nil
				k++
				left = len([]rune(b.Spans[k].Text))
			}
			left -= n
		}
		cur = append(cur, r)
	}
	out.Spans[k] = textSpan{Text: string(cur), ShapeID: b.Spans[k].ShapeID}
	for k++; k < len(b.Spans); k++ {
		out.Spans[k] = textSpan{ShapeID: b.Spans[k].ShapeID}
	}
	return out
}

// secDefRecords returns the section/column definition records for the first
// paragraph of a section: the golden template with its PAGE_DEF payload set
// from pd. A nil pd keeps the template's default A4 page.
func secDefRecords(pd *docir.PageDef) []byte {
	out := make([]byte, len(templateSecDef))
	copy(out, templateSecDef)
	if pd == nil {
		return out
	}
	for i := 0; i+4 <= len(out); {
		h := binary.LittleEndian.Uint32(out[i : i+4])
		tag, size := uint16(h&0x3FF), int(h>>20)
		i += 4
		if size == 0xFFF {
			if i+4 > len(out) {
				break
			}
			size = int(binary.LittleEndian.Uint32(out[i : i+4]))
			i += 4
		}
		if i+size > len(out) {
			break
		}
		if tag == TagPageDef && size >= 40 {
			d := out[i : i+size]
			for k, v := range []uint32{pd.Width, pd.Height, pd.MarginLeft, pd.MarginRight,
				pd.MarginTop, pd.MarginBottom, pd.HeaderMargin, pd.FooterMargin} {
				binary.LittleEndian.PutUint32(d[4*k:4*k+4], v)
			}
			attr := binary.LittleEndian.Uint32(d[36:40]) &^ 1
			if pd.Landscape {
				attr |= 1
			}
			binary.LittleEndian.PutUint32(d[36:40], attr)
		}
		i += size
	}
	return out
}

// textUnits encodes paragraph text as PARA_TEXT units. Characters that HWP
// stores as controls are written in their control form so DecodeParaText reads
// them back: tab is an eight-unit inline control, line break and 묶음 빈칸 are
// single-unit char controls. Other C0 controls have no HWP text form and are
// dropped.
func textUnitsOf(text string) []uint16 {
	var units []uint16
	for _, r := range text {
		switch {
		case r == '\t':
			units = append(units, CtrlTab, 0, 0, 0, 0, 0, 0, CtrlTab)
		case r == '\n':
			units = append(units, CtrlLineBreak)
		case r == 0xA0:
			units = append(units, CtrlNBSP)
		case r < 32:
			// no HWP text form
		default:
			units = append(units, utf16.Encode([]rune{r})...)
		}
	}
	return units
}

// pageNumCtrlHeader is the CTRL_HEADER payload of a 쪽 번호 위치 (pgnp)
// control: CtrlID, attributes (digit format, bottom-centre position), then the
// user symbol, prefix and suffix characters and the side character '-'.
func pageNumCtrlHeader() []byte {
	d := make([]byte, 16)
	copy(d[0:4], []byte{'p', 'n', 'g', 'p'})
	binary.LittleEndian.PutUint32(d[4:8], 5<<8) // number shape 0 (digit), position 5 (bottom centre)
	binary.LittleEndian.PutUint16(d[14:16], '-')
	return d
}

// paragraph writes one paragraph. sec is non-nil only for the first
// paragraph of a section, which carries the section definition (page setup)
// and section-level controls such as the page number position.
func (e *sectionEncoder) paragraph(level uint16, body paraBody, sec *docir.Section, lastInList bool) ([]byte, error) {
	var out bytes.Buffer
	withSecDef := sec != nil
	pageNum := withSecDef && sec.PageNum
	header := withSecDef && sec.Header != ""
	footer := withSecDef && sec.Footer != ""
	tbl, pic := body.Table, body.Picture

	// Build PARA_TEXT payload (UTF-16LE): the extended controls first, then
	// the text spans, then the paragraph break.
	var textUnits []uint16
	if withSecDef {
		// Extended control char code 2 ("secd") + code 2 ("cold"), 8 uint16 each.
		// 4-byte CtrlID is packed into 2 little-endian uint16 units.
		textUnits = append(textUnits, 2, uint16('d')|uint16('c')<<8, uint16('e')|uint16('s')<<8, 0, 0, 0, 0, 2)
		textUnits = append(textUnits, 2, uint16('d')|uint16('l')<<8, uint16('o')|uint16('c')<<8, 0, 0, 0, 0, 2)
	}
	if pageNum {
		// Extended control char code 21 ("pgnp").
		textUnits = append(textUnits, 21, uint16('p')|uint16('n')<<8, uint16('g')|uint16('p')<<8, 0, 0, 0, 0, 21)
	}
	if header {
		// Extended control char code 16 ("head").
		textUnits = append(textUnits, 16, uint16('d')|uint16('a')<<8, uint16('e')|uint16('h')<<8, 0, 0, 0, 0, 16)
	}
	if footer {
		// Extended control char code 16 ("foot").
		textUnits = append(textUnits, 16, uint16('t')|uint16('o')<<8, uint16('o')|uint16('f')<<8, 0, 0, 0, 0, 16)
	}
	if tbl != nil {
		// Extended control char code 11 ("tbl " -> bytes " lbt"): 0b00 206c 6274 0000 0000 0000 0000 0b00.
		textUnits = append(textUnits, 11, uint16(' ')|uint16('l')<<8, uint16('b')|uint16('t')<<8, 0, 0, 0, 0, 11)
	}
	if pic != nil {
		// Extended control char code 11 ("gso " -> bytes " osg").
		textUnits = append(textUnits, 11, uint16(' ')|uint16('o')<<8, uint16('s')|uint16('g')<<8, 0, 0, 0, 0, 11)
	}
	// PARA_CHAR_SHAPE: one (position, shape) pair per span, positions in
	// UTF-16 units of PARA_TEXT. The first pair always starts at 0 so the
	// leading controls take the first span's shape.
	var shapes []byte
	for i, sp := range body.Spans {
		pos := uint32(len(textUnits))
		if i == 0 {
			pos = 0
		}
		var pair [8]byte
		binary.LittleEndian.PutUint32(pair[0:4], pos)
		binary.LittleEndian.PutUint32(pair[4:8], sp.ShapeID)
		shapes = append(shapes, pair[:]...)
		textUnits = append(textUnits, textUnitsOf(sp.Text)...)
	}
	if len(shapes) == 0 {
		shapes = make([]byte, 8)
	}
	textUnits = append(textUnits, 13) // paragraph break (CR)

	// PARA_HEADER (24 bytes per HWP 5.0.5.0).
	ph := make([]byte, 24)
	nChars := uint32(len(textUnits))
	if lastInList {
		nChars |= 0x80000000
	}
	binary.LittleEndian.PutUint32(ph[0:4], nChars)
	var mask uint32
	if withSecDef {
		mask |= 1 << 2 // section/column def
	}
	if tbl != nil || pic != nil {
		mask |= 1 << 11 // drawing object or table
	}
	if header || footer {
		mask |= 1 << 16
	}
	if pageNum {
		mask |= 1 << 21
	}
	binary.LittleEndian.PutUint32(ph[4:8], mask)
	binary.LittleEndian.PutUint16(ph[8:10], body.ParaShapeID)
	binary.LittleEndian.PutUint16(ph[12:14], uint16(len(shapes)/8)) // charShapeCount
	binary.LittleEndian.PutUint16(ph[16:18], 1)                     // lineAlignCount = 1
	out.Write(EncodeRecord(TagParaHeader, level, ph))

	// PARA_TEXT: Hancom HWP 5.0 forbids PARA_TEXT for empty paragraphs (cc=1, only CR).
	if len(textUnits) > 1 {
		pt := make([]byte, len(textUnits)*2)
		for i, u := range textUnits {
			binary.LittleEndian.PutUint16(pt[i*2:], u)
		}
		out.Write(EncodeRecord(TagParaText, level+1, pt))
	}

	out.Write(EncodeRecord(TagParaCharShape, level+1, shapes))

	var picW, picH, origW, origH uint32
	lineHeight := uint32(1000)
	if pic != nil {
		picW, picH, origW, origH = pictureSize(pic, e.maxWidth)
		lineHeight = picH
	}
	segW := e.segWidth
	if segW == 0 {
		segW = 42520
	}
	starts := lineStartPositions(textUnits, segW)
	// Update PARA_HEADER lineAlignCount (offset 16..18) to match len(starts).
	// PARA_HEADER is the first record in out (4-byte header + 24-byte body).
	if len(out.Bytes()) >= 4+18 {
		binary.LittleEndian.PutUint16(out.Bytes()[4+16:4+18], uint16(len(starts)))
	}
	// PARA_LINE_SEG (36 bytes per line).
	ls := make([]byte, 36*len(starts))
	for li, startPos := range starts {
		off := li * 36
		binary.LittleEndian.PutUint32(ls[off+0:off+4], startPos)
		binary.LittleEndian.PutUint32(ls[off+4:off+8], uint32(li)*(lineHeight+600))
		binary.LittleEndian.PutUint32(ls[off+8:off+12], lineHeight)
		binary.LittleEndian.PutUint32(ls[off+12:off+16], lineHeight)
		binary.LittleEndian.PutUint32(ls[off+16:off+20], lineHeight*850/1000)
		binary.LittleEndian.PutUint32(ls[off+20:off+24], 600)
		binary.LittleEndian.PutUint32(ls[off+28:off+32], segW)
		binary.LittleEndian.PutUint32(ls[off+32:off+36], 0x00060000)
	}
	out.Write(EncodeRecord(TagParaLineSeg, level+1, ls))

	if withSecDef {
		out.Write(secDefRecords(sec.PageDef))
	}
	if pageNum {
		out.Write(EncodeRecord(TagCtrlHeader, level+1, pageNumCtrlHeader()))
	}
	if header {
		b, err := e.headerFooter(level+1, "head", sec.Header, sec.PageDef)
		if err != nil {
			return nil, err
		}
		out.Write(b)
	}
	if footer {
		b, err := e.headerFooter(level+1, "foot", sec.Footer, sec.PageDef)
		if err != nil {
			return nil, err
		}
		out.Write(b)
	}

	if pic != nil {
		binID, err := e.st.binDataID(pic)
		if err != nil {
			return nil, err
		}
		e.pictures++
		out.Write(pictureRecords(level+1, binID, picW, picH, origW, origH, e.pictures))
	}

	// Optional nested table under CTRL_HEADER("tbl ").
	if tbl != nil {
		b, err := e.table(level, tbl)
		if err != nil {
			return nil, err
		}
		out.Write(b)
	}

	return out.Bytes(), nil
}

// headerFooter writes a 머리말 ("head") or 꼬리말 ("foot") control at level
// (spec 표 140): the CTRL_HEADER applying to both odd and even pages, the
// LIST_HEADER with the text area size and one paragraph holding text.
func (e *sectionEncoder) headerFooter(level uint16, id, text string, pd *docir.PageDef) ([]byte, error) {
	var out bytes.Buffer
	ch := make([]byte, 12)
	copy(ch[0:4], []byte{id[3], id[2], id[1], id[0]})
	binary.LittleEndian.PutUint32(ch[8:12], 1) // as 한글 writes it
	out.Write(EncodeRecord(TagCtrlHeader, level, ch))

	height := uint32(4252) // template header/footer margin (15 mm)
	var listAttr uint32
	if id == "foot" {
		listAttr = 2 << 5 // text aligned to the bottom of the footer area
		if pd != nil && pd.FooterMargin > 0 {
			height = pd.FooterMargin
		}
	} else if pd != nil && pd.HeaderMargin > 0 {
		height = pd.HeaderMargin
	}
	lh := make([]byte, 34)
	binary.LittleEndian.PutUint16(lh[0:2], 1) // one paragraph
	binary.LittleEndian.PutUint32(lh[4:8], listAttr)
	binary.LittleEndian.PutUint32(lh[8:12], e.maxWidth)
	binary.LittleEndian.PutUint32(lh[12:16], height)
	out.Write(EncodeRecord(TagListHeader, level+1, lh))

	b, err := e.paragraph(level+1, paraBody{Spans: []textSpan{{Text: text}}}, nil, true)
	if err != nil {
		return nil, err
	}
	out.Write(b)
	return out.Bytes(), nil
}

// table writes the CTRL_HEADER "tbl " of a paragraph at level, its TABLE
// record and each cell's LIST_HEADER followed by the cell's paragraphs.
func (e *sectionEncoder) table(level uint16, tbl *docir.Table) ([]byte, error) {
	var out bytes.Buffer
	// CtrlID("tbl ") is stored in reverse byte order: " lbt" (46-byte header).
	ctrlHdr := make([]byte, 46)
	copy(ctrlHdr[0:4], []byte{' ', 'l', 'b', 't'})
	binary.LittleEndian.PutUint32(ctrlHdr[4:8], 0x082a2211) // standard object flags
	binary.LittleEndian.PutUint32(ctrlHdr[16:20], 42519)    // width
	binary.LittleEndian.PutUint32(ctrlHdr[20:24], uint32(tbl.Rows*2000))
	binary.LittleEndian.PutUint16(ctrlHdr[28:30], 283) // outMargin left
	binary.LittleEndian.PutUint16(ctrlHdr[30:32], 283) // outMargin right
	binary.LittleEndian.PutUint16(ctrlHdr[32:34], 283) // outMargin top
	binary.LittleEndian.PutUint16(ctrlHdr[34:36], 283) // outMargin bottom
	e.tables++
	binary.LittleEndian.PutUint32(ctrlHdr[36:40], 1000+e.tables)
	out.Write(EncodeRecord(TagCtrlHeader, level+1, ctrlHdr))

	// Sort cells deterministically by (Row, Col) and count cells per row.
	cells := make([]docir.Cell, len(tbl.Cells))
	copy(cells, tbl.Cells)
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].Row != cells[j].Row {
			return cells[i].Row < cells[j].Row
		}
		return cells[i].Col < cells[j].Col
	})
	rowCounts := make([]uint16, tbl.Rows)
	for _, c := range cells {
		if c.Row >= 0 && c.Row < tbl.Rows {
			rowCounts[c.Row]++
		}
	}

	// TagTable: 18 header bytes + 2*rows rowCount array + 2 borderFillID + 2 validZoneInfoSize.
	tb := make([]byte, 18+2*tbl.Rows+4)
	binary.LittleEndian.PutUint32(tb[0:4], 0x04000006) // table flags (pageBreak=cell)
	binary.LittleEndian.PutUint16(tb[4:6], uint16(tbl.Rows))
	binary.LittleEndian.PutUint16(tb[6:8], uint16(tbl.Cols))
	binary.LittleEndian.PutUint16(tb[10:12], 510)
	binary.LittleEndian.PutUint16(tb[12:14], 510)
	binary.LittleEndian.PutUint16(tb[14:16], 141)
	binary.LittleEndian.PutUint16(tb[16:18], 141)
	for r, cnt := range rowCounts {
		binary.LittleEndian.PutUint16(tb[18+2*r:20+2*r], cnt)
	}
	binary.LittleEndian.PutUint16(tb[18+2*tbl.Rows:20+2*tbl.Rows], 2) // borderFillID = 2
	out.Write(EncodeRecord(TagTable, level+2, tb))

	colW := uint32(42519)
	if tbl.Cols > 0 {
		colW = 42519 / uint32(tbl.Cols)
	}
	var colWidths []int
	hasExplicitW := false
	for _, c := range cells {
		if c.Width > 0 {
			hasExplicitW = true
			break
		}
	}
	if !hasExplicitW {
		colWidths = docir.AutoColumnWidths(tbl, 42519)
	}
	for _, c := range cells {
		rs := c.RowSpan
		if rs < 1 {
			rs = 1
		}
		cs := c.ColSpan
		if cs < 1 {
			cs = 1
		}
		cw := colW * uint32(cs)
		if colWidths != nil {
			cw = 0
			for k := c.Col; k < c.Col+cs && k < len(colWidths); k++ {
				cw += uint32(colWidths[k])
			}
		}
		if c.Width > 0 {
			cw = uint32(c.Width)
		}
		bodies, err := e.cellBodies(c)
		if err != nil {
			return nil, err
		}
		if len(bodies) > math.MaxInt16 {
			return nil, fmt.Errorf("%w: %d paragraphs in a cell", ErrIDLimit, len(bodies))
		}
		bf, err := e.st.borderFillID(c)
		if err != nil {
			return nil, err
		}
		// LIST_HEADER (47 bytes per HWP 5.0.5.0).
		lh := make([]byte, 47)
		binary.LittleEndian.PutUint16(lh[0:2], uint16(len(bodies))) // paragraphs in cell
		binary.LittleEndian.PutUint16(lh[4:6], 0x0020)              // list property
		binary.LittleEndian.PutUint16(lh[8:10], uint16(c.Col))
		binary.LittleEndian.PutUint16(lh[10:12], uint16(c.Row))
		binary.LittleEndian.PutUint16(lh[12:14], uint16(cs))
		binary.LittleEndian.PutUint16(lh[14:16], uint16(rs))
		binary.LittleEndian.PutUint32(lh[16:20], cw)
		binary.LittleEndian.PutUint32(lh[20:24], uint32(2000*rs))
		binary.LittleEndian.PutUint16(lh[24:26], 510)
		binary.LittleEndian.PutUint16(lh[26:28], 510)
		binary.LittleEndian.PutUint16(lh[28:30], 141)
		binary.LittleEndian.PutUint16(lh[30:32], 141)
		binary.LittleEndian.PutUint16(lh[32:34], bf)
		binary.LittleEndian.PutUint32(lh[34:38], cw) // textWidth
		out.Write(EncodeRecord(TagListHeader, level+2, lh))
		prevSegW := e.segWidth
		if cw > 2020 {
			e.segWidth = cw - 1020
		} else {
			e.segWidth = 1000
		}
		for i, b := range bodies {
			pb, err := e.paragraph(level+2, b, nil, i == len(bodies)-1)
			if err != nil {
				e.segWidth = prevSegW
				return nil, err
			}
			out.Write(pb)
		}
		e.segWidth = prevSegW
	}
	return out.Bytes(), nil
}

// lineStartPositions wraps textUnits against segW (in HWPUNIT) and returns the
// UTF-16 start offset of each line for PARA_LINE_SEG.
func lineStartPositions(units []uint16, segW uint32) []uint32 {
	starts := []uint32{0}
	var lineW uint32
	i := 0
	for i < len(units) {
		u := units[i]
		// Extended control chars (8 uint16 units) take 0 width.
		if u == 2 || u == 11 || u == 16 || u == 21 {
			i += 8
			continue
		}
		if u == 10 { // line break
			i++
			if i < len(units) && units[i] != 13 {
				starts = append(starts, uint32(i))
				lineW = 0
			}
			continue
		}
		if u == 13 { // paragraph break
			i++
			continue
		}
		cw := uint32(550)
		if docir.IsWideRune(rune(u)) {
			cw = 1100
		}
		if lineW > 0 && lineW+cw > segW {
			starts = append(starts, uint32(i))
			lineW = 0
		}
		lineW += cw
		i++
	}
	return starts
}

func hwpParaToIR(p *Paragraph, styles DocStyles) *docir.Paragraph {
	raw := docText(p.Text)
	txt := strings.TrimSpace(raw)
	if txt == "" {
		return nil
	}
	var cs *docir.CharStyle
	if len(p.CharShapes) > 0 && p.CharShapes[0].ShapeID > 0 {
		cs = styles.ToCharStyle(p.CharShapes[0].ShapeID)
	}
	var ps *docir.ParaStyle
	if p.Header.ParaShapeID > 0 {
		ps = styles.ToParaStyle(p.Header.ParaShapeID)
	}
	var runs []docir.TextRun
	if len(p.CharShapes) > 1 {
		runes := []rune(p.Text)
		starts := charShapeRuneStarts(p)
		for i, span := range p.CharShapes {
			start := starts[i]
			end := len(runes)
			if i+1 < len(starts) && starts[i+1] < end {
				end = starts[i+1]
			}
			if end <= start {
				continue
			}
			seg := flattenText(string(runes[start:end]))
			if seg == "" {
				continue
			}
			var rcs *docir.CharStyle
			if span.ShapeID > 0 {
				rcs = styles.ToCharStyle(span.ShapeID)
			}
			runs = append(runs, docir.TextRun{Text: seg, CharStyle: rcs})
		}
		if len(runs) <= 1 {
			runs = nil
		}
	}
	return &docir.Paragraph{
		Text:      txt,
		CharStyle: cs,
		ParaStyle: ps,
		Runs:      runs,
	}
}

// charShapeRuneStarts converts each PARA_CHAR_SHAPE position, a UTF-16 unit
// offset into PARA_TEXT that counts controls (eight units for inline and
// extended ones) and surrogate pairs, into a rune index into p.Text.
func charShapeRuneStarts(p *Paragraph) []int {
	runes := []rune(p.Text)
	starts := make([]int, len(p.CharShapes))
	unit, ri, ci := 0, 0, 0
	for i, span := range p.CharShapes {
		for unit < int(span.Pos) {
			if ci < len(p.Controls) && p.Controls[ci].Pos == unit {
				code := p.Controls[ci].Code
				if ctrlHasChar(code) {
					ri++
				}
				unit += ctrlWidth(code)
				ci++
				continue
			}
			if ri >= len(runes) {
				break
			}
			if runes[ri] > 0xFFFF {
				unit += 2
			} else {
				unit++
			}
			ri++
		}
		if ri > len(runes) {
			ri = len(runes)
		}
		starts[i] = ri
	}
	return starts
}

// ctrlHasChar reports whether DecodeParaText writes a character into Text
// for the control.
func ctrlHasChar(code uint16) bool {
	switch code {
	case CtrlLineBreak, CtrlTab, CtrlHyphen, CtrlNBSP, CtrlFixedSpace:
		return true
	}
	return false
}

func hwpTableToIR(tab *Table, styles DocStyles, binMap map[string][]byte, docCompressed bool) *docir.Table {
	t := &docir.Table{
		Rows:  int(tab.Rows),
		Cols:  int(tab.Cols),
		Cells: make([]docir.Cell, 0, len(tab.Cells)),
	}
	for _, c := range tab.Cells {
		rs := int(c.RowSpan)
		if rs < 1 {
			rs = 1
		}
		cs := int(c.ColSpan)
		if cs < 1 {
			cs = 1
		}
		var cellParas []docir.Paragraph
		hasStyledOrMulti := len(c.Paragraphs) > 1
		for _, cp := range c.Paragraphs {
			if irp := hwpParaToIR(cp, styles); irp != nil {
				if irp.CharStyle != nil || irp.ParaStyle != nil || len(irp.Runs) > 0 {
					hasStyledOrMulti = true
				}
				cellParas = append(cellParas, *irp)
			}
		}
		if !hasStyledOrMulti {
			cellParas = nil
		}
		var nestedTables []*docir.Table
		for _, nt := range Tables(c.Paragraphs) {
			nestedTables = append(nestedTables, hwpTableToIR(nt, styles, binMap, docCompressed))
		}
		var cellImages []*docir.Image
		for _, cp := range c.Paragraphs {
			cellImages = append(cellImages, ExtractDirectImages(cp.Record, styles, binMap, docCompressed)...)
		}
		cell := docir.Cell{
			Row:        int(c.Row),
			Col:        int(c.Col),
			RowSpan:    rs,
			ColSpan:    cs,
			Text:       storedText(c),
			Paragraphs: cellParas,
			Tables:     nestedTables,
			Images:     cellImages,
		}
		// Only attach non-default BorderFill styling when present in DocInfo.
		if c.BorderFillID > 2 {
			if bf, ok := styles.BorderFillByID(c.BorderFillID); ok {
				cell.BgColor = bf.BgColor
				if !bf.HasBorder {
					cell.Border = "none"
				}
			}
		}
		t.Cells = append(t.Cells, cell)
	}
	return t
}

// storedText joins the stored paragraph texts of a cell, without the numbers
// and bullets: the IR keeps those as paragraph styles.
func storedText(c *Cell) string {
	var parts []string
	for _, p := range c.Paragraphs {
		if t := strings.TrimSpace(p.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}
