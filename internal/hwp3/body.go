package hwp3

import (
	"fmt"
	"strings"

	"narak/internal/docir"
	"narak/internal/eqedit"
)

// Fixed record sizes in the paragraph stream (HWP 3.0 §6).
const (
	paraHeaderSize  = 43  // 문단 정보 without the paragraph shape
	paraShapeSize   = 187 // 문단 모양
	charShapeSize   = 31  // 글자 모양
	lineInfoSize    = 14  // 줄 정보
	endOfListTail   = 40  // bytes after the 3 read from an empty (end) paragraph
	tableInfoSize   = 84  // 상자 정보
	cellInfoSize    = 27  // 셀 정보
	pictureInfoSize = 348 // 그림 정보
	lineObjInfoSize = 84  // 선 정보
	commentInfoSize = 8   // 숨은 설명
	headerInfoSize  = 10  // 머리말/꼬리말
	noteInfoSize    = 14  // 각주/미주
	bookmarkSize    = 34
	dateFormatSize  = 76
	dateCodeSize    = 88
	outlineNumSize  = 62
)

// maxDepth bounds paragraph-list nesting (tables in cells in text boxes…).
const maxDepth = 16

// maxFieldSize bounds the variable-length data of fields and
// cross-references; longer values are taken as corruption.
const maxFieldSize = 1000000

// Control codes below 32 that occur in paragraph text (HWP 3.0 표 31).
const (
	chParaEnd     = 13
	chField       = 5
	chBookmark    = 6
	chDateFormat  = 7
	chDateCode    = 8
	chTab         = 9
	chBox         = 10 // table, text box, equation or button
	chPicture     = 11
	chLine        = 14
	chComment     = 15
	chHeaderFoot  = 16
	chNote        = 17
	chAutoNumber  = 18
	chPageNumPos  = 20
	chMailMerge   = 22
	chCharOverlap = 23
	chHyphen      = 24
	chTitleMark   = 25
	chIndexMark   = 26
	chOutlineNum  = 28
	chCrossRef    = 29
	chKeepSpace   = 30 // 묶음 빈칸
	chFixedSpace  = 31 // 고정폭 빈칸
)

// Box kinds in the 상자 정보 block (offset 78).
const (
	boxTable    = 0
	boxTextBox  = 1
	boxEquation = 2
	boxButton   = 3
)

// ControlKind tags the objects anchored in a paragraph that carry text.
type ControlKind int

const (
	// CtrlTable is a table; Table holds it and Caption its caption.
	CtrlTable ControlKind = iota + 1
	// CtrlTextBox is a text box or button; Paragraphs holds its text.
	CtrlTextBox
	// CtrlPicture is a picture or drawing; Paragraphs holds the text written
	// inside its shapes.
	CtrlPicture
	// CtrlHeader is a running header; Paragraphs holds its text.
	CtrlHeader
	// CtrlFooter is a running footer; Paragraphs holds its text.
	CtrlFooter
	// CtrlNote is a footnote or endnote; Paragraphs holds its text.
	CtrlNote
	// CtrlPageNumber is a page number position marker.
	CtrlPageNumber
	// CtrlComment is a hidden comment block; Paragraphs holds its text.
	CtrlComment
)

// Paragraph is one paragraph: its text and the objects anchored in it, in
// order of appearance.
type Paragraph struct {
	Text     string
	Controls []Control
}

// Control is an object anchored in a paragraph. Which fields are set
// depends on Kind.
type Control struct {
	Kind       ControlKind
	Table      Table
	Paragraphs []Paragraph
	Caption    []Paragraph
	CaptionTop bool // the caption sits above the object
	IsEndnote  bool // for CtrlNote: true when endnote rather than footnote
}

// Table is a table grid; Cells is sorted by (Row, Col) and covers every grid
// position exactly once.
type Table struct {
	Rows  int
	Cols  int
	Cells []Cell
}

// Cell is a table cell at (Row, Col) spanning RowSpan x ColSpan.
type Cell struct {
	Row, Col         int
	RowSpan, ColSpan int
	Paragraphs       []Paragraph
}

// reader reads little-endian values from a byte slice, failing with a
// KindCorrupt *Error instead of reading past the end.
type reader struct {
	b   []byte
	off int
}

func (r *reader) truncated(what string, n int) error {
	return &Error{Kind: KindCorrupt, Offset: r.off, Msg: fmt.Sprintf("%s: need %d bytes, have %d", what, n, len(r.b)-r.off)}
}

