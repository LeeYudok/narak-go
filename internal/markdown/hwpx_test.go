package markdown

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hwpxMixedSection mirrors hancom's OWPML layout: body paragraphs are <hp:p>
// under the section and the table lives inside a paragraph's <run><ctrl>
// subtree. The mid paragraph, the table paragraph and the trailing paragraph
// must all survive in document order.
const hwpxMixedSection = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>` +
	`<hs:sec xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph" xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section">` +
	`<hp:p id="1" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>앞 문단</hp:t></hp:run></hp:p>` +
	`<hp:p id="2" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0">` +
	`<hp:ctrl><hp:tbl>` +
	`<hp:tr><hp:tc><hp:subList><hp:p><hp:run><hp:t>1</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/></hp:tc>` +
	`<hp:tc><hp:subList><hp:p><hp:run><hp:t>2</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="1" rowAddr="0"/></hp:tc></hp:tr>` +
	`<hp:tr><hp:tc><hp:subList><hp:p><hp:run><hp:t>3</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="0" rowAddr="1"/></hp:tc>` +
	`<hp:tc><hp:subList><hp:p><hp:run><hp:t>4</hp:t></hp:run></hp:p></hp:subList><hp:cellAddr colAddr="1" rowAddr="1"/></hp:tc></hp:tr>` +
	`</hp:tbl></hp:ctrl><hp:t/></hp:run></hp:p>` +
	`<hp:p id="3" paraPrIDRef="0" styleIDRef="0"><hp:run charPrIDRef="0"><hp:t>뒤 문단</hp:t></hp:run></hp:p>` +
	`</hs:sec>`

// writeHWPX builds a minimal .hwpx zip around sectionXML.
func writeHWPX(t *testing.T, path, sectionXML string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create hwpx: %v", err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("Contents/section0.xml")
	if err != nil {
		t.Fatalf("create section entry: %v", err)
	}
	if _, err := w.Write([]byte(sectionXML)); err != nil {
		t.Fatalf("write section: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close hwpx: %v", err)
	}
}

// TestConvertToMarkdown_hwpxMixed verifies that a paragraph+table .hwpx
// renders as Markdown with the body paragraphs and the table in document
// order (표 밖 문단이 유실되지 않는다).
func TestConvertToMarkdown_hwpxMixed(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "혼합.hwpx")
	writeHWPX(t, src, hwpxMixedSection)

	md, err := ConvertToMarkdown(src, "")
	if err != nil {
		t.Fatalf("ConvertToMarkdown(hwpx) 오류: %v", err)
	}
	for _, want := range []string{"앞 문단", "뒤 문단", "## section0#table1", "|1|2|", "|3|4|"} {
		if !strings.Contains(md, want) {
			t.Errorf("결과에 %q 없음. 결과=%q", want, md)
		}
	}
	// 문서 순서: 앞 문단 < 표 제목 < 뒤 문단
	iFront := strings.Index(md, "앞 문단")
	iTable := strings.Index(md, "## section0#table1")
	iBack := strings.Index(md, "뒤 문단")
	if iFront < 0 || iTable < 0 || iBack < 0 || !(iFront < iTable && iTable < iBack) {
		t.Errorf("문서 순서 유지 실패 (앞=%d 표=%d 뒤=%d):\n%s", iFront, iTable, iBack, md)
	}
	t.Logf("OK mixed hwpx markdown %d bytes", len(md))
}

// TestConvertFile_hwpxWritesFile verifies ConvertFile writes the .hwpx.md
// output file keeping the source extension.
func TestConvertFile_hwpxWritesFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "혼합.hwpx")
	writeHWPX(t, src, hwpxMixedSection)
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile(hwpx) 오류: %v", err)
	}
	out := filepath.Join(outDir, "혼합.hwpx.md")
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("출력 .hwpx.md 파일 없음: %v", err)
	}
	for _, want := range []string{"앞 문단", "뒤 문단", "|1|2|"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("출력에 %q 없음. 내용=%q", want, string(b))
		}
	}
}
