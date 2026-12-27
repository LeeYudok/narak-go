package hwpx

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// paraTableSection mirrors the OWPML layout hancom actually emits: body
// paragraphs are <hp:p> under the section, and a table lives *inside* a body
// paragraph's <hp:run><hp:ctrl> subtree, not as a sibling of <hp:p>. The
// leading paragraph, the paragraph wrapping the table, and the trailing
// paragraph must survive in document order.
const paraTableSection = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>` +
	`<hs:sec xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph" xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section">` +
	`<hp:p id="1" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>제목 문단</hp:t></hp:run></hp:p>` +
	`<hp:p id="2" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0">` +
	`<hp:ctrl><hp:tbl>` +
	`<hp:tr><hp:tc><hp:subList><hp:p><hp:run><hp:t>1</hp:t></hp:run></hp:p></hp:subList>` +
	`<hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc>` +
	`<hp:tc><hp:subList><hp:p><hp:run><hp:t>2</hp:t></hp:run></hp:p></hp:subList>` +
	`<hp:cellAddr colAddr="1" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc></hp:tr>` +
	`<hp:tr><hp:tc><hp:subList><hp:p><hp:run><hp:t>3</hp:t></hp:run></hp:p></hp:subList>` +
	`<hp:cellAddr colAddr="0" rowAddr="1"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc>` +
	`<hp:tc><hp:subList><hp:p><hp:run><hp:t>4</hp:t></hp:run></hp:p></hp:subList>` +
	`<hp:cellAddr colAddr="1" rowAddr="1"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc></hp:tr>` +
	`</hp:tbl></hp:ctrl><hp:t/></hp:run></hp:p>` +
	`<hp:p id="3" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>끝 문단</hp:t></hp:run></hp:p>` +
	`</hs:sec>`

// writeTestHwpx builds a minimal zip container so ParseBlocks can open it as
// a real .hwpx file.
func writeTestHwpx(t *testing.T, path string, sectionXML string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("Contents/section0.xml")
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if _, err := w.Write([]byte(sectionXML)); err != nil {
		t.Fatalf("write entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
}

// TestParseBlocks_ParaAndTableOrder verifies that a body paragraph, a table
// (nested inside its own body paragraph), and a trailing body paragraph come
// back as three blocks in document order, with the table's cell text intact.
func TestParseBlocks_ParaAndTableOrder(t *testing.T) {
	dir := t.TempDir()
	hwpxPath := filepath.Join(dir, "doc.hwpx")
	writeTestHwpx(t, hwpxPath, paraTableSection)

	blocks, err := ParseBlocks(hwpxPath)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}

	// 문단(제목) → 표 → 문단(끝) 순서가 보존되어야 한다.
	if len(blocks) != 3 {
		t.Fatalf("blocks = %d, want 3 (문단/표/문단) — got %+v", len(blocks), blocks)
	}
	if blocks[0].Paragraph != "제목 문단" {
		t.Errorf("blocks[0] 문단 = %q, want %q", blocks[0].Paragraph, "제목 문단")
	}
	if blocks[2].Paragraph != "끝 문단" {
		t.Errorf("blocks[2] 문단 = %q, want %q", blocks[2].Paragraph, "끝 문단")
	}
	if blocks[1].Sheet == nil {
		t.Fatalf("blocks[1]는 표 블록이어야 함")
	}
	// 2×2 표: 모든 셀 텍스트가 서로 다른 좌표에 있어야 한다.
	for _, want := range []string{"1", "2", "3", "4"} {
		if !sheetCellHas(*blocks[1].Sheet, want) {
			t.Errorf("표 셀 %q 누락", want)
		}
	}
	// 표는 2×2 배치여야 하므로 셀(2)과 셀(3)이 서로 다른 열/행에 있어야 한다.
	if !sheetHasCellAt(*blocks[1].Sheet, 0, 1, "2") {
		t.Errorf("셀 2 는 row=0 col=1 에 있어야 함: %+v", blocks[1].Sheet.Rows)
	}
	if !sheetHasCellAt(*blocks[1].Sheet, 1, 0, "3") {
		t.Errorf("셀 3 은 row=1 col=0 에 있어야 함: %+v", blocks[1].Sheet.Rows)
	}
}

// sheetHasCellAt reports whether the sheet has a cell with the given text at
// the (row, col) address (row is the Rows slice index).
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

// multiRunSection has one body paragraph whose text is split across two
// <hp:t> runs. Both pieces must be preserved, not overwrite each other.
const multiRunSection = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>` +
	`<hs:sec xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph" xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section">` +
	`<hp:p id="1" paraPrIDRef="0" styleIDRef="0">` +
	`<hp:run charPrIDRef="0"><hp:t>Git </hp:t></hp:run><hp:run charPrIDRef="0"><hp:t>허브</hp:t></hp:run>` +
	`</hp:p>` +
	`</hs:sec>`

// TestParseBlocks_MultiRunParagraph verifies that a body paragraph split
// across several <hp:t> runs comes back as one block with the text joined,
// so no run's text is dropped.
func TestParseBlocks_MultiRunParagraph(t *testing.T) {
	dir := t.TempDir()
	hwpxPath := filepath.Join(dir, "multirun.hwpx")
	writeTestHwpx(t, hwpxPath, multiRunSection)

	blocks, err := ParseBlocks(hwpxPath)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d, want 1: %+v", len(blocks), blocks)
	}
	if got := strings.TrimSpace(blocks[0].Paragraph); got != "Git 허브" {
		t.Errorf("문단 = %q, want %q", got, "Git 허브")
	}
}

// 구역은 있지만 글이 없는 문서는 오류가 아니고, 구역이 없는 파일은 오류다.
func TestParseBlocksWithoutText(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		entry   string
		body    string
		wantErr bool
	}{
		{"section without text", "Contents/section0.xml", `<sec><p><run/></p></sec>`, false},
		{"no section", "Contents/header.xml", `<head/>`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.entry[len("Contents/"):]+".hwpx")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(f)
			w, err := zw.Create(tc.entry)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(tc.body)); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(zw.Close(), f.Close()); err != nil {
				t.Fatal(err)
			}
			blocks, err := ParseBlocks(path)
			if (err != nil) != tc.wantErr || len(blocks) != 0 {
				t.Errorf("ParseBlocks = %d blocks, %v, want no blocks, error %v", len(blocks), err, tc.wantErr)
			}
		})
	}
}
