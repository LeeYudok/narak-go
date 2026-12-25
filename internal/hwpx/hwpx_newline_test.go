package hwpx

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPAE_HWPX_TableCellNewline(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("Contents/section0.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<hs:sec xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section" xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph">
  <hp:p><hp:run><hp:tbl rowCnt="1" colCnt="1">
    <hp:tr><hp:tc>
      <hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/>
      <hp:subList><hp:p><hp:run><hp:t>첫줄</hp:t></hp:run></hp:p><hp:p><hp:run><hp:t>둘째줄</hp:t></hp:run></hp:p></hp:subList>
    </hp:tc></hp:tr>
  </hp:tbl></hp:run></hp:p>
</hs:sec>`))
	zw.Close()

	p := filepath.Join(t.TempDir(), "cell.hwpx")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sheets, err := ParseFile(p)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	if len(sheets) != 1 || len(sheets[0].Rows) != 1 || len(sheets[0].Rows[0]) != 1 {
		t.Fatalf("unexpected sheets: %+v", sheets)
	}
	cell := sheets[0].Rows[0][0].Text
	if strings.Contains(cell, `\n`) {
		t.Fatalf("cell contains literal \\n: %q", cell)
	}
	if cell != "첫줄\n둘째줄" {
		t.Fatalf("cell = %q, want %q", cell, "첫줄\n둘째줄")
	}
}
