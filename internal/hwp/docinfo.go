package hwp

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
)

// DocStyles holds decoded resource tables from DocInfo.
type DocStyles struct {
	BinData      []BinDataEntry
	FaceNames    []string
	BorderFills  []BorderFill
	CharShapes   []CharShape
	ParaShapes   []ParaShape
	Bullets      []rune // HWPTAG_BULLET characters in ID order
	Tabs         []TabDef
	Numberings   []Numbering
	Styles       []NamedStyle
	faceCounts   [idmFontGroups]uint32
	groupedFaces bool
}

// BinDataEntry is a decoded HWPTAG_BIN_DATA record (spec 표 17).
type BinDataEntry struct {
	StorageID uint16
	Extension string // lowercase, e.g. "png", "jpg", "bmp"
	Compress  byte   // 0=default (follow FileHeader), 1=compressed, 2=uncompressed
}

// BorderFill is a decoded HWPTAG_BORDER_FILL record (spec 표 23).
// BorderSide describes one side (left, right, top, bottom) of a BorderFill.
type BorderSide struct {
	Type  uint8
	Width uint8
	Color string
}

type BorderFill struct {
	HasBorder  bool
	BgColor    string // "#RRGGBB" or ""
	HatchColor string // "#RRGGBB" or ""
	HatchType  uint8  // HWP pattern code, meaningful when HatchColor is set
	Sides      [4]BorderSide
}

// CharShape is a decoded HWPTAG_CHAR_SHAPE record (spec 표 33).
type CharShape struct {
	FaceID             uint16
	FaceIDs            [idmFontGroups]uint16
	Ratio              [idmFontGroups]uint8
	Spacing            [idmFontGroups]int8
	RelSize            [idmFontGroups]uint8
	Offset             [idmFontGroups]int8
	HasLanguageMetrics bool
	SizePt             float64
	Italic             bool
	Bold               bool
	Underline          bool
	Color              string // "#RRGGBB"
}

// ParaShape is a decoded HWPTAG_PARA_SHAPE record (spec 표 43). Margins
// retain the stored value and unit bit. LineSpacing is a percent when
// LineType is 0 and is in half HWPUNIT otherwise.
type ParaShape struct {
	Align       string // "justify", "left", "right", "center", "distribute"
	LineType    uint8  // 0 percent, 1 fixed, 2 margin only, 3 at least
	LineSpacing int
	Left, Right int32
	Indent      int32 // first-line indent; negative is a hanging indent
	Prev, Next  int32 // spacing above and below the paragraph
	HeadType    uint8 // 0 none, 1 outline, 2 numbering, 3 bullet
	HeadLevel   uint8
	HeadID      uint16 // 1-based NUMBERING or BULLET ID
	TabID       uint16 // 0-based TAB_DEF ID
	BreakLatin  uint8  // 0 word, 1 hyphenation, 2 character
	BreakHangul bool   // break between characters
	LineWrap    uint8  // 0 wrap, 1 squeeze, 2 keep
}

// DecodeDocStyles extracts face names, char shapes, and para shapes from DocInfo records.
func DecodeDocStyles(docInfo []*Record) DocStyles {
	var ds DocStyles
	Walk(docInfo, func(r *Record) {
		switch r.Tag {
		case TagIDMappings:
			if len(r.Data) >= 4*(idmFontFirst+idmFontGroups) {
				ds.groupedFaces = true
				for i := range ds.faceCounts {
					ds.faceCounts[i] = binary.LittleEndian.Uint32(r.Data[4*(idmFontFirst+i):])
				}
			}
		case TagBinData:
			if bd, ok := DecodeBinData(r.Data); ok {
				ds.BinData = append(ds.BinData, bd)
			}
		case TagFaceName:
			name, _ := DecodeFaceName(r.Data)
			ds.FaceNames = append(ds.FaceNames, name)
		case TagBorderFill:
			if bf, ok := DecodeBorderFill(r.Data); ok {
				ds.BorderFills = append(ds.BorderFills, bf)
			}
		case TagCharShape:
			cs, _ := DecodeCharShape(r.Data)
			ds.CharShapes = append(ds.CharShapes, cs)
		case TagParaShape:
			ps, _ := DecodeParaShape(r.Data)
			ds.ParaShapes = append(ds.ParaShapes, ps)
		case TagTabDef:
			ds.Tabs = append(ds.Tabs, decodeTabDef(r.Data))
		case TagNumbering:
			ds.Numberings = append(ds.Numberings, decodeNumbering(r.Data))
		case TagStyle:
			ds.Styles = append(ds.Styles, decodeNamedStyle(r.Data))
		case TagBullet:
			if ch, ok := DecodeBullet(r.Data); ok {
				ds.Bullets = append(ds.Bullets, ch)
			} else {
				ds.Bullets = append(ds.Bullets, 0)
			}
		}
	})
	return ds
}

