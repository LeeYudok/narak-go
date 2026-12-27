package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/hwp"
	"narak/internal/hwpml"
	"narak/internal/hwpx"
)

// 옛한글·기호는 형식과 관계없이 같은 유니코드 글이 되고, 바꾸지 못한 글자는
// 빠진 뒤 경고로 남는다.
func TestPAE_Markdown_OldHangul_Spec(t *testing.T) {
	const text, want = "나랏\ue5bf \U000F03C5 \ue000끝", "나랏"
	readable, dropped := docir.ReadableText(text)
	if dropped != 1 || !strings.HasPrefix(readable, want) {
		t.Fatalf("ReadableText = %+q, %d", readable, dropped)
	}
	doc := &docir.Document{Sections: []docir.Section{{Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{Text: text}},
		{Table: &docir.Table{Rows: 1, Cols: 2, Cells: []docir.Cell{{Text: text}, {Col: 1, Text: "값"}}}},
	}}}}
	for _, tc := range []struct {
		ext, format string
		codec       docir.Codec
	}{{".hwp", "hwp", hwp.Codec{}}, {".hwpx", "hwpx", hwpx.Codec{}}, {".hml", "hwpml", hwpml.Codec{}}} {
		t.Run(tc.format, func(t *testing.T) {
			data, err := tc.codec.Encode(doc)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "old"+tc.ext)
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			rep, err := ConvertFileReport(path, "")
			if err != nil {
				t.Fatal(err)
			}
			md, err := os.ReadFile(docir.MarkdownOutPath(path, ""))
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(md), readable); n != 2 {
				t.Errorf("text found %d times, want 2:\n%+q", n, md)
			}
			if w := docir.UnreadableWarning(tc.format, 2); !strings.Contains(strings.Join(rep.Warnings, "\n"), w) {
				t.Errorf("warnings = %q, want %q", rep.Warnings, w)
			}
		})
	}
}
