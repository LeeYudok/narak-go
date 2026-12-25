package hwp

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func buildTestPictureRecord(attrs uint32, vertOff, horzOff int32, w, h uint32, zOrder int32, outMargin [4]uint16,
	orgW, orgH, curW, curH uint32, flip uint32, angle int16, clip [4]int32, inMargin [4]uint16,
	bright, contrast int8, effect uint8, binID uint16, dimW, dimH uint32) *Record {
	ctrl := make([]byte, 36)
	copy(ctrl[0:4], " osg")
	binary.LittleEndian.PutUint32(ctrl[4:8], attrs)
	binary.LittleEndian.PutUint32(ctrl[8:12], uint32(vertOff))
	binary.LittleEndian.PutUint32(ctrl[12:16], uint32(horzOff))
	binary.LittleEndian.PutUint32(ctrl[16:20], w)
	binary.LittleEndian.PutUint32(ctrl[20:24], h)
	binary.LittleEndian.PutUint32(ctrl[24:28], uint32(zOrder))
	for i, m := range outMargin {
		binary.LittleEndian.PutUint16(ctrl[28+2*i:], m)
	}

	sc := make([]byte, 196)
	copy(sc[0:4], "$pic")
	copy(sc[4:8], "$pic")
	binary.LittleEndian.PutUint32(sc[20:24], orgW)
	binary.LittleEndian.PutUint32(sc[24:28], orgH)
	binary.LittleEndian.PutUint32(sc[28:32], curW)
	binary.LittleEndian.PutUint32(sc[32:36], curH)
	binary.LittleEndian.PutUint32(sc[36:40], flip)
	binary.LittleEndian.PutUint16(sc[40:42], uint16(angle))
	binary.LittleEndian.PutUint16(sc[50:52], 1)
	for k := range 3 {
		putIdentityMatrix(sc[52+48*k : 100+48*k])
	}

	pic := make([]byte, 90)
	binary.LittleEndian.PutUint32(pic[44:48], uint32(clip[0]))
	binary.LittleEndian.PutUint32(pic[48:52], uint32(clip[1]))
	binary.LittleEndian.PutUint32(pic[52:56], uint32(clip[2]))
	binary.LittleEndian.PutUint32(pic[56:60], uint32(clip[3]))
	for i, m := range inMargin {
		binary.LittleEndian.PutUint16(pic[60+2*i:], m)
	}
	pic[68] = byte(bright)
	pic[69] = byte(contrast)
	pic[70] = effect
	binary.LittleEndian.PutUint16(pic[71:73], binID)
	binary.LittleEndian.PutUint32(pic[82:86], dimW)
	binary.LittleEndian.PutUint32(pic[86:90], dimH)

	return &Record{
		Tag:  TagCtrlHeader,
		Data: ctrl,
		Children: []*Record{{
			Tag:      TagShapeComponent,
			Data:     sc,
			Children: []*Record{{Tag: TagShapePicture, Data: pic}},
		}},
	}
}

func TestDecodePicture(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13}
	styles := DocStyles{
		BinData: []BinDataEntry{{StorageID: 1, Extension: "png", Compress: 2}},
	}
	binMap := map[string][]byte{"BIN0001.png": pngBytes}

	// Floating picture (treatAsChar=0, textWrap=SQUARE (0<<21), vertRel=PAGE (1<<3), horzRel=COLUMN (2<<8))
	attrs := uint32((1 << 3) | (2 << 8) | (1 << 13))
	rec := buildTestPictureRecord(
		attrs, 1200, 3400, 15000, 10000, 5, [4]uint16{100, 200, 300, 400},
		20000, 16000, 15000, 10000, 1, 90, [4]int32{10, 20, 18000, 14000},
		[4]uint16{11, 22, 33, 44}, 5, -3, 1, 1, 20000, 16000,
	)

	pic, ok := DecodePicture(rec, styles, binMap, false)
	if !ok {
		t.Fatalf("DecodePicture returned false")
	}
	if pic.Image == nil || !bytes.Equal(pic.Image.Data, pngBytes) || pic.Image.Format != "png" {
		t.Fatalf("unexpected image: %+v", pic.Image)
	}
	if !pic.Placement.Present || pic.Placement.Attrs != attrs || pic.Placement.VertOffset != 1200 || pic.Placement.HorzOffset != 3400 || pic.Placement.ZOrder != 5 {
		t.Fatalf("unexpected placement: %+v", pic.Placement)
	}
	if pic.OutMargin != [4]uint16{100, 200, 300, 400} || pic.InMargin != [4]uint16{11, 22, 33, 44} {
		t.Fatalf("unexpected margins: out=%v in=%v", pic.OutMargin, pic.InMargin)
	}
	if !pic.FlipH || pic.FlipV || pic.Angle != 90 {
		t.Fatalf("unexpected transform: flipH=%v flipV=%v angle=%d", pic.FlipH, pic.FlipV, pic.Angle)
	}
	if pic.ClipLeft != 10 || pic.ClipTop != 20 || pic.ClipRight != 18000 || pic.ClipBottom != 14000 {
		t.Fatalf("unexpected clip: %d,%d,%d,%d", pic.ClipLeft, pic.ClipTop, pic.ClipRight, pic.ClipBottom)
	}
	if pic.Bright != 5 || pic.Contrast != -3 || pic.Effect != 1 || pic.DimW != 20000 || pic.DimH != 16000 {
		t.Fatalf("unexpected picture attrs: bright=%d contrast=%d effect=%d dim=%dx%d", pic.Bright, pic.Contrast, pic.Effect, pic.DimW, pic.DimH)
	}

	// Missing BinData returns false.
	if _, ok := DecodePicture(rec, DocStyles{}, nil, false); ok {
		t.Fatalf("expected false when BinData is missing")
	}

	// Zero clip and center fallbacks.
	zeroRec := buildTestPictureRecord(
		1, 0, 0, 8000, 6000, 0, [4]uint16{},
		0, 0, 0, 0, 0, 0, [4]int32{},
		[4]uint16{}, 0, 0, 0, 1, 0, 0,
	)
	zpic, ok := DecodePicture(zeroRec, styles, binMap, false)
	if !ok {
		t.Fatalf("DecodePicture zero fallback returned false")
	}
	if zpic.OrgW != 8000 || zpic.OrgH != 6000 || zpic.ClipRight != 8000 || zpic.ClipBottom != 6000 || zpic.CenterX != 4000 || zpic.CenterY != 3000 {
		t.Fatalf("unexpected zero fallbacks: %+v", zpic)
	}
}
