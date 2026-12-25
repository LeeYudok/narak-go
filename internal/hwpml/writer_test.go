package hwpml

import (
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_HWPML(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go HWPML 라운드트립 테스트"}},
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

func TestPAERoundTrip_HWPML_MergedCells(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Text: "병합 헤더"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "좌"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "우"},
							},
						},
					},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE merged-cell round-trip failed: %v", err)
	}
}

func TestWriteMarkdownFile_HWPML(t *testing.T) {
	md := "# HWPML 제목\n\n본문입니다.\n\n| 키 | 값 |\n| --- | --- |\n| k1 | v1 |\n"
	out := filepath.Join(t.TempDir(), "out.hml")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	blocks, err := ParseBlocks(out)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	if len(blocks) != 3 {
		t.Fatalf("blocks len = %d, want 3", len(blocks))
	}
}
