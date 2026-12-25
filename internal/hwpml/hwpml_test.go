package hwpml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// paraTableHML mirrors the HWPML (.hml) layout narak's sample uses: <P>
// paragraphs under <SECTION>, each <P> holding <TEXT> whose <CHAR>s form the
// text and whose nested <TABLE> (with <CELL ColAddr/RowAddr>) holds cells.
// The body text before/between/after tables must survive in document order.
const paraTableHML = `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>` +
	`<HWPML Style="embed" SubVersion="10.0.0.0" Version="2.91"><HEAD><DOCSUMMARY></DOCSUMMARY></HEAD>` +
	`<BODY><SECTION Id="0">` +
	`<P ParaShape="16" Style="0"><TEXT CharShape="0"><CHAR>앞 문단</CHAR></TEXT></P>` +
	`<P ParaShape="16" Style="0"><TEXT CharShape="0">` +
	`<CHAR>목록 </CHAR><TABLE BorderFill="3" CellSpacing="0" ColCount="2" PageBreak="Cell" RowCount="1">` +
	`<ROW><CELL BorderFill="3" ColAddr="0" ColSpan="1" RowAddr="0" RowSpan="1" Width="100">` +
	`<CELLMARGIN/><PARALIST><P ParaShape="0" Style="0"><TEXT CharShape="0"><CHAR>1</CHAR></TEXT></P></PARALIST></CELL>` +
	`<CELL BorderFill="3" ColAddr="1" ColSpan="1" RowAddr="0" RowSpan="1" Width="100">` +
	`<PARALIST><P ParaShape="0" Style="0"><TEXT CharShape="0"><CHAR>2</CHAR></TEXT></P></PARALIST></CELL>` +
	`</ROW>` +
	`<ROW><CELL BorderFill="3" ColAddr="0" ColSpan="1" RowAddr="1" RowSpan="1" Width="100">` +
	`<PARALIST><P ParaShape="0" Style="0"><TEXT CharShape="0"><CHAR>3</CHAR></TEXT></P></PARALIST></CELL>` +
	`<CELL BorderFill="3" ColAddr="1" ColSpan="1" RowAddr="1" RowSpan="1" Width="100">` +
	`<PARALIST><P ParaShape="0" Style="0"><TEXT CharShape="0"><CHAR>4</CHAR></TEXT></P></PARALIST></CELL>` +
	`</ROW></TABLE><CHAR> 뒤 문단</CHAR>` +
	`</TEXT></P>` +
	`</SECTION></BODY></HWPML>`

func writeHML(t *testing.T, path, xml string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatalf("write hml: %v", err)
	}
}

func TestParseBlocks_ParaAndTableOrder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "doc.hml")
	writeHML(t, src, paraTableHML)

	blocks, err := ParseBlocks(src)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	// 앞 문단 → 목록(표 앞) → 표 → 뒤 문단 순서
	if len(blocks) != 4 {
		t.Fatalf("blocks = %d, want 4 (문단/표앞문단/표/문단): %+v", len(blocks), blocks)
	}
	if blocks[0].Paragraph != "앞 문단" {
		t.Errorf("blocks[0] = %q, want 앞 문단", blocks[0].Paragraph)
	}
	if blocks[1].Paragraph != "목록" {
		t.Errorf("blocks[1] = %q, want 목록", blocks[1].Paragraph)
	}
	if blocks[3].Paragraph != "뒤 문단" {
		t.Errorf("blocks[3] = %q, want 뒤 문단", blocks[3].Paragraph)
	}
	sh := blocks[2].Sheet
	if sh == nil {
		t.Fatalf("blocks[2] 는 표 블록이어야 함")
	}
	for _, want := range []string{"1", "2", "3", "4"} {
		if !sheetCellHas(*sh, want) {
			t.Errorf("표 셀 %q 누락", want)
		}
	}
	if !sheetHasCellAt(*sh, 0, 1, "2") {
		t.Errorf("셀 2 는 row=0 col=1 에 있어야 함")
	}
	if !sheetHasCellAt(*sh, 1, 0, "3") {
		t.Errorf("셀 3 은 row=1 col=0 에 있어야 함")
	}
	// 표 이름은 섹션#table1 형식
	if !strings.HasPrefix(sh.Name, "section0#table") {
		t.Errorf("표 이름 = %q, want section0#tableN", sh.Name)
	}
}

