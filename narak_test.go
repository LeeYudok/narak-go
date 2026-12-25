package narak

import (
	"path/filepath"
	"testing"

	"narak/internal/docir"
)

func TestPAECrossFormatChain(t *testing.T) {
	orig := &Document{
		Sections: []Section{
			{
				Name: "section0",
				Blocks: []Block{
					{Paragraph: &Paragraph{Text: "크로스 포맷 PAE 테스트"}},
					{
						Table: &Table{
							Rows: 2,
							Cols: 2,
							Cells: []Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "값"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상태"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "정상"},
							},
						},
					},
				},
			},
		},
	}

	dir := t.TempDir()
	exts := []string{".hwpx", ".hml", ".hwp", ".docx", ".rtf", ".odt", ".md"}

	prev := filepath.Join(dir, "step0.hwpx")
	if err := Write(prev, orig); err != nil {
		t.Fatalf("initial Write: %v", err)
	}

	// Chain-convert across every supported format and verify lossless IR preservation.
	for i, ext := range exts {
		next := filepath.Join(dir, "step"+string(rune('1'+i))+ext)
		if err := Convert(prev, next); err != nil {
			t.Fatalf("Convert %s -> %s: %v", prev, next, err)
		}
		got, err := Read(next)
		if err != nil {
			t.Fatalf("Read %s: %v", next, err)
		}
		if ok, reason := docir.Equal(orig, got); !ok {
			t.Fatalf("cross-format mismatch at %s: %s", ext, reason)
		}
		prev = next
	}
}
