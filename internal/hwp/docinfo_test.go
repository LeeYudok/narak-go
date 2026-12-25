package hwp

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"narak/internal/docir"
)

func TestDecodeFaceName(t *testing.T) {
	u := utf16.Encode([]rune("함초롬바탕"))
	b := make([]byte, 3+2*len(u))
	binary.LittleEndian.PutUint16(b[1:3], uint16(len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[3+2*i:], c)
	}
	got, ok := DecodeFaceName(b)
	if !ok || got != "함초롬바탕" {
		t.Fatalf("DecodeFaceName = (%q, %v), want (함초롬바탕, true)", got, ok)
	}
}

func TestDecodeCharShape(t *testing.T) {
	b := make([]byte, 72)
	binary.LittleEndian.PutUint16(b[0:2], 0)
	binary.LittleEndian.PutUint32(b[42:46], 1600) // 16.0pt
	// Italic(bit0) + Bold(bit1) + Underline(bits 2..3 = 1)
	binary.LittleEndian.PutUint32(b[46:50], (1<<0)|(1<<1)|(1<<2))
	// COLORREF BGR: #1F4E79 -> R=0x1F, G=0x4E, B=0x79 -> 0x00794E1F
	binary.LittleEndian.PutUint32(b[52:56], 0x00794E1F)

	cs, ok := DecodeCharShape(b)
	if !ok {
		t.Fatal("DecodeCharShape failed")
	}
	if cs.SizePt != 16.0 || !cs.Bold || !cs.Italic || !cs.Underline || cs.Color != "#1F4E79" {
		t.Fatalf("unexpected CharShape: %+v", cs)
	}
}

func TestDecodeParaShape(t *testing.T) {
	b := make([]byte, 54)
	// align = 3 (center) at bits 2..4 -> 3 << 2 = 12
	binary.LittleEndian.PutUint32(b[0:4], 3<<2)
	binary.LittleEndian.PutUint32(b[24:28], 180)

	ps, ok := DecodeParaShape(b)
	if !ok {
		t.Fatal("DecodeParaShape failed")
	}
	if ps.Align != "center" || ps.LineSpacing != 180 {
		t.Fatalf("unexpected ParaShape: %+v", ps)
	}
}

func TestDecodeBorderFill(t *testing.T) {
	b := make([]byte, 44)
	b[2], b[3], b[4], b[5] = 1, 1, 1, 1 // solid borders
	binary.LittleEndian.PutUint32(b[32:36], 1)
	// #D9E2F3 -> R=0xD9, G=0xE2, B=0xF3 -> BGR 0x00F3E2D9
	binary.LittleEndian.PutUint32(b[36:40], 0x00F3E2D9)

	bf, ok := DecodeBorderFill(b)
	if !ok || !bf.HasBorder || bf.BgColor != "#D9E2F3" {
		t.Fatalf("unexpected BorderFill: %+v (ok=%v)", bf, ok)
	}
}

func TestDecodePageDef(t *testing.T) {
	b := make([]byte, 40)
	binary.LittleEndian.PutUint32(b[0:4], 84188)  // width
	binary.LittleEndian.PutUint32(b[4:8], 59528)  // height
	binary.LittleEndian.PutUint32(b[8:12], 5668)  // left
	binary.LittleEndian.PutUint32(b[12:16], 5668) // right
	binary.LittleEndian.PutUint32(b[16:20], 4252) // top
	binary.LittleEndian.PutUint32(b[20:24], 4252) // bottom
	binary.LittleEndian.PutUint32(b[24:28], 2834) // header
	binary.LittleEndian.PutUint32(b[28:32], 2834) // footer
	binary.LittleEndian.PutUint32(b[36:40], 1)    // landscape

	pd, ok := DecodePageDef(b)
	if !ok || pd == nil {
		t.Fatalf("expected non-nil PageDef, ok=%v", ok)
	}
	if !pd.Landscape || pd.Width != 84188 || pd.MarginLeft != 5668 || pd.HeaderMargin != 2834 {
		t.Fatalf("unexpected PageDef: %+v", pd)
	}
}

func TestDecodeBinDataAndPicture(t *testing.T) {
	ext := utf16.Encode([]rune("png"))
	b := make([]byte, 6+len(ext)*2)
	binary.LittleEndian.PutUint16(b[0:2], 0x0021) // EMBEDDING (1) + uncompressed (2<<4)
	binary.LittleEndian.PutUint16(b[2:4], 1)      // storageID = 1
	binary.LittleEndian.PutUint16(b[4:6], uint16(len(ext)))
	for i, u := range ext {
		binary.LittleEndian.PutUint16(b[6+2*i:], u)
	}
	bd, ok := DecodeBinData(b)
	if !ok || bd.StorageID != 1 || bd.Extension != "png" || bd.Compress != 2 {
		t.Fatalf("unexpected BinData: %+v (ok=%v)", bd, ok)
	}

	pic := make([]byte, 75)
	binary.LittleEndian.PutUint16(pic[71:73], 1)
	id, ok := DecodePictureBinDataID(pic)
	if !ok || id != 1 {
		t.Fatalf("DecodePictureBinDataID: got %d (ok=%v)", id, ok)
	}

	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	got, ok := resolveBinData(map[string][]byte{"BIN0001.PNG": pngBytes}, bd, false)
	if !ok || !bytes.Equal(got, pngBytes) {
		t.Fatalf("resolveBinData failed: ok=%v len=%d", ok, len(got))
	}
}

func TestExtractSectionMetaHeaderFooterPageNum(t *testing.T) {
	mkParaText := func(s string) *Record {
		u := utf16.Encode([]rune(s))
		b := make([]byte, len(u)*2)
		for i, c := range u {
			binary.LittleEndian.PutUint16(b[i*2:], c)
		}
		return &Record{Tag: TagParaText, Data: b}
	}
	recs := []*Record{
		{Tag: TagCtrlHeader, Data: []byte{'d', 'a', 'e', 'h'}, Children: []*Record{mkParaText("기관 머리글")}},
		{Tag: TagCtrlHeader, Data: []byte{'t', 'o', 'o', 'f'}, Children: []*Record{mkParaText("기밀 바닥글")}},
		{Tag: TagCtrlHeader, Data: []byte{'p', 'n', 'g', 'p'}},
	}
	var sec docir.Section
	extractSectionMeta(recs, &sec)
	if sec.Header != "기관 머리글" || sec.Footer != "기밀 바닥글" || !sec.PageNum {
		t.Fatalf("unexpected section meta: header=%q footer=%q pageNum=%v", sec.Header, sec.Footer, sec.PageNum)
	}
}