// DecodeBorderFill decodes the four borders and color/pattern fill from a BORDER_FILL record.
func DecodeBorderFill(b []byte) (BorderFill, bool) {
	if len(b) < 36 {
		return BorderFill{}, false
	}
	var sides [4]BorderSide
	hasBorder := false
	for i := 0; i < 4; i++ {
		off := 2 + i*6
		t := b[off]
		w := b[off+1]
		c := binary.LittleEndian.Uint32(b[off+2 : off+6])
		col := fmt.Sprintf("#%02X%02X%02X", c&0xFF, (c>>8)&0xFF, (c>>16)&0xFF)
		sides[i] = BorderSide{Type: t, Width: w, Color: col}
		if t != 0 {
			hasBorder = true
		}
	}
	bf := BorderFill{HasBorder: hasBorder, Sides: sides}
	fillType := binary.LittleEndian.Uint32(b[32:36])
	if fillType&1 != 0 && len(b) >= 40 {
		c := binary.LittleEndian.Uint32(b[36:40])
		if c != 0xFFFFFFFF {
			bf.BgColor = fmt.Sprintf("#%02X%02X%02X", c&0xFF, (c>>8)&0xFF, (c>>16)&0xFF)
		}
		if len(b) >= 48 {
			pattern := binary.LittleEndian.Uint32(b[44:48])
			if pattern < 6 {
				hatch := binary.LittleEndian.Uint32(b[40:44])
				bf.HatchColor = fmt.Sprintf("#%02X%02X%02X", hatch&0xFF, (hatch>>8)&0xFF, (hatch>>16)&0xFF)
				bf.HatchType = uint8(pattern)
			}
		}
	}
	return bf, true
}

// BorderFillByID looks up a 1-based HWP borderFillID.
func (ds DocStyles) BorderFillByID(id uint16) (BorderFill, bool) {
	if id == 0 || int(id) > len(ds.BorderFills) {
		return BorderFill{}, false
	}
	return ds.BorderFills[id-1], true
}

// DecodeFaceName decodes the UTF-16LE font name from a FACE_NAME record.
func DecodeFaceName(b []byte) (string, bool) {
	if len(b) < 1 {
		return "", false
	}
	name, used := docInfoString(b[1:])
	return name, used > 0 && name != ""
}

// DecodeCharShape decodes core formatting fields from a CHAR_SHAPE record.
func DecodeCharShape(b []byte) (CharShape, bool) {
	if len(b) < 56 {
		return CharShape{}, false
	}
	baseSize := int32(binary.LittleEndian.Uint32(b[42:46]))
	attr := binary.LittleEndian.Uint32(b[46:50])
	colorRef := binary.LittleEndian.Uint32(b[52:56])

	r := colorRef & 0xFF
	g := (colorRef >> 8) & 0xFF
	bl := (colorRef >> 16) & 0xFF

	cs := CharShape{
		SizePt:             float64(baseSize) / 100.0,
		Italic:             attr&(1<<0) != 0,
		Bold:               attr&(1<<1) != 0,
		Underline:          (attr>>2)&0x3 != 0,
		Color:              fmt.Sprintf("#%02X%02X%02X", r, g, bl),
		HasLanguageMetrics: true,
	}
	for i := range cs.FaceIDs {
		cs.FaceIDs[i] = binary.LittleEndian.Uint16(b[2*i:])
		cs.Ratio[i] = b[14+i]
		cs.Spacing[i] = int8(b[21+i])
		cs.RelSize[i] = b[28+i]
		cs.Offset[i] = int8(b[35+i])
	}
	cs.FaceID = cs.FaceIDs[0]
	return cs, true
}

// FaceName resolves a language-local FACE_NAME ID in HWP language order.
func (ds DocStyles) FaceName(language int, id uint16) string {
	if language < 0 || language >= idmFontGroups {
		return ""
	}
	index := uint64(id)
	if ds.groupedFaces {
		if uint32(id) >= ds.faceCounts[language] {
			return ""
		}
		for _, count := range ds.faceCounts[:language] {
			index += uint64(count)
		}
	}
	if index >= uint64(len(ds.FaceNames)) {
		return ""
	}
	return ds.FaceNames[index]
}

