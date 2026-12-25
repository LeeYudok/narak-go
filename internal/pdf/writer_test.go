package pdf

import (
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_PDF(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go PDF round-trip test"}},
					{Paragraph: &docir.Paragraph{Text: "Second line (with parens)"}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}
