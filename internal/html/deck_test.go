package html

import (
	"strings"
	"testing"
)

// A page with a picture carousel is not a slide deck, and keeps its body.
func TestPAE_HTML_CarouselIsNotADeck_Spec(t *testing.T) {
	page := `<body><h1>Annual report</h1><p>Body text of the page.</p>
<div class="carousel slide"><img src="a b.png" alt="photo"></div><p>Closing words.</p></body>`
	got := ToMarkdown([]byte(page))
	for _, want := range []string{"# Annual report", "Body text of the page.", "![photo](a%20b.png)", "Closing words."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	doc, err := Decode([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 1 {
		t.Errorf("%d sections, want 1", len(doc.Sections))
	}
}
