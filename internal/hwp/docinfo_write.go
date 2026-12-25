package hwp

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
)

// ErrIDLimit is returned when a document needs more DocInfo entries of one
// kind than an HWP 16-bit ID can address.
var ErrIDLimit = errors.New("hwp: too many DocInfo entries for a 16-bit ID")

// idMappings indexes of the ID_MAPPINGS record (spec 표 15).
const (
	idmBinData    = 0
	idmFontFirst  = 1 // 한글 글꼴; the seven language groups follow in order
	idmFontGroups = 7
	idmBorderFill = 8
	idmCharShape  = 9
	idmParaShape  = 13
)

// cellFill is the IR view of a cell BORDER_FILL: border on or off and an
// optional solid background colour.
type cellFill struct {
	NoBorder bool
	BgColor  string // "#RRGGBB" or ""
}

// binItem is one embedded binary (BIN_DATA entry plus its BinData stream).
type binItem struct {
	Ext  string // lowercase extension, e.g. "png"
	Data []byte
}

// styleTable collects the DocInfo entries a document needs beyond the
// golden template. IDs are handed out in first-use order, after the
// template's own entries, so encoding is deterministic and ID 0 (and the
// template's border fills 1–2) keep their "no style" meaning for the decoder.
type styleTable struct {
	base        [18]uint32 // template ID_MAPPINGS counts
	faces       []string
	charShapes  []docir.CharStyle
	paraShapes  []docir.ParaStyle
	borderFills []cellFill
	bins        []binItem
}

// newStyleTable reads the template's ID_MAPPINGS counts.
func newStyleTable(tmpl []*Record) (*styleTable, error) {
	st := &styleTable{}
	found := false
	for _, r := range tmpl {
		if r.Tag != TagIDMappings {
			continue
		}
		for i := range st.base {
			if 4*i+4 <= len(r.Data) {
				st.base[i] = binary.LittleEndian.Uint32(r.Data[4*i:])
			}
		}
		found = true
	}
	if !found {
		return nil, errors.New("hwp: template DocInfo has no ID_MAPPINGS record")
	}
	return st, nil
}

// charShapeID returns the CHAR_SHAPE index for cs, adding it when new.
// A nil or empty style maps to the template's default shape 0.
func (st *styleTable) charShapeID(cs *docir.CharStyle) (uint32, error) {
	if cs == nil || *cs == (docir.CharStyle{}) {
		return 0, nil
	}
	st.faceIndex(cs.Font)
	for i, have := range st.charShapes {
		if have == *cs {
			return st.base[idmCharShape] + uint32(i), nil
		}
	}
	st.charShapes = append(st.charShapes, *cs)
	return st.base[idmCharShape] + uint32(len(st.charShapes)-1), nil
}

// paraShapeID returns the PARA_SHAPE index for ps, adding it when new.
func (st *styleTable) paraShapeID(ps *docir.ParaStyle) (uint16, error) {
	if ps == nil || *ps == (docir.ParaStyle{}) {
		return 0, nil
	}
	idx := -1
	for i, have := range st.paraShapes {
		if have == *ps {
			idx = i
			break
		}
	}
	if idx < 0 {
		st.paraShapes = append(st.paraShapes, *ps)
		idx = len(st.paraShapes) - 1
	}
	id := st.base[idmParaShape] + uint32(idx)
	if id > math.MaxUint16 {
		return 0, fmt.Errorf("%w: para shape %d", ErrIDLimit, id)
	}
	return uint16(id), nil
}

// borderFillID returns the 1-based BORDER_FILL ID for a cell. Cells without
// background or border override use the template's solid-border fill 2.
func (st *styleTable) borderFillID(c docir.Cell) (uint16, error) {
	cf := cellFill{NoBorder: c.Border == "none", BgColor: c.BgColor}
	if cf == (cellFill{}) {
		return 2, nil
	}
	idx := -1
	for i, have := range st.borderFills {
		if have == cf {
			idx = i
			break
		}
	}
	if idx < 0 {
		st.borderFills = append(st.borderFills, cf)
		idx = len(st.borderFills) - 1
	}
	id := st.base[idmBorderFill] + uint32(idx) + 1
	if id > math.MaxUint16 {
		return 0, fmt.Errorf("%w: border fill %d", ErrIDLimit, id)
	}
	return uint16(id), nil
}

