package hwp

import (
	"bytes"
	"encoding/binary"
	"math"

	"narak/internal/docir"
)

// hwpUnitsPerPixel converts 96-dpi pixels into HWPUNIT (1/7200 inch).
const hwpUnitsPerPixel = 75

// defaultPictureSize is used when an image's pixel size cannot be read
// (50 mm square).
const defaultPictureSize = 14173

// pictureSize returns the picture's display size in HWPUNIT: the IR size when
// set, otherwise the 96-dpi pixel size scaled down to fit maxWidth, and its
// original size (pixels at 96 dpi) for the SHAPE_COMPONENT_PICTURE record.
func pictureSize(img *docir.Image, maxWidth uint32) (w, h, origW, origH uint32) {
	pw, ph, ok := imagePixelSize(img.Data)
	if ok {
		origW, origH = pw*hwpUnitsPerPixel, ph*hwpUnitsPerPixel
	} else {
		origW, origH = defaultPictureSize, defaultPictureSize
	}
	if img.Width > 0 && img.Height > 0 {
		return img.Width, img.Height, origW, origH
	}
	w, h = origW, origH
	if maxWidth > 0 && w > maxWidth {
		h = uint32(math.Round(float64(h) * float64(maxWidth) / float64(w)))
		w = maxWidth
		if h == 0 {
			h = 1
		}
	}
	return w, h, origW, origH
}

// imagePixelSize reads the pixel dimensions of a PNG, GIF, BMP or JPEG.
func imagePixelSize(b []byte) (w, h uint32, ok bool) {
	switch {
	case len(b) >= 24 && bytes.Equal(b[0:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		w, h = binary.BigEndian.Uint32(b[16:20]), binary.BigEndian.Uint32(b[20:24])
	case len(b) >= 10 && (bytes.Equal(b[0:6], []byte("GIF87a")) || bytes.Equal(b[0:6], []byte("GIF89a"))):
		w, h = uint32(binary.LittleEndian.Uint16(b[6:8])), uint32(binary.LittleEndian.Uint16(b[8:10]))
	case len(b) >= 26 && b[0] == 'B' && b[1] == 'M':
		bw := int32(binary.LittleEndian.Uint32(b[18:22]))
		bh := int32(binary.LittleEndian.Uint32(b[22:26]))
		if bh < 0 {
			bh = -bh
		}
		if bw > 0 {
			w, h = uint32(bw), uint32(bh)
		}
	case len(b) >= 4 && b[0] == 0xFF && b[1] == 0xD8:
		w, h = jpegPixelSize(b)
	}
	if w == 0 || h == 0 || w > 1<<20 || h > 1<<20 {
		return 0, 0, false
	}
	return w, h, true
}

// jpegPixelSize walks the JPEG markers up to the first start-of-frame.
func jpegPixelSize(b []byte) (w, h uint32) {
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return 0, 0
		}
		m := b[i+1]
		if m == 0xFF {
			i++
			continue
		}
		if m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7) {
			i += 2
			continue
		}
		n := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if n < 2 {
			return 0, 0
		}
		sof := m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC
		if sof && i+9 <= len(b) {
			return uint32(binary.BigEndian.Uint16(b[i+7 : i+9])), uint32(binary.BigEndian.Uint16(b[i+5 : i+7]))
		}
		i += 2 + n
	}
	return 0, 0
}