func (r *reader) bytes(n int, what string) ([]byte, error) {
	if n < 0 || n > len(r.b)-r.off {
		return nil, r.truncated(what, n)
	}
	out := r.b[r.off : r.off+n]
	r.off += n
	return out, nil
}

func (r *reader) skip(n int, what string) error {
	_, err := r.bytes(n, what)
	return err
}

func (r *reader) u8(what string) (uint8, error) {
	b, err := r.bytes(1, what)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (r *reader) u16(what string) (uint16, error) {
	b, err := r.bytes(2, what)
	if err != nil {
		return 0, err
	}
	return uint16(b[0]) | uint16(b[1])<<8, nil
}

func (r *reader) u32(what string) (uint32, error) {
	b, err := r.bytes(4, what)
	if err != nil {
		return 0, err
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24, nil
}

// le16 reads a little-endian uint16 at off of b, which the caller has
// already bounds-checked.
func le16(b []byte, off int) uint16 {
	return uint16(b[off]) | uint16(b[off+1])<<8
}

// parser walks the paragraph stream.
type parser struct {
	r *reader
	// unmapped counts the character codes with no known Unicode character.
	unmapped int
	// badDrawings counts the drawings whose shapes could not all be read.
	badDrawings int
}

// paragraphList reads paragraphs up to the empty paragraph that ends a list.
func (p *parser) paragraphList(depth int) ([]Paragraph, error) {
	if depth >= maxDepth {
		return nil, &Error{Kind: KindLimit, Offset: p.r.off, Msg: fmt.Sprintf("paragraph nesting exceeds %d levels", maxDepth)}
	}
	var out []Paragraph
	for {
		para, more, err := p.paragraph(depth)
		if err != nil {
			return nil, err
		}
		if !more {
			return out, nil
		}
		out = append(out, para)
	}
}

// paragraph reads one paragraph. more is false at the end-of-list marker.
func (p *parser) paragraph(depth int) (para Paragraph, more bool, err error) {
	r := p.r
	followPrev, err := r.u8("paragraph header")
	if err != nil {
		return Paragraph{}, false, err
	}
	count, err := r.u16("paragraph header")
	if err != nil {
		return Paragraph{}, false, err
	}
	if count == 0 {
		return Paragraph{}, false, r.skip(endOfListTail, "end-of-list paragraph")
	}
	head, err := r.bytes(paraHeaderSize-3, "paragraph header")
	if err != nil {
		return Paragraph{}, false, err
	}
	lineCount := int(head[0]) | int(head[1])<<8
	hasCharShapes := head[2] != 0
	if followPrev == 0 {
		if err := r.skip(paraShapeSize, "paragraph shape"); err != nil {
			return Paragraph{}, false, err
		}
	}
	if err := r.skip(lineCount*lineInfoSize, "line info"); err != nil {
		return Paragraph{}, false, err
	}
	if hasCharShapes {
		for i := 0; i < int(count); i++ {
			flag, err := r.u8("character shape flag")
			if err != nil {
				return Paragraph{}, false, err
			}
			if flag != 1 {
				if err := r.skip(charShapeSize, "character shape"); err != nil {
					return Paragraph{}, false, err
				}
			}
		}
	}
	text, controls, err := p.text(int(count), depth)
	if err != nil {
		return Paragraph{}, false, err
	}
	return Paragraph{Text: text, Controls: controls}, true, nil
}

// text reads the count hchar units of a paragraph's text. Control codes
// take several units: their fixed data counts toward count, the data of
// objects (boxes, pictures, notes…) does not.
func (p *parser) text(count, depth int) (string, []Control, error) {
	r := p.r
	var runes []rune
	var controls []Control
	for i := 0; i < count; {
		ch, err := r.u16("character")
		if err != nil {
			return "", nil, err
		}
		i++
		if ch == 0 || ch == chParaEnd {
			continue
		}
		if ch >= 32 {
			before := len(runes)
			if runes = appendHChar(runes, ch); len(runes) == before {
				p.unmapped++
			}
			continue
		}
		units, err := p.control(ch, &runes, &controls, depth)
		if err != nil {
			return "", nil, err
		}
		i += units
	}
	return string(runes), controls, nil
}

// control reads the data following control code ch and returns how many
// more hchar units of the paragraph's count it used.
func (p *parser) control(ch uint16, runes *[]rune, controls *[]Control, depth int) (int, error) {
	r := p.r
	switch ch {
	case chKeepSpace, chFixedSpace:
		*runes = append(*runes, ' ')
		return 1, r.skip(2, "blank")
	case chHyphen:
		*runes = append(*runes, '-')
		return 2, r.skip(4, "hyphen")
	case chTitleMark:
		return 2, r.skip(4, "title mark")
	case chTab:
		*runes = append(*runes, '\t')
		return 3, r.skip(6, "tab")
	case chCharOverlap:
		b, err := r.bytes(8, "character overlap")
		if err != nil {
			return 0, err
		}
		for k := 0; k < 3; k++ {
			if c := uint16(b[2*k]) | uint16(b[2*k+1])<<8; c >= 32 {
				*runes = appendHChar(*runes, c)
			}
		}
		return 4, nil
	case chMailMerge:
		return 11, r.skip(22, "mail merge field")
	case chIndexMark:
		return 122, r.skip(244, "index mark")
	case chOutlineNum:
		b, err := r.bytes(outlineNumSize, "outline number")
		if err != nil {
			return 0, err
		}
		*runes = append(*runes, []rune(outlineNumber(b))...)
		return outlineNumSize / 2, nil
	case 1:
		return 3, r.skip(6, "control 1")
	case chAutoNumber, 19, chPageNumPos, 21:
		if ch == chPageNumPos {
			*controls = append(*controls, Control{Kind: CtrlPageNumber})
		}
		b, err := r.bytes(6, "number control")
		if err != nil {
			return 0, err
		}
		// 3 picture, 4 table, 5 equation. Page and note numbers are not body text.
		if kind := le16(b, 0); ch == chAutoNumber && kind >= 3 && kind <= 5 {
			*runes = append(*runes, []rune(docir.FormatNumber("digit", int(le16(b, 2))))...)
		}
		return 3, nil
	default:
		return p.object(ch, runes, controls, depth)
	}
}

// outlineLevels is the number of outline levels of HWP 3.0.
const outlineLevels = 7

// outlineNumber reads the 개요 번호 block and returns the number it draws in
// front of the paragraph, such as "가. ". The block keeps the number of every
// level, then the number format and the characters around it for each level.
func outlineNumber(b []byte) string {
	level := int(b[3])
	if le16(b, 0) != 1 || level >= outlineLevels {
		return ""
	}
	format := "digit"
	switch le16(b, 18+2*level) {
	case 1:
		format = "roman_capital"
	case 5:
		format = "hangul_syllable"
	case 8:
		format = "circled_digit"
	}
	side := 32 + 4*level
	out := appendSide(nil, le16(b, side))
	out = append(out, []rune(docir.FormatNumber(format, int(le16(b, 4+2*level))))...)
	return string(append(appendSide(out, le16(b, side+2)), ' '))
}

func appendSide(out []rune, ch uint16) []rune {
	if ch < 32 {
		return out
	}
	return appendHChar(out, ch)
}

// object reads an object control: an 8-byte header (code, data length,
// code), of which 3 units count toward the paragraph, then its data.
func (p *parser) object(ch uint16, runes *[]rune, controls *[]Control, depth int) (int, error) {
	r := p.r
	size, err := r.u32("object header")
	if err != nil {
		return 0, err
	}
	if err := r.skip(2, "object header"); err != nil {
		return 0, err
	}
	units := 3
	switch ch {
	case chBox:
		c, ok, err := p.box(depth)
		if err != nil {
			return 0, err
		}
		if ok {
			*controls = append(*controls, c)
		} else if md := equationMarkdown(c.Paragraphs); md != "" {
			if n := len(*runes); n > 0 && (*runes)[n-1] != ' ' {
				*runes = append(*runes, ' ')
			}
			*runes = append(*runes, []rune(md)...)
		}
	case chPicture:
		c, err := p.picture(depth)
		if err != nil {
			return 0, err
		}
		if len(c.Caption) > 0 || len(c.Paragraphs) > 0 {
			*controls = append(*controls, c)
		}
	case chLine:
		err = r.skip(lineObjInfoSize, "line object")
	case chComment:
		if err = r.skip(commentInfoSize, "hidden comment"); err == nil {
			var paras []Paragraph
			if paras, err = p.paragraphList(depth + 1); err == nil && len(paras) > 0 {
				*controls = append(*controls, Control{Kind: CtrlComment, Paragraphs: paras})
			}
		}
	case chHeaderFoot:
		var info []byte
		if info, err = r.bytes(headerInfoSize, "header/footer"); err == nil {
			c := Control{Kind: CtrlHeader}
			if info[8] == 1 {
				c.Kind = CtrlFooter
			}
			if c.Paragraphs, err = p.paragraphList(depth + 1); err == nil {
				*controls = append(*controls, c)
			}
		}
	case chNote:
		var info []byte
		if info, err = r.bytes(noteInfoSize, "footnote"); err == nil {
			c := Control{Kind: CtrlNote, IsEndnote: info[8] != 0}
			if c.Paragraphs, err = p.paragraphList(depth + 1); err == nil {
				*controls = append(*controls, c)
			}
		}
	case chCrossRef:
		if size < maxFieldSize {
			err = r.skip(int(size), "cross reference")
		}
	case chField:
		if size >= maxFieldSize {
			return 0, &Error{Kind: KindCorrupt, Offset: r.off, Msg: fmt.Sprintf("field data length %d", size)}
		}
		err = r.skip(int(size), "field")
	case chBookmark:
		err = r.skip(bookmarkSize, "bookmark")
	case chDateFormat:
		err = r.skip(dateFormatSize, "date format")
	case chDateCode:
		err = r.skip(dateCodeSize, "date code")
		units += dateCodeSize/2 - 4
	}
	return units, err
}

// picture reads a picture or drawing object: the text inside the shapes of a
// drawing, and the caption. Other extra data (OLE) is skipped.
func (p *parser) picture(depth int) (Control, error) {
	r := p.r
	info, err := r.bytes(pictureInfoSize, "picture info")
	if err != nil {
		return Control{}, err
	}
	extra := int(uint32(info[0]) | uint32(info[1])<<8 | uint32(info[2])<<16 | uint32(info[3])<<24)
	data, err := r.bytes(extra, "picture data")
	if err != nil {
		return Control{}, err
	}
	var text []Paragraph
	if info[74] == pictureDrawing && depth+1 < maxDepth {
		text = p.drawing(data, depth+1)
	}
	caption, err := p.paragraphList(depth + 1)
	if err != nil {
		return Control{}, err
	}
	return Control{Kind: CtrlPicture, Paragraphs: text, Caption: caption, CaptionTop: captionTop(info)}, nil
}

// captionTop reports whether the caption position word (offset 70 of a box
// or picture info block) puts the caption above the object.
func captionTop(info []byte) bool {
	return le16(info, 70) == 1
}

// equationMarkdown returns an equation script as inline LaTeX.
func equationMarkdown(paras []Paragraph) string {
	lines := make([]string, 0, len(paras))
	for _, p := range paras {
		lines = append(lines, p.Text)
	}
	return eqedit.ToInlineMarkdown(strings.Join(lines, "\n"))
}

// box reads a table, text box, equation or button (control 10): the box
// info, one info block per cell, one paragraph list per cell, and the
// caption list. ok is false for equations, which stand in the line; their
// script is then in Paragraphs.
func (p *parser) box(depth int) (c Control, ok bool, err error) {
	r := p.r
	info, err := r.bytes(tableInfoSize, "box info")
	if err != nil {
		return Control{}, false, err
	}
	kind := le16(info, 78)
	cellCount := int(le16(info, 80))
	cellInfo, err := r.bytes(cellCount*cellInfoSize, "cell info")
	if err != nil {
		return Control{}, false, err
	}
	cells := make([]rawCell, cellCount)
	for i := range cells {
		ci := cellInfo[i*cellInfoSize : (i+1)*cellInfoSize]
		x, y := int(le16(ci, 4)), int(le16(ci, 6))
		cells[i] = rawCell{x0: x, y0: y, x1: x + int(le16(ci, 8)), y1: y + int(le16(ci, 10))}
		if cells[i].paras, err = p.paragraphList(depth + 1); err != nil {
			return Control{}, false, err
		}
	}
	caption, err := p.paragraphList(depth + 1)
	if err != nil {
		return Control{}, false, err
	}
	c = Control{Caption: caption, CaptionTop: captionTop(info)}
	switch kind {
	case boxEquation, boxTextBox, boxButton:
		c.Kind = CtrlTextBox
		for _, cell := range cells {
			c.Paragraphs = append(c.Paragraphs, cell.paras...)
		}
		return c, kind != boxEquation, nil
	default:
		c.Kind = CtrlTable
		c.Table = buildTable(cells)
	}
	return c, true, nil
}