// DecodeParaShape decodes alignment, margins, spacing, line spacing and the
// paragraph head (outline, numbering or bullet) from a PARA_SHAPE record.
func DecodeParaShape(b []byte) (ParaShape, bool) {
	if len(b) < 28 {
		return ParaShape{}, false
	}
	i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off : off+4])) }
	attr1 := binary.LittleEndian.Uint32(b[0:4])
	align := "justify"
	switch (attr1 >> 2) & 0x7 {
	case 1:
		align = "left"
	case 2:
		align = "right"
	case 3:
		align = "center"
	case 4, 5:
		align = "distribute"
	}
	ps := ParaShape{
		Align:       align,
		LineType:    uint8(attr1 & 0x3),
		Left:        i32(4),
		Right:       i32(8),
		Indent:      i32(12),
		Prev:        i32(16),
		Next:        i32(20),
		HeadType:    uint8((attr1 >> 23) & 0x3),
		HeadLevel:   uint8((attr1 >> 25) & 0x7),
		BreakLatin:  uint8((attr1 >> 5) & 3),
		BreakHangul: attr1&(1<<7) != 0,
	}
	ls := int(i32(24))
	if len(b) >= 30 {
		ps.TabID = binary.LittleEndian.Uint16(b[28:30])
	}
	if len(b) >= 32 {
		ps.HeadID = binary.LittleEndian.Uint16(b[30:32])
	}
	if len(b) >= 46 {
		ps.LineWrap = b[42] & 3
	}
	// Since 5.0.2.5 the line spacing and its type live at the end.
	// A zero there means an older writer filled only offset 24.
	if len(b) >= 54 {
		if v := int(i32(50)); v > 0 {
			ps.LineType = uint8(binary.LittleEndian.Uint32(b[46:50]) & 0x1F)
			ls = v
		}
	}
	if len(b) >= 58 {
		if level := i32(54); level >= 7 && level <= 9 {
			ps.HeadLevel = uint8(level)
		}
	}
	if ls <= 0 {
		ls = 160
		ps.LineType = 0
	}
	ps.LineSpacing = ls
	return ps, true
}

// DecodeBullet decodes the bullet character of an HWPTAG_BULLET record
// (spec 표 42): a 12-byte paragraph head, then the WCHAR bullet.
func DecodeBullet(b []byte) (rune, bool) {
	if len(b) < 14 {
		return 0, false
	}
	ch := rune(binary.LittleEndian.Uint16(b[12:14]))
	if ch == 0 {
		return 0, false
	}
	return ch, true
}

// BulletByID looks up a 1-based HWP bullet ID.
func (ds DocStyles) BulletByID(id uint16) (rune, bool) {
	if id == 0 || int(id) > len(ds.Bullets) {
		return 0, false
	}
	return ds.Bullets[id-1], ds.Bullets[id-1] != 0
}

// ParaShapeByID looks up a 0-based paraShapeID.
func (ds DocStyles) ParaShapeByID(id uint16) (ParaShape, bool) {
	if int(id) >= len(ds.ParaShapes) {
		return ParaShape{}, false
	}
	ps := ds.ParaShapes[id]
	return ps, ps != (ParaShape{})
}

// PageLayout retains the PAGE_DEF values used by the direct HWPX writer.
type PageLayout struct {
	Page    docir.PageDef
	Gutter  uint32
	Binding uint8 // 0 single-sided, 1 left/right, 2 top/bottom
}

// SectionPageDef returns the first complete PAGE_DEF record in a section.
func SectionPageDef(secRecs []*Record) (PageLayout, bool) {
	var pd PageLayout
	found := false
	Walk(secRecs, func(r *Record) {
		if found || r.Tag != TagPageDef || len(r.Data) < 40 {
			return
		}
		pd = PageLayout{
			Page:    decodePageDef(r.Data),
			Gutter:  binary.LittleEndian.Uint32(r.Data[32:36]),
			Binding: uint8(binary.LittleEndian.Uint32(r.Data[36:40])>>1) & 3,
		}
		found = true
	})
	return pd, found
}

// DecodeBinData decodes an HWPTAG_BIN_DATA record (spec 표 17).
func DecodeBinData(b []byte) (BinDataEntry, bool) {
	if len(b) < 6 {
		return BinDataEntry{}, false
	}
	flags := binary.LittleEndian.Uint16(b[0:2])
	typ := flags & 0x0F
	compress := byte((flags >> 4) & 0x03)
	if typ != 1 && typ != 2 {
		// 0 = LINK (external file), skip
		return BinDataEntry{}, false
	}
	storageID := binary.LittleEndian.Uint16(b[2:4])
	extLen := int(binary.LittleEndian.Uint16(b[4:6]))
	ext := ""
	if extLen > 0 && 6+2*extLen <= len(b) {
		u := make([]uint16, extLen)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[6+2*i:])
		}
		ext = strings.ToLower(string(utf16.Decode(u)))
	}
	return BinDataEntry{
		StorageID: storageID,
		Extension: ext,
		Compress:  compress,
	}, true
}