// pictureRecords writes the 그림 control of a paragraph at level: the
// CTRL_HEADER "gso " with the common object properties (spec 표 69), the
// SHAPE_COMPONENT "$pic" (표 82) and the SHAPE_COMPONENT_PICTURE (표 107).
// The picture is placed like a character (글자처럼 취급) so it flows with the
// text in block order.
func pictureRecords(level uint16, binID uint16, w, h, origW, origH, seq uint32) []byte {
	var out bytes.Buffer

	ch := make([]byte, 46)
	copy(ch[0:4], []byte{' ', 'o', 's', 'g'})
	// Treat as character, vertical relative to paragraph, horizontal to
	// column, absolute width and height, top-and-bottom wrap, number
	// category 그림 — the attributes 한글 writes for an inline picture.
	binary.LittleEndian.PutUint32(ch[4:8], 0x042a2211)
	binary.LittleEndian.PutUint32(ch[16:20], w)
	binary.LittleEndian.PutUint32(ch[20:24], h)
	binary.LittleEndian.PutUint32(ch[24:28], seq) // z-order
	binary.LittleEndian.PutUint32(ch[36:40], 0x50000000+seq)
	out.Write(EncodeRecord(TagCtrlHeader, level, ch))

	sc := make([]byte, 196)
	copy(sc[0:4], []byte{'$', 'p', 'i', 'c'})
	copy(sc[4:8], []byte{'$', 'p', 'i', 'c'})
	binary.LittleEndian.PutUint16(sc[18:20], 1) // local file version
	binary.LittleEndian.PutUint32(sc[20:24], w) // initial size
	binary.LittleEndian.PutUint32(sc[24:28], h)
	binary.LittleEndian.PutUint32(sc[28:32], w) // current size
	binary.LittleEndian.PutUint32(sc[32:36], h)
	binary.LittleEndian.PutUint32(sc[36:40], 0x24000000) // flags 한글 sets on pictures; no flip
	binary.LittleEndian.PutUint32(sc[42:46], w/2)        // rotation centre
	binary.LittleEndian.PutUint32(sc[46:50], h/2)
	binary.LittleEndian.PutUint16(sc[50:52], 1) // one scale/rotation matrix pair
	for k := range 3 {
		// Translation, scale and rotation matrices, all identity.
		putIdentityMatrix(sc[52+48*k : 100+48*k])
	}
	out.Write(EncodeRecord(TagShapeComponent, level+1, sc))

	pic := make([]byte, 90)
	// Border colour, width and attributes stay zero (no border). The image
	// rectangle's four corners follow.
	corners := [8]uint32{0, 0, w, 0, w, h, 0, h}
	for k, v := range corners {
		binary.LittleEndian.PutUint32(pic[12+4*k:], v)
	}
	// The crop rectangle is in original-image units; uncropped spans it all.
	binary.LittleEndian.PutUint32(pic[52:56], origW)
	binary.LittleEndian.PutUint32(pic[56:60], origH)
	// Inner margins, brightness, contrast and effect stay zero.
	binary.LittleEndian.PutUint16(pic[71:73], binID)
	binary.LittleEndian.PutUint32(pic[74:78], 0x50000000+seq) // instance ID
	binary.LittleEndian.PutUint32(pic[82:86], origW)
	binary.LittleEndian.PutUint32(pic[86:90], origH)
	out.Write(EncodeRecord(TagShapePicture, level+2, pic))

	return out.Bytes()
}

// putIdentityMatrix writes the 2x3 affine identity as six little-endian
// doubles (a, b, c, d, e, f) = (1, 0, 0, 0, 1, 0).
func putIdentityMatrix(d []byte) {
	one := math.Float64bits(1)
	binary.LittleEndian.PutUint64(d[0:8], one)
	binary.LittleEndian.PutUint64(d[32:40], one)
}

// Picture represents a decoded HWP picture drawing object ("gso " +
// SHAPE_COMPONENT + SHAPE_COMPONENT_PICTURE, spec 표 69·표 82·표 107).
type Picture struct {
	Image      *docir.Image
	Placement  ObjectPlacement
	OutMargin  [4]uint16 // left, right, top, bottom
	OffsetX    int32
	OffsetY    int32
	GroupLevel uint16
	OrgW, OrgH uint32
	CurW, CurH uint32
	FlipH      bool
	FlipV      bool
	Angle      int16
	CenterX    int32
	CenterY    int32
	Trans      [6]float64
	Scale      [6]float64
	Rot        [6]float64
	ClipLeft   int32
	ClipTop    int32
	ClipRight  int32
	ClipBottom int32
	InMargin   [4]uint16 // left, right, top, bottom
	Bright     int8
	Contrast   int8
	Effect     uint8 // 0=REAL_PIC, 1=GRAY_SCALE, 2=BLACK_WHITE
	DimW, DimH uint32
}

