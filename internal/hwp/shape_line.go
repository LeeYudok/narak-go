package hwp

import (
	"encoding/binary"
	"fmt"
	"math"
)

// LineShape represents a HWP line drawing object ("gso " with SHAPE_COMPONENT_LINE).
type LineShape struct {
	Placement    ObjectPlacement
	OutMargin    [4]uint16 // left, right, top, bottom
	OffsetX      int32
	OffsetY      int32
	GroupLevel   uint16
	OrgW, OrgH   uint32
	CurW, CurH   uint32
	FlipH, FlipV bool
	Angle        int16
	CenterX      int32
	CenterY      int32
	Trans        [6]float64
	Scale        [6]float64
	Rot          [6]float64
	LineColor    string // "#RRGGBB"
	LineWidth    int32  // HWPUNIT
	LineStyle    uint8
	LineAttr     uint32
	OutlineStyle uint8
	StartX       int32
	StartY       int32
	EndX         int32
	EndY         int32
	IsReverseHV  bool
}

func identityMatrix() [6]float64 {
	return [6]float64{1, 0, 0, 0, 1, 0}
}

func readAffineMatrix(b []byte) [6]float64 {
	var m [6]float64
	for i := range m {
		v := math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:]))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return identityMatrix()
		}
		m[i] = v
	}
	return m
}

func composeAffine(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[3],
		a[0]*b[1] + a[1]*b[4],
		a[0]*b[2] + a[1]*b[5] + a[2],
		a[3]*b[0] + a[4]*b[3],
		a[3]*b[1] + a[4]*b[4],
		a[3]*b[2] + a[4]*b[5] + a[5],
	}
}

type shapeCommon struct {
	OffsetX      int32
	OffsetY      int32
	GroupLevel   uint16
	OrgW, OrgH   uint32
	CurW, CurH   uint32
	FlipH, FlipV bool
	Angle        int16
	CenterX      int32
	CenterY      int32
	Trans        [6]float64
	Scale        [6]float64
	Rot          [6]float64
}

func decodeObjectPlacement(data []byte) (ObjectPlacement, [4]uint16, bool) {
	if len(data) < 36 {
		return ObjectPlacement{}, [4]uint16{}, false
	}
	pl := ObjectPlacement{
		Present:    true,
		Attrs:      binary.LittleEndian.Uint32(data[4:]),
		VertOffset: int32(binary.LittleEndian.Uint32(data[8:])),
		HorzOffset: int32(binary.LittleEndian.Uint32(data[12:])),
		Width:      binary.LittleEndian.Uint32(data[16:]),
		Height:     binary.LittleEndian.Uint32(data[20:]),
		ZOrder:     int32(binary.LittleEndian.Uint32(data[24:])),
	}
	var outMargin [4]uint16
	for i := range outMargin {
		outMargin[i] = binary.LittleEndian.Uint16(data[28+2*i:])
	}
	return pl, outMargin, true
}

func decodeShapeCommon(d []byte) (shapeCommon, []byte) {
	sc := shapeCommon{
		Trans: identityMatrix(),
		Scale: identityMatrix(),
		Rot:   identityMatrix(),
	}
	idOff := 4
	if len(d) >= 8 && d[0] == d[4] && d[1] == d[5] && d[2] == d[6] && d[3] == d[7] {
		idOff = 8
	}
	if len(d) < idOff+42 {
		return sc, nil
	}
	a := d[idOff:]
	sc.OffsetX = int32(binary.LittleEndian.Uint32(a[0:]))
	sc.OffsetY = int32(binary.LittleEndian.Uint32(a[4:]))
	sc.GroupLevel = binary.LittleEndian.Uint16(a[8:])
	sc.OrgW = binary.LittleEndian.Uint32(a[12:])
	sc.OrgH = binary.LittleEndian.Uint32(a[16:])
	sc.CurW = binary.LittleEndian.Uint32(a[20:])
	sc.CurH = binary.LittleEndian.Uint32(a[24:])
	flip := binary.LittleEndian.Uint32(a[28:])
	sc.FlipH = flip&1 != 0
	sc.FlipV = flip&2 != 0
	sc.Angle = int16(binary.LittleEndian.Uint16(a[32:]))
	sc.CenterX = int32(binary.LittleEndian.Uint32(a[34:]))
	sc.CenterY = int32(binary.LittleEndian.Uint32(a[38:]))

	pos := idOff + 42
	if pos+2 > len(d) {
		return sc, nil
	}
	cnt := int(binary.LittleEndian.Uint16(d[pos:]))
	pos += 2
	if pos+48 <= len(d) {
		sc.Trans = readAffineMatrix(d[pos:])
		pos += 48
	}
	for i := 0; i < cnt && pos+96 <= len(d); i++ {
		sMat := readAffineMatrix(d[pos:])
		rMat := readAffineMatrix(d[pos+48:])
		if i == 0 {
			sc.Scale, sc.Rot = sMat, rMat
		} else {
			sc.Scale = composeAffine(sc.Scale, sMat)
			sc.Rot = composeAffine(sc.Rot, rMat)
		}
		pos += 96
	}
	if pos < len(d) {
		return sc, d[pos:]
	}
	return sc, nil
}

// DecodeLineShape decodes an ungrouped HWP line drawing control ("gso " +
// SHAPE_COMPONENT + SHAPE_COMPONENT_LINE, spec 표 69·표 82·표 92).
func DecodeLineShape(r *Record) (LineShape, bool) {
	if len(r.Data) < 36 || CtrlID(r.Data) != "gso " {
		return LineShape{}, false
	}
	shape := r.Find(TagShapeComponent)
	if shape == nil {
		return LineShape{}, false
	}
	lineRec := shape.Find(TagShapeLine)
	if lineRec == nil || len(lineRec.Data) < 16 {
		return LineShape{}, false
	}

	pl, outMargin, ok := decodeObjectPlacement(r.Data)
	if !ok {
		return LineShape{}, false
	}
	common, tail := decodeShapeCommon(shape.Data)
	ls := LineShape{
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
		LineColor:  "#000000",
		LineWidth:  33,
		LineStyle:  1,
		StartX:     int32(binary.LittleEndian.Uint32(lineRec.Data[0:])),
		StartY:     int32(binary.LittleEndian.Uint32(lineRec.Data[4:])),
		EndX:       int32(binary.LittleEndian.Uint32(lineRec.Data[8:])),
		EndY:       int32(binary.LittleEndian.Uint32(lineRec.Data[12:])),
	}
	if len(lineRec.Data) >= 18 {
		ls.IsReverseHV = int16(binary.LittleEndian.Uint16(lineRec.Data[16:])) != 0
	}
	if len(tail) >= 13 {
		cr := binary.LittleEndian.Uint32(tail[0:])
		ls.LineColor = fmt.Sprintf("#%02X%02X%02X", cr&0xFF, (cr>>8)&0xFF, (cr>>16)&0xFF)
		ls.LineWidth = int32(binary.LittleEndian.Uint32(tail[4:]))
		ls.LineAttr = binary.LittleEndian.Uint32(tail[8:])
		ls.LineStyle = uint8(ls.LineAttr & 0x3F)
		ls.OutlineStyle = tail[12]
	}
	return ls, true
}