// faceIndex returns the position of name among the added faces, adding it
// when new. ok is false for an empty name or the template's own face, which
// every language group already has at index 0.
func (st *styleTable) faceIndex(name string) (idx int, ok bool) {
	if name == "" || name == templateFaceName {
		return 0, false
	}
	for i, have := range st.faces {
		if have == name {
			return i, true
		}
	}
	st.faces = append(st.faces, name)
	return len(st.faces) - 1, true
}

// binDataID returns the 1-based BinData ID for an image, sharing one entry
// between identical images.
func (st *styleTable) binDataID(img *docir.Image) (uint16, error) {
	ext := imageExt(img.Format)
	idx := -1
	for i, have := range st.bins {
		if have.Ext == ext && bytes.Equal(have.Data, img.Data) {
			idx = i
			break
		}
	}
	if idx < 0 {
		st.bins = append(st.bins, binItem{Ext: ext, Data: img.Data})
		idx = len(st.bins) - 1
	}
	id := st.base[idmBinData] + uint32(idx) + 1
	if id > math.MaxUint16 {
		return 0, fmt.Errorf("%w: bin data %d", ErrIDLimit, id)
	}
	return uint16(id), nil
}

// imageExt normalizes an IR image format into a BinData extension.
func imageExt(format string) string {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	if ext == "" {
		return "png"
	}
	return ext
}

// templateFaceName is the face every template FACE_NAME record carries.
const templateFaceName = "함초롬바탕"

// templateDocInfoRecords inflates and parses the golden DocInfo stream.
func templateDocInfoRecords() ([]*Record, error) {
	fr := flate.NewReader(bytes.NewReader(templateDocInfo))
	raw, err := io.ReadAll(fr)
	if cerr := fr.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("hwp: inflating template DocInfo: %w", err)
	}
	recs, err := ReadRecords(raw)
	if err != nil {
		return nil, fmt.Errorf("hwp: template DocInfo: %w", err)
	}
	var flat []*Record
	Walk(recs, func(r *Record) { flat = append(flat, r) })
	return flat, nil
}

// buildDocInfo writes the uncompressed DocInfo stream: the template records
// with the collected entries appended after the template's own entries of
// each kind, ID_MAPPINGS counts raised to match and the section count set.
func (st *styleTable) buildDocInfo(tmpl []*Record, sections int) ([]byte, error) {
	if sections < 1 || sections > math.MaxUint16 {
		return nil, fmt.Errorf("%w: %d sections", ErrIDLimit, sections)
	}
	last := map[uint16]int{}
	for i, r := range tmpl {
		last[r.Tag] = i
	}
	for g := range idmFontGroups {
		if st.base[idmFontFirst+g] == 0 {
			return nil, fmt.Errorf("hwp: template DocInfo has no face in language group %d", g)
		}
	}
	faceSeen := 0
	var out bytes.Buffer
	for i, r := range tmpl {
		data := r.Data
		switch r.Tag {
		case TagDocumentProperties:
			data = append([]byte(nil), r.Data...)
			if len(data) >= 2 {
				binary.LittleEndian.PutUint16(data[0:2], uint16(sections))
			}
		case TagIDMappings:
			data = st.idMappings(r.Data)
		}
		out.Write(EncodeRecord(r.Tag, r.Level, data))
		switch r.Tag {
		case TagIDMappings:
			for k, b := range st.bins {
				out.Write(EncodeRecord(TagBinData, r.Level+1, binDataRecord(st.base[idmBinData]+uint32(k)+1, b.Ext)))
			}
		case TagFaceName:
			// Each language group gets the added faces right after its own,
			// so a Hangul face index is also its index in the decoder's
			// concatenated face list.
			faceSeen++
			if _, end := faceGroupEnd(st.base, faceSeen); end {
				for _, name := range st.faces {
					out.Write(EncodeRecord(TagFaceName, r.Level, faceNameRecord(name)))
				}
			}
		case TagBorderFill:
			if i == last[TagBorderFill] {
				for _, bf := range st.borderFills {
					out.Write(EncodeRecord(TagBorderFill, r.Level, borderFillRecord(bf)))
				}
			}
		case TagCharShape:
			if i == last[TagCharShape] {
				for _, cs := range st.charShapes {
					rec, err := st.charShapeRecord(r.Data, cs)
					if err != nil {
						return nil, err
					}
					out.Write(EncodeRecord(TagCharShape, r.Level, rec))
				}
			}
		case TagParaShape:
			if i == last[TagParaShape] {
				for _, ps := range st.paraShapes {
					out.Write(EncodeRecord(TagParaShape, r.Level, paraShapeRecord(r.Data, ps)))
				}
			}
		}
	}
	return out.Bytes(), nil
}