// DecodePicture decodes an ungrouped HWP picture control ("gso " +
// SHAPE_COMPONENT + SHAPE_COMPONENT_PICTURE) with its placement, transform,
// crop, margins, and resolved binary image data.
func DecodePicture(r *Record, styles DocStyles, binMap map[string][]byte, docCompressed bool) (Picture, bool) {
	if r == nil || r.Tag != TagCtrlHeader || len(r.Data) < 36 || CtrlID(r.Data) != "gso " {
		return Picture{}, false
	}
	shape := r.Find(TagShapeComponent)
	if shape == nil {
		return Picture{}, false
	}
	picRec := shape.Find(TagShapePicture)
	if picRec == nil {
		return Picture{}, false
	}
	binID, ok := DecodePictureBinDataID(picRec.Data)
	if !ok {
		return Picture{}, false
	}
	entry, ok := styles.BinDataByID(binID)
	if !ok {
		return Picture{}, false
	}
	data, ok := resolveBinData(binMap, entry, docCompressed)
	if !ok || len(data) == 0 {
		return Picture{}, false
	}

	pl, outMargin, ok := decodeObjectPlacement(r.Data)
	if !ok {
		return Picture{}, false
	}
	common, _ := decodeShapeCommon(shape.Data)
	pic := Picture{
		Placement:  pl,
		OutMargin:  outMargin,
		OffsetX:    common.OffsetX,
		OffsetY:    common.OffsetY,
		GroupLevel: common.GroupLevel,
		OrgW:       common.OrgW,
		OrgH:       common.OrgH,
		CurW:       common.CurW,
		CurH:       common.CurH,
		FlipH:      common.FlipH,
		FlipV:      common.FlipV,
		Angle:      common.Angle,
		CenterX:    common.CenterX,
		CenterY:    common.CenterY,
		Trans:      common.Trans,
		Scale:      common.Scale,
		Rot:        common.Rot,
	}

	d := picRec.Data
	if len(d) >= 60 {
		pic.ClipLeft = int32(binary.LittleEndian.Uint32(d[44:48]))
		pic.ClipTop = int32(binary.LittleEndian.Uint32(d[48:52]))
		pic.ClipRight = int32(binary.LittleEndian.Uint32(d[52:56]))
		pic.ClipBottom = int32(binary.LittleEndian.Uint32(d[56:60]))
	}
	if len(d) >= 68 {
		for i := range pic.InMargin {
			pic.InMargin[i] = binary.LittleEndian.Uint16(d[60+2*i:])
		}
	}
	if len(d) >= 71 {
		pic.Bright = int8(d[68])
		pic.Contrast = int8(d[69])
		pic.Effect = d[70]
	}
	if len(d) >= 90 && binary.LittleEndian.Uint32(d[78:82]) == 0 {
		pic.DimW = binary.LittleEndian.Uint32(d[82:86])
		pic.DimH = binary.LittleEndian.Uint32(d[86:90])
	}

	w, h := pic.Placement.Width, pic.Placement.Height
	if w == 0 {
		w = pic.CurW
	}
	if w == 0 {
		w = pic.OrgW
	}
	if w == 0 {
		w = defaultPictureSize
	}
	if h == 0 {
		h = pic.CurH
	}
	if h == 0 {
		h = pic.OrgH
	}
	if h == 0 {
		h = 4000
	}
	if pic.OrgW == 0 {
		pic.OrgW = w
	}
	if pic.OrgH == 0 {
		pic.OrgH = h
	}
	if pic.DimW == 0 {
		pic.DimW = pic.OrgW
	}
	if pic.DimH == 0 {
		pic.DimH = pic.OrgH
	}
	if pic.ClipLeft == 0 && pic.ClipRight == 0 && pic.ClipTop == 0 && pic.ClipBottom == 0 {
		pic.ClipRight = int32(pic.DimW)
		pic.ClipBottom = int32(pic.DimH)
	}
	if pic.CenterX == 0 && pic.CenterY == 0 && pic.Angle == 0 {
		pic.CenterX = int32(pic.OrgW / 2)
		pic.CenterY = int32(pic.OrgH / 2)
	}

	ext := entry.Extension
	if ext == "" {
		ext = "png"
	}
	pic.Image = &docir.Image{
		Format: ext,
		Width:  w,
		Height: h,
		Data:   data,
	}
	return pic, true
}
