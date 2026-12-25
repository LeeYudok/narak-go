package hwp

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func testParagraph(text string) *Record {
	u := utf16.Encode([]rune(text))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	hdr := make([]byte, 22)
	binary.LittleEndian.PutUint32(hdr, uint32(len(u)))
	return &Record{Tag: TagParaHeader, Data: hdr, Children: []*Record{{Tag: TagParaText, Data: b}}}
}

// captionedTable builds a 1x1 tbl control whose caption list precedes the
// TABLE record, as 한글 2018+ writes it: a 30-byte LIST_HEADER (8-byte list
// header + 22-byte caption attributes) that is too short to be a cell.
func captionedTable(dir CaptionDir, caption, cell string) *Record {
	capHdr := make([]byte, 30)
	binary.LittleEndian.PutUint16(capHdr, 1)
	binary.LittleEndian.PutUint32(capHdr[8:], uint32(dir))
	tbl := make([]byte, 10)
	binary.LittleEndian.PutUint16(tbl[4:], 1)
	binary.LittleEndian.PutUint16(tbl[6:], 1)
	cellHdr := make([]byte, cellSize)
	binary.LittleEndian.PutUint16(cellHdr, 1)
	binary.LittleEndian.PutUint16(cellHdr[12:], 1)
	binary.LittleEndian.PutUint16(cellHdr[14:], 1)
	return &Record{Tag: TagCtrlHeader, Data: []byte{' ', 'l', 'b', 't'}, Children: []*Record{
		{Tag: TagListHeader, Data: capHdr},
		testParagraph(caption),
		{Tag: TagTable, Data: tbl},
		{Tag: TagListHeader, Data: cellHdr},
		testParagraph(cell),
	}}
}

// TestPAE_HWP_TableCaption_Spec pins the caption list of a table: 16 of 300
// real .hwp files failed with "cell LIST_HEADER is 30 bytes" because the
// caption's LIST_HEADER was decoded as a cell. The caption text must survive
// on the side its direction bits name, and must not become a cell.
func TestPAE_HWP_TableCaption_Spec(t *testing.T) {
	anchor := testParagraph("본문")
	anchor.Children = append(anchor.Children,
		captionedTable(CaptionTop, "표 1. 위 캡션", "셀 A"),
		captionedTable(CaptionBottom, "표 2. 아래 캡션", "셀 B"))
	paras, err := Paragraphs([]*Record{anchor})
	if err != nil {
		t.Fatalf("Paragraphs: %v", err)
	}
	tabs := paras[0].Tables
	if len(tabs) != 2 {
		t.Fatalf("tables = %d, want 2", len(tabs))
	}
	for i, tab := range tabs {
		if len(tab.Cells) != 1 || len(tab.Caption.Paragraphs) != 1 {
			t.Fatalf("table %d: cells=%d caption paras=%d, want 1 and 1", i, len(tab.Cells), len(tab.Caption.Paragraphs))
		}
	}
	if !tabs[0].Caption.Before() || tabs[1].Caption.Before() {
		t.Fatalf("caption sides = %v, %v; want top then bottom", tabs[0].Caption.Dir, tabs[1].Caption.Dir)
	}

	var md bytes.Buffer
	if err := Render(&md, &Document{Sections: [][]*Record{{anchor}}}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := md.String()
	order := []string{"표 1. 위 캡션", "셀 A", "셀 B", "표 2. 아래 캡션"}
	pos := 0
	for _, want := range order {
		i := strings.Index(out[pos:], want)
		if i < 0 {
			t.Fatalf("%q missing or out of order in:\n%s", want, out)
		}
		pos += i + len(want)
	}
}