// BinDataByID looks up a 1-based HWP BinDataID.
func (ds DocStyles) BinDataByID(id uint16) (BinDataEntry, bool) {
	if id == 0 || int(id) > len(ds.BinData) {
		return BinDataEntry{}, false
	}
	return ds.BinData[id-1], true
}

// DecodePageDef decodes an HWPTAG_PAGE_DEF record (spec 표 131, 40 bytes).
func DecodePageDef(b []byte) (*docir.PageDef, bool) {
	if len(b) < 40 {
		return nil, false
	}
	pd := decodePageDef(b)
	if isDefaultA4PageDef(&pd) {
		return nil, true
	}
	return &pd, true
}

func decodePageDef(b []byte) docir.PageDef {
	return docir.PageDef{
		Width:        binary.LittleEndian.Uint32(b[0:4]),
		Height:       binary.LittleEndian.Uint32(b[4:8]),
		MarginLeft:   binary.LittleEndian.Uint32(b[8:12]),
		MarginRight:  binary.LittleEndian.Uint32(b[12:16]),
		MarginTop:    binary.LittleEndian.Uint32(b[16:20]),
		MarginBottom: binary.LittleEndian.Uint32(b[20:24]),
		HeaderMargin: binary.LittleEndian.Uint32(b[24:28]),
		FooterMargin: binary.LittleEndian.Uint32(b[28:32]),
		Landscape:    binary.LittleEndian.Uint32(b[36:40])&1 != 0,
	}
}

func isDefaultA4PageDef(p *docir.PageDef) bool {
	if p == nil {
		return true
	}
	return p.Width == 59528 && p.Height == 84188 &&
		p.MarginLeft == 8504 && p.MarginRight == 8504 &&
		p.MarginTop == 5668 && p.MarginBottom == 4252 &&
		p.HeaderMargin == 4252 && p.FooterMargin == 4252 &&
		!p.Landscape
}

// DecodePictureBinDataID extracts the 1-based BinDataID from a SHAPE_COMPONENT_PICTURE record (spec 표 107).
func DecodePictureBinDataID(b []byte) (uint16, bool) {
	if len(b) < 73 {
		return 0, false
	}
	id := binary.LittleEndian.Uint16(b[71:73])
	if id == 0 {
		return 0, false
	}
	return id, true
}

// resolveBinData finds and optionally decompresses a BinData stream by entry.
func resolveBinData(binMap map[string][]byte, entry BinDataEntry, docCompressed bool) ([]byte, bool) {
	if len(binMap) == 0 {
		return nil, false
	}
	wantPrefix := fmt.Sprintf("BIN%04X.", entry.StorageID)
	var raw []byte
	for k, v := range binMap {
		if strings.EqualFold(k, wantPrefix+entry.Extension) || strings.HasPrefix(strings.ToUpper(k), wantPrefix) {
			raw = v
			break
		}
	}
	if len(raw) == 0 {
		return nil, false
	}
	compressed := entry.Compress == 1 || (entry.Compress == 0 && docCompressed)
	if compressed {
		dec, err := inflateLimited(raw, wantPrefix+entry.Extension, MaxEntryDecompressedBytes)
		if err == nil && len(dec) > 0 {
			return dec, true
		}
	}
	return raw, true
}

// ToCharStyle resolves a charShapeID into a docir.CharStyle.
func (ds DocStyles) ToCharStyle(charShapeID uint32) *docir.CharStyle {
	if uint64(charShapeID) >= uint64(len(ds.CharShapes)) {
		return nil
	}
	cs := ds.CharShapes[charShapeID]
	return &docir.CharStyle{
		Font:      ds.FaceName(0, cs.FaceID),
		SizePt:    cs.SizePt,
		Bold:      cs.Bold,
		Italic:    cs.Italic,
		Underline: cs.Underline,
		Color:     cs.Color,
	}
}

