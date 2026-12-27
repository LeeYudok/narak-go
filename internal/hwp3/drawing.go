package hwp3

// pictureDrawing is the 그림 종류 (offset 74 of the picture info) of a drawing
// made of shapes.
const pictureDrawing = 3

// Drawing object layout (HWP 3.0 §11). A drawing is a frame header followed by
// a tree of shapes, stored depth first. Every length field leaves out its own
// four bytes.
const (
	drawingFrameSize   = 24 // frame header after its length field
	shapeHeaderSize    = 92 // common header with its length field and basic attributes
	shapeOptionsOffset = 88
	shapeRotationSize  = 32
	shapeGradientSize  = 28
	shapePatternSize   = 278
	maxShapes          = 100000
)

// Bits of the shape options and of the connection info.
const (
	optGradient = 1 << 16
	optRotation = 1 << 17
	optPattern  = 1 << 18
	hasSibling  = 1
	hasChild    = 2
)

// Shape kinds (개체 종류) with a detail block of their own. The others, such as
// containers and rectangles, have two lengths followed by their data.
const (
	shapeLine           = 1
	shapeArc            = 4
	shapePolygon        = 5
	shapeTextBox        = 6
	shapeCurve          = 7
	shapeRotatedEllipse = 8
	shapeRotatedArc     = 9
	shapeOpenCurve      = 10
	shapeClosedCurve    = 11
)

// drawing returns the text written inside the shapes of a drawing, in the
// order they are stored. A drawing that breaks off keeps the text read so far.
func (p *parser) drawing(data []byte, depth int) []Paragraph {
	outer := p.r
	p.r = &reader{b: data}
	defer func() { p.r = outer }()
	paras, err := p.shapes(depth)
	if err != nil {
		p.badDrawings++
	}
	return paras
}

func (p *parser) shapes(depth int) ([]Paragraph, error) {
	r := p.r
	size, err := r.u32("drawing frame")
	if err != nil {
		return nil, err
	}
	if err := r.skip(max(int(size), drawingFrameSize), "drawing frame"); err != nil {
		return nil, err
	}
	var out []Paragraph
	// open counts the shapes still due: a shape brings its next sibling and its
	// first child, so the order on disk needs no tree.
	for open, n := 1, 0; open > 0; n++ {
		if n >= maxShapes {
			return out, &Error{Kind: KindLimit, Offset: r.off, Msg: "too many shapes in a drawing"}
		}
		links, text, err := p.shape(depth)
		out = append(out, text...)
		if err != nil {
			return out, err
		}
		open--
		if links&hasSibling != 0 {
			open++
		}
		if links&hasChild != 0 {
			open++
		}
	}
	return out, nil
}

// shape reads one shape and returns its connection info and its text.
func (p *parser) shape(depth int) (uint16, []Paragraph, error) {
	r := p.r
	start := r.off
	head, err := r.bytes(shapeHeaderSize, "shape header")
	if err != nil {
		return 0, nil, err
	}
	size := int(uint32(le16(head, 0)) | uint32(le16(head, 2))<<16)
	kind, links := le16(head, 4), le16(head, 6)
	options := uint32(le16(head, shapeOptionsOffset)) | uint32(le16(head, shapeOptionsOffset+2))<<16
	extra := 0
	if options&optRotation != 0 {
		extra += shapeRotationSize
	}
	if options&optGradient != 0 {
		extra += shapeGradientSize
	}
	if options&optPattern != 0 {
		extra += shapePatternSize
	}
	if err := r.skip(extra, "shape attributes"); err != nil {
		return 0, nil, err
	}
	var text []Paragraph
	// The header of a shape made into a text box runs on with its text.
	if rest := start + 4 + size - r.off; rest > 0 && kind != shapeTextBox {
		block, err := r.bytes(rest, "shape header")
		if err != nil {
			return 0, nil, err
		}
		if text, err = p.shapeText(block, depth); err != nil {
			return links, text, err
		}
	}
	more, err := p.shapeDetail(kind, depth)
	return links, append(text, more...), err
}

// shapeText reads a text box block: the lengths of its two parts, a first part
// without text, and the paragraph list.
func (p *parser) shapeText(block []byte, depth int) ([]Paragraph, error) {
	outer := p.r
	p.r = &reader{b: block}
	defer func() { p.r = outer }()
	first, second, err := p.shapeParts()
	if err != nil || second == 0 || first+second != len(block)-8 {
		return []Paragraph{}, nil // an unknown header extension, not text
	}
	if err := p.r.skip(first, "text box"); err != nil {
		return nil, err
	}
	return p.paragraphList(depth)
}

func (p *parser) shapeParts() (first, second int, err error) {
	a, err := p.r.u32("shape detail")
	if err != nil {
		return 0, 0, err
	}
	b, err := p.r.u32("shape detail")
	return int(a), int(b), err
}

// shapeDetail reads the data after the common header, which only a text box
// fills with text.
func (p *parser) shapeDetail(kind uint16, depth int) ([]Paragraph, error) {
	r := p.r
	const pointSize = 8
	switch kind {
	case shapeRotatedArc:
		return []Paragraph{}, nil
	case shapeLine, shapeArc:
		return []Paragraph{}, r.skip(12, "line")
	case shapeRotatedEllipse:
		return []Paragraph{}, r.skip(24, "ellipse")
	case shapePolygon, shapeCurve, shapeOpenCurve, shapeClosedCurve:
		head, err := r.bytes(12, "polygon")
		if err != nil {
			return nil, err
		}
		size := pointSize
		if kind == shapeOpenCurve || kind == shapeClosedCurve {
			size++ // one attribute byte per line
		}
		count := int(uint32(le16(head, 4)) | uint32(le16(head, 6))<<16)
		return []Paragraph{}, r.skip(count*size, "polygon points")
	}
	first, second, err := p.shapeParts()
	if err != nil {
		return nil, err
	}
	if kind != shapeTextBox {
		return []Paragraph{}, r.skip(first+second, "shape detail")
	}
	if err := r.skip(first, "text box"); err != nil {
		return nil, err
	}
	block, err := r.bytes(second, "text box")
	if err != nil || second == 0 {
		return nil, err
	}
	p.r = &reader{b: block}
	defer func() { p.r = r }()
	return p.paragraphList(depth)
}
