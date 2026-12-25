package narak

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const htmlDeck = `<!doctype html><html><head><title>덱</title></head><body>
<div class="toolbar">덱 도구</div>
<section class="slide"><h1>첫 장</h1><p>가나다 ABC</p></section>
<section class="slide"><h2>둘째 장</h2><table><tr><th>열</th></tr><tr><td>값</td></tr></table></section>
</body></html>`

func TestConvertHTMLDeck(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "deck.html")
	if err := os.WriteFile(src, []byte(htmlDeck), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "덱" || len(doc.Sections) != 2 {
		t.Fatalf("title %q sections %d, want 덱 and 2", doc.Title, len(doc.Sections))
	}
	for _, ext := range []string{".pdf", ".pptx", ".docx", ".hwpx", ".md"} {
		dst := filepath.Join(dir, "deck"+ext)
		if err := Convert(src, dst); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		back, err := Read(dst)
		if err != nil {
			t.Fatalf("read back %s: %v", ext, err)
		}
		md := strings.Join(sectionTexts(back), "\n")
		if !strings.Contains(md, "첫 장") || !strings.Contains(md, "값") || strings.Contains(md, "덱 도구") {
			t.Fatalf("%s round trip text:\n%s", ext, md)
		}
	}
}

func sectionTexts(d *Document) []string {
	var out []string
	for _, s := range d.Sections {
		for _, b := range s.Blocks {
			if b.Paragraph != nil {
				out = append(out, b.Paragraph.Text)
			}
			if b.Table != nil {
				for _, c := range b.Table.Cells {
					out = append(out, c.Text)
				}
			}
		}
	}
	return out
}
