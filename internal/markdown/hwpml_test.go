package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hmlMixed mirrors HWPML's body layout: <P> paragraphs under <SECTION> whose
// <TEXT> <CHAR>s carry the body text and whose nested <TABLE> cells hold the
// table text. The paragraph text before/between/after the table must survive
// in document order, exactly like the .hwpx case.
const hmlMixed = `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>` +
	`<HWPML Style="embed" Version="2.91"><HEAD></HEAD><BODY><SECTION Id="0">` +
	`<P ParaShape="16" Style="0"><TEXT CharShape="0"><CHAR>앞 문단</CHAR></TEXT></P>` +
	`<P ParaShape="16" Style="0"><TEXT CharShape="0">` +
	`<CHAR>목록</CHAR><TABLE ColCount="2" RowCount="1">` +
	`<ROW><CELL ColAddr="0" ColSpan="1" RowAddr="0" RowSpan="1"><PARALIST><P Style="0"><TEXT CharShape="0"><CHAR>1</CHAR></TEXT></P></PARALIST></CELL>` +
	`<CELL ColAddr="1" ColSpan="1" RowAddr="0" RowSpan="1"><PARALIST><P Style="0"><TEXT CharShape="0"><CHAR>2</CHAR></TEXT></P></PARALIST></CELL>` +
	`</ROW></TABLE><CHAR>뒤 문단</CHAR>` +
	`</TEXT></P>` +
	`</SECTION></BODY></HWPML>`

// writeHML writes an .hml HWPML file for the test.
func writeHML(t *testing.T, path, xml string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatalf("write hml: %v", err)
	}
}

// TestConvertToMarkdown_hml verifies a paragraph+table .hml renders body
// paragraphs and the table in document order.
func TestConvertToMarkdown_hml(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "혼합.hml")
	writeHML(t, src, hmlMixed)

	md, err := ConvertToMarkdown(src, "")
	if err != nil {
		t.Fatalf("ConvertToMarkdown(hml) 오류: %v", err)
	}
	for _, want := range []string{"앞 문단", "뒤 문단", "section0#table1", "|1|2|"} {
		if !strings.Contains(md, want) {
			t.Errorf("결과에 %q 없음. 결과=%q", want, md)
		}
	}
	iFront := strings.Index(md, "앞 문단")
	iMiddle := strings.Index(md, "목록")
	iTable := strings.Index(md, "section0#table1")
	iBack := strings.Index(md, "뒤 문단")
	if iFront < 0 || iMiddle < 0 || iTable < 0 || iBack < 0 || !(iFront < iMiddle && iMiddle < iTable && iTable < iBack) {
		t.Errorf("문서 순서 유지 실패 (앞=%d 목록=%d 표=%d 뒤=%d):\n%s", iFront, iMiddle, iTable, iBack, md)
	}
}

// TestConvertFile_hmlWritesFile verifies ConvertFile writes the .hml.md
// output file keeping the source extension.
func TestConvertFile_hmlWritesFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "혼합.hml")
	writeHML(t, src, hmlMixed)
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile(hml) 오류: %v", err)
	}
	out := filepath.Join(outDir, "혼합.hml.md")
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("출력 .hml.md 파일 없음: %v", err)
	}
	for _, want := range []string{"앞 문단", "뒤 문단", "|1|2|"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("출력에 %q 없음. 내용=%q", want, string(b))
		}
	}
}

// TestConvertToMarkdown_hmlRealSample runs the parser against the real
// samples-docs/hml/formatting_table.hml to guard against regressions on the
// actual HWPML file shipped with the repo.
func TestConvertToMarkdown_hmlRealSample(t *testing.T) {
	sample := filepath.Join(`..`, `..`, `..`, `samples-docs`, `hml`, `formatting_table.hml`)
	if _, err := os.Stat(sample); err != nil {
		t.Skipf("샘플 없음: %v", err)
	}
	md, err := ConvertToMarkdown(sample, "")
	if err != nil {
		t.Fatalf("ConvertToMarkdown(샘플 hml) 오류: %v", err)
	}
	for _, want := range []string{"123", "456", "## section0#table1", "|table|"} {
		if !strings.Contains(md, want) {
			t.Errorf("샘플 결과에 %q 없음. 결과=%q", want, md)
		}
	}
}