func sheetHasCellAt(sh model.Sheet, row, col int, text string) bool {
	if row < 0 || row >= len(sh.Rows) {
		return false
	}
	for _, c := range sh.Rows[row] {
		if c.Col == col && strings.TrimSpace(c.Text) == text {
			return true
		}
	}
	return false
}

func sheetCellHas(sh model.Sheet, want string) bool {
	for _, r := range sh.Rows {
		for _, c := range r {
			if strings.Contains(c.Text, want) {
				return true
			}
		}
	}
	return false
}

func TestParseBlocks_RichHWPML(t *testing.T) {
	richHML := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<HWPML><BODY><SECTION Id="0">` +
		`<P><TEXT><HEADER><PARALIST><P><TEXT><CHAR>상단 머리말</CHAR></TEXT></P></PARALIST></HEADER>` +
		`<CHAR>본문</CHAR><TAB/><CHAR>이어짐</CHAR>` +
		`<FOOTNOTE><PARALIST><P><TEXT><CHAR>각주 내용</CHAR></TEXT></P></PARALIST></FOOTNOTE>` +
		`<ENDNOTE><PARALIST><P><TEXT><CHAR>미주 내용</CHAR></TEXT></P></PARALIST></ENDNOTE>` +
		`<DRAWTEXT><PARALIST><P><TEXT><CHAR>글상자 문장</CHAR></TEXT></P></PARALIST></DRAWTEXT>` +
		`<PICTURE><IMAGE BinItem="1"/></PICTURE>` +
		`<TABLE ColCount="2" RowCount="2">` +
		`<ROW><CELL ColAddr="0" ColSpan="2" RowAddr="0" RowSpan="1"><PARALIST><P><TEXT><CHAR>헤더1</CHAR></TEXT></P><P><TEXT><CHAR>헤더2</CHAR></TEXT></P></PARALIST></CELL></ROW>` +
		`<ROW><CELL ColAddr="0" ColSpan="1" RowAddr="1" RowSpan="1"><PARALIST><P><TEXT><TABLE ColCount="1" RowCount="1"><ROW><CELL ColAddr="0" RowAddr="0"><PARALIST><P><TEXT><CHAR>중첩셀</CHAR></TEXT></P></PARALIST></CELL></ROW></TABLE></TEXT></P></PARALIST></CELL>` +
		`<CELL ColAddr="1" ColSpan="1" RowAddr="1" RowSpan="1"><PARALIST><P><TEXT><CHAR>우측셀</CHAR></TEXT></P></PARALIST></CELL></ROW>` +
		`</TABLE>` +
		`<FOOTER><PARALIST><P><TEXT><CHAR>하단 꼬리말</CHAR></TEXT></P></PARALIST></FOOTER></TEXT></P>` +
		`</SECTION></BODY></HWPML>`

	dir := t.TempDir()
	src := filepath.Join(dir, "rich.hml")
	writeHML(t, src, richHML)

	blocks, err := ParseBlocks(src)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	var gotHeader, gotFooter, gotFn, gotEn, gotBox, gotImg, gotTable bool
	for _, b := range blocks {
		switch b.Kind {
		case BlockHeader:
			if b.Paragraph == "상단 머리말" {
				gotHeader = true
			}
		case BlockFooter:
			if b.Paragraph == "하단 꼬리말" {
				gotFooter = true
			}
		case BlockFootnote:
			if b.NoteID == "1" && b.Paragraph == "각주 내용" {
				gotFn = true
			}
		case BlockEndnote:
			if b.NoteID == "e1" && b.Paragraph == "미주 내용" {
				gotEn = true
			}
		case BlockImage:
			if b.ImageAlt == "이미지 1" {
				gotImg = true
			}
		case BlockBody:
			if b.Paragraph == "글상자 문장" {
				gotBox = true
			}
			if b.Sheet != nil {
				gotTable = sheetCellHas(*b.Sheet, "헤더1\n헤더2") && sheetCellHas(*b.Sheet, "중첩셀") && sheetCellHas(*b.Sheet, "우측셀")
			}
		}
	}
	if !gotHeader || !gotFooter || !gotFn || !gotEn || !gotBox || !gotImg || !gotTable {
		t.Fatalf("missing rich HWPML blocks: header=%v footer=%v fn=%v en=%v box=%v img=%v table=%v\nblocks=%+v",
			gotHeader, gotFooter, gotFn, gotEn, gotBox, gotImg, gotTable, blocks)
	}
}
