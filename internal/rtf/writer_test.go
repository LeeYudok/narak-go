package rtf

import (
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_RTF(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go RTF 라운드트립 테스트", Heading: 1}},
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
					{Paragraph: &docir.Paragraph{Text: "특수문자: {braces} \\backslash"}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestWriteMarkdownFile_RTF(t *testing.T) {
	md := "# RTF 제목\n\n본문입니다.\n"
	out := filepath.Join(t.TempDir(), "out.rtf")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	if err := ConvertFile(out, t.TempDir()); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
}