// faceGroupEnd reports whether the n-th FACE_NAME record (1-based) is the
// last face of a language group, and which group.
func faceGroupEnd(base [18]uint32, n int) (group int, end bool) {
	var sum uint32
	for g := range idmFontGroups {
		sum += base[idmFontFirst+g]
		if uint32(n) == sum {
			return g, true
		}
	}
	return 0, false
}

// idMappings returns the ID_MAPPINGS payload with the added entries counted.
func (st *styleTable) idMappings(tmpl []byte) []byte {
	d := append([]byte(nil), tmpl...)
	add := func(i int, n int) {
		if 4*i+4 <= len(d) {
			binary.LittleEndian.PutUint32(d[4*i:], st.base[i]+uint32(n))
		}
	}
	add(idmBinData, len(st.bins))
	for g := range idmFontGroups {
		add(idmFontFirst+g, len(st.faces))
	}
	add(idmBorderFill, len(st.borderFills))
	add(idmCharShape, len(st.charShapes))
	add(idmParaShape, len(st.paraShapes))
	return d
}

// faceNameRecord is a FACE_NAME payload (spec 표 19) with no alternate font,
// type information or default font: attribute byte, name length, name.
func faceNameRecord(name string) []byte {
	u := utf16.Encode([]rune(name))
	d := make([]byte, 3+2*len(u))
	binary.LittleEndian.PutUint16(d[1:3], uint16(len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(d[3+2*i:], c)
	}
	return d
}

// binDataRecord is a BIN_DATA payload (spec 표 17) for an embedded item
// stored as BinData/BIN%04X.<ext>, compressed as the FileHeader says.
func binDataRecord(id uint32, ext string) []byte {
	u := utf16.Encode([]rune(ext))
	d := make([]byte, 6+2*len(u))
	binary.LittleEndian.PutUint16(d[0:2], 1) // type EMBEDDING, compression: follow FileHeader
	binary.LittleEndian.PutUint16(d[2:4], uint16(id))
	binary.LittleEndian.PutUint16(d[4:6], uint16(len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(d[6+2*i:], c)
	}
	return d
}

// binDataStreamName is the BinData storage stream name for an entry.
func binDataStreamName(id uint32, ext string) string {
	return fmt.Sprintf("BinData/BIN%04X.%s", id, ext)
}

// borderFillRecord is a BORDER_FILL payload (spec 표 23): four sides of
// (type, width, colour), the diagonal, then the fill. A solid border is
// type 1 (실선) width 1 (0.12 mm) black, as in the template's fill 2. A
// background colour is a solid fill with no pattern; without one the fill
// type is 0 as in the template.
func borderFillRecord(bf cellFill) []byte {
	size := 40
	if bf.BgColor != "" {
		size = 53
	}
	d := make([]byte, size)
	if !bf.NoBorder {
		for s := range 4 {
			d[2+6*s] = 1
			d[3+6*s] = 1
		}
	}
	d[26] = 1 // diagonal line type, as in the template
	if bf.BgColor != "" {
		binary.LittleEndian.PutUint32(d[32:36], 1) // solid fill
		binary.LittleEndian.PutUint32(d[36:40], colorRef(bf.BgColor))
		binary.LittleEndian.PutUint32(d[40:44], 0)          // pattern colour
		binary.LittleEndian.PutUint32(d[44:48], 0xFFFFFFFF) // pattern type: none
	}
	return d
}

// charShapeRecord is a CHAR_SHAPE payload (spec 표 33) built from the
// template's default shape with the face, size, attributes and colour set.
func (st *styleTable) charShapeRecord(tmpl []byte, cs docir.CharStyle) ([]byte, error) {
	if len(tmpl) < 56 {
		return nil, fmt.Errorf("hwp: template CHAR_SHAPE is %d bytes, want >= 56", len(tmpl))
	}
	d := append([]byte(nil), tmpl...)
	if idx, ok := st.faceIndex(cs.Font); ok {
		for g := range idmFontGroups {
			id := st.base[idmFontFirst+g] + uint32(idx)
			if id > math.MaxUint16 {
				return nil, fmt.Errorf("%w: face %d", ErrIDLimit, id)
			}
			binary.LittleEndian.PutUint16(d[2*g:], uint16(id))
		}
	}
	if cs.SizePt > 0 {
		binary.LittleEndian.PutUint32(d[42:46], uint32(int32(math.Round(cs.SizePt*100))))
	}
	attr := binary.LittleEndian.Uint32(d[46:50]) &^ 0xF
	if cs.Italic {
		attr |= 1 << 0
	}
	if cs.Bold {
		attr |= 1 << 1
	}
	if cs.Underline {
		attr |= 1 << 2 // underline below the text
	}
	binary.LittleEndian.PutUint32(d[46:50], attr)
	binary.LittleEndian.PutUint32(d[52:56], colorRef(cs.Color))
	return d, nil
}

// paraShapeRecord is a PARA_SHAPE payload (spec 표 43) built from the
// template's default shape with alignment, margins, spacing and percent line spacing set.
func paraShapeRecord(tmpl []byte, ps docir.ParaStyle) []byte {
	d := append([]byte(nil), tmpl...)
	if len(d) < 28 {
		return d
	}
	var align uint32
	switch ps.Align {
	case "left":
		align = 1
	case "right":
		align = 2
	case "center":
		align = 3
	case "distribute":
		align = 4
	}
	attr := binary.LittleEndian.Uint32(d[0:4])&^(0x7<<2) | align<<2
	binary.LittleEndian.PutUint32(d[0:4], attr)
	binary.LittleEndian.PutUint32(d[4:8], uint32(int32(ps.MarginLeft*2)))
	binary.LittleEndian.PutUint32(d[8:12], uint32(int32(ps.MarginRight*2)))
	binary.LittleEndian.PutUint32(d[12:16], uint32(int32(ps.Indent*2)))
	binary.LittleEndian.PutUint32(d[16:20], uint32(int32(ps.SpaceBefore*2)))
	binary.LittleEndian.PutUint32(d[20:24], uint32(int32(ps.SpaceAfter*2)))
	if ps.LineSpacing > 0 {
		binary.LittleEndian.PutUint32(d[24:28], uint32(int32(ps.LineSpacing)))
		if len(d) >= 54 {
			binary.LittleEndian.PutUint32(d[50:54], uint32(int32(ps.LineSpacing)))
		}
	}
	return d
}

// colorRef converts "#RRGGBB" into an HWP COLORREF (0x00BBGGRR). Anything
// else is black.
func colorRef(hex string) uint32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 0
	}
	var v uint32
	for _, c := range s {
		var n uint32
		switch {
		case c >= '0' && c <= '9':
			n = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			n = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			n = uint32(c-'A') + 10
		default:
			return 0
		}
		v = v<<4 | n
	}
	r, g, b := v>>16&0xFF, v>>8&0xFF, v&0xFF
	return b<<16 | g<<8 | r
}