// ToParaStyle resolves a paraShapeID into a docir.ParaStyle.
func (ds DocStyles) ToParaStyle(paraShapeID uint16) *docir.ParaStyle {
	if int(paraShapeID) >= len(ds.ParaShapes) {
		return nil
	}
	ps := ds.ParaShapes[paraShapeID]
	return &docir.ParaStyle{
		Align:       ps.Align,
		LineSpacing: ps.LineSpacing,
		MarginLeft:  hwpStoredMargin(ps.Left),
		MarginRight: hwpStoredMargin(ps.Right),
		Indent:      hwpStoredMargin(ps.Indent),
		SpaceBefore: hwpStoredMargin(ps.Prev),
		SpaceAfter:  hwpStoredMargin(ps.Next),
	}
}

func hwpStoredMargin(v int32) int {
	if v&1 != 0 {
		return int(v>>1) * 5
	}
	return int(v >> 1)
}

// extractSectionMeta extracts PageDef, Header, Footer, and PageNum from section records.
func extractSectionMeta(secRecs []*Record, sec *docir.Section) {
	Walk(secRecs, func(r *Record) {
		switch r.Tag {
		case TagPageDef:
			if sec.PageDef == nil {
				if pd, ok := DecodePageDef(r.Data); ok && pd != nil {
					sec.PageDef = pd
				}
			}
		case TagCtrlHeader:
			if len(r.Data) < 4 {
				return
			}
			// CtrlID is stored in reverse byte order.
			id := string([]byte{r.Data[3], r.Data[2], r.Data[1], r.Data[0]})
			switch id {
			case "head":
				if sec.Header == "" {
					sec.Header = extractCtrlText(r)
				}
			case "foot":
				if sec.Footer == "" {
					sec.Footer = extractCtrlText(r)
				}
			case "pgnp":
				sec.PageNum = true
			}
		}
	})
}

func extractCtrlText(ctrl *Record) string {
	var parts []string
	Walk(ctrl.Children, func(r *Record) {
		if r.Tag == TagParaText {
			if txt, err := DecodeParaText(r.Data); err == nil {
				if t := strings.TrimSpace(docText(txt.Text)); t != "" {
					parts = append(parts, t)
				}
			}
		}
	})
	return strings.Join(parts, " ")
}

func extractSectionImages(secRecs []*Record, styles DocStyles, binMap map[string][]byte, docCompressed bool) []*docir.Image {
	var imgs []*docir.Image
	imgIdx := 0
	Walk(secRecs, func(r *Record) {
		if r.Tag != TagShapePicture {
			return
		}
		binID, ok := DecodePictureBinDataID(r.Data)
		if !ok {
			return
		}
		entry, ok := styles.BinDataByID(binID)
		if !ok {
			return
		}
		data, ok := resolveBinData(binMap, entry, docCompressed)
		if !ok {
			return
		}
		imgIdx++
		ext := entry.Extension
		if ext == "" {
			ext = "png"
		}
		imgs = append(imgs, &docir.Image{
			ID:     fmt.Sprintf("image%d", imgIdx),
			Format: ext,
			Data:   data,
		})
	})
	return imgs
}

// ExtractDirectImages extracts images anchored directly under rec (skipping
// nested table/list-header subtrees so cell images are not duplicated),
// preserving each image's original Width and Height from its gso CtrlHeader.
func ExtractDirectImages(rec *Record, styles DocStyles, binMap map[string][]byte, docCompressed bool) []*docir.Image {
	if rec == nil {
		return nil
	}
	var imgs []*docir.Image
	imgIdx := 0
	var collect func(rs []*Record, curW, curH uint32)
	collect = func(rs []*Record, curW, curH uint32) {
		for _, r := range rs {
			if r.Tag == TagTable || r.Tag == TagListHeader {
				continue
			}
			w, h := curW, curH
			if r.Tag == TagCtrlHeader && len(r.Data) >= 24 && string(r.Data[0:4]) == " osg" {
				w = binary.LittleEndian.Uint32(r.Data[16:20])
				h = binary.LittleEndian.Uint32(r.Data[20:24])
			}
			if r.Tag == TagShapePicture {
				if binID, ok := DecodePictureBinDataID(r.Data); ok {
					if entry, ok := styles.BinDataByID(binID); ok {
						if data, ok := resolveBinData(binMap, entry, docCompressed); ok {
							imgIdx++
							ext := entry.Extension
							if ext == "" {
								ext = "png"
							}
							imgs = append(imgs, &docir.Image{
								ID:     fmt.Sprintf("image%d", imgIdx),
								Format: ext,
								Width:  w,
								Height: h,
								Data:   data,
							})
						}
					}
				}
			}
			collect(r.Children, w, h)
		}
	}
	collect(rec.Children, 0, 0)
	return imgs
}
