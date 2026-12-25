package docx

import (
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_DOCX(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go DOCX 라운드트립 테스트", Heading: 1}},
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "값"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상태"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "정상"},
							},
						},
					},
					{Paragraph: &docir.Paragraph{Text: "특수문자: <a & b> \"ok\""}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestWriteMarkdownFile_DOCX(t *testing.T) {
	md := "# DOCX 제목\n\n본문 문단입니다.\n\n| 키 | 값 |\n| --- | --- |\n| k1 | v1 |\n"
	out := filepath.Join(t.TempDir(), "out.docx")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	doc, err := ParseFile(out)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(doc.Blocks) != 3 {
		t.Fatalf("blocks len = %d, want 3", len(doc.Blocks))
	}
}
