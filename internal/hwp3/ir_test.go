package hwp3

import (
	"strings"
	"testing"
)

func TestDocumentFootnotesAndEndnotes(t *testing.T) {
	f := File{
		Paragraphs: []Paragraph{
			{
				Text: "본문 첫째 문단",
				Controls: []Control{
					{Kind: CtrlNote, IsEndnote: false, Paragraphs: []Paragraph{{Text: "첫째 각주"}}},
					{Kind: CtrlNote, IsEndnote: true, Paragraphs: []Paragraph{{Text: "첫째 미주"}}},
				},
			},
			{Text: "본문 둘째 문단"},
		},
	}
	doc := f.Document()
	if len(doc.Sections) != 1 {
		t.Fatalf("expected 1 section, got %d", len(doc.Sections))
	}
	var texts []string
	for _, blk := range doc.Sections[0].Blocks {
		if blk.Paragraph != nil {
			texts = append(texts, blk.Paragraph.Text)
		}
	}
	joined := strings.Join(texts, "\n")
	for _, want := range []string{"본문 첫째 문단", "본문 둘째 문단", "[^1]: 첫째 각주", "[^endnote-1]: 첫째 미주"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}
	if strings.Index(joined, "본문 둘째 문단") > strings.Index(joined, "[^1]: 첫째 각주") {
		t.Errorf("expected footnotes flushed after body paragraphs:\n%s", joined)
	}
}
