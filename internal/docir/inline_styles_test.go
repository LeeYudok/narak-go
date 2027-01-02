package docir

import "testing"

func TestFromStyledMarkdown_ExtendedInlineStyles(t *testing.T) {
	md := "일반 ***굵기울임*** 그리고 **굵게** 와 *기울임* 및 ++밑줄++ 끝"
	doc := FromStyledMarkdown(md)
	p := doc.Sections[0].Blocks[0].Paragraph
	if p.Text != "일반 굵기울임 그리고 굵게 와 기울임 및 밑줄 끝" {
		t.Fatalf("text = %q", p.Text)
	}
	want := []struct {
		text      string
		bold      bool
		italic    bool
		underline bool
	}{
		{"일반 ", false, false, false},
		{"굵기울임", true, true, false},
		{" 그리고 ", false, false, false},
		{"굵게", true, false, false},
		{" 와 ", false, false, false},
		{"기울임", false, true, false},
		{" 및 ", false, false, false},
		{"밑줄", false, false, true},
		{" 끝", false, false, false},
	}
	if len(p.Runs) != len(want) {
		t.Fatalf("runs len = %d, want %d: %+v", len(p.Runs), len(want), p.Runs)
	}
	for i, w := range want {
		r := p.Runs[i]
		b := r.CharStyle != nil && r.CharStyle.Bold
		it := r.CharStyle != nil && r.CharStyle.Italic
		ul := r.CharStyle != nil && r.CharStyle.Underline
		if r.Text != w.text || b != w.bold || it != w.italic || ul != w.underline {
			t.Errorf("run[%d] = (%q, b=%v i=%v u=%v), want (%q, b=%v i=%v u=%v)",
				i, r.Text, b, it, ul, w.text, w.bold, w.italic, w.underline)
		}
	}

	// Code and escaped markers must stay literal.
	kept := FromStyledMarkdown("코드 `*a* ++b++` 와 \\*c\\* 및 \\+\\+d\\+\\+")
	kp := kept.Sections[0].Blocks[0].Paragraph
	if kp.Text != "코드 `*a* ++b++` 와 \\*c\\* 및 \\+\\+d\\+\\+" || len(kp.Runs) != 0 {
		t.Fatalf("escaped/code paragraph altered: %+v", kp)
	}
}
