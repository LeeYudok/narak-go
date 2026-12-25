package odf

import (
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_ODT(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go ODT 라운드트립 테스트"}},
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
					{Paragraph: &docir.Paragraph{Text: "특수문자: <a & b>"}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestWriteMarkdownFile_ODT(t *testing.T) {
	md := "# ODT 제목\n\n본문 문단입니다.\n\n| 키 | 값 |\n| --- | --- |\n| k1 | v1 |\n"
	out := filepath.Join(t.TempDir(), "out.odt")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	if err := ConvertFile(out, t.TempDir()); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
}
