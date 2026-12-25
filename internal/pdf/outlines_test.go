package pdf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsHeadingPrefixAndPipeEscape(t *testing.T) {
	for _, s := range []string{"1. 개요", "2.1.3 세부", "  • 불릿", "- 항목", "* 별표"} {
		if !isHeadingPrefix(s) {
			t.Errorf("isHeadingPrefix(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"120 135", "일반 문장", "1.5배", ""} {
		if isHeadingPrefix(s) {
			t.Errorf("isHeadingPrefix(%q) = true, want false", s)
		}
	}

	run := func(text string, x, y float64) TextRun { return TextRun{Text: text, X: x, Y: y, Size: 10} }
	md := pageMarkdown([]TextRun{
		run("A|B", 100, 600), run("Val", 220, 600),
		run("x|y", 100, 580), run("1", 220, 580),
	})
	if !strings.Contains(md, `|A\|B|Val|`) || !strings.Contains(md, `|x\|y|1|`) {
		t.Fatalf("pipe not escaped in table:\n%s", md)
	}
}

func TestTwoColumnProseOrder(t *testing.T) {
	run := func(text string, x, y float64) TextRun { return TextRun{Text: text, X: x, Y: y, Size: 10} }
	var runs []TextRun
	// Full-width title above columns
	runs = append(runs, run("Full Width Report Document Title Across Both Columns Here", 100, 740))
	// 5 lines of two-column prose (left: x=50..240, gutter=240..300, right: x=300..490)
	for i := 0; i < 5; i++ {
		y := float64(700 - i*20)
		runs = append(runs,
			run(fmt.Sprintf("Left column prose line %d with enough text width", i+1), 50, y),
			run(fmt.Sprintf("Right column prose line %d with enough text width", i+1), 320, y),
		)
	}
	md := pageMarkdown(runs)
	l5 := strings.Index(md, "Left column prose line 5")
	r1 := strings.Index(md, "Right column prose line 1")
	if l5 < 0 || r1 < 0 || l5 > r1 {
		t.Fatalf("two-column reading order broken (l5=%d, r1=%d):\n%s", l5, r1, md)
	}
}

func TestOutlinesAndMixedTextImagePage(t *testing.T) {
	// Build a minimal PDF containing:
	// - /Outlines with UTF-16BE Korean title + nested child + cycle guard check
	// - 1 page that has BOTH text ("Caption text") AND a 2x2 RGB XObject image
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offs := make([]int, 9)
	writeObj := func(num int, body string) {
		offs[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R /Outlines 6 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> /XObject << /Im1 5 0 R >> >> >>")
	content := "BT /F1 12 Tf 72 720 Td (Caption text) Tj ET\n"
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	rgb := []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255}
	writeObj(5, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length %d >>\nstream\n%s\nendstream", len(rgb), string(rgb)))
	writeObj(6, "<< /Type /Outlines /First 7 0 R /Last 7 0 R >>")
	// UTF-16BE BOM + "개요" (U+AC1C U+C694)
	writeObj(7, "<< /Title <FEFFAC1CC694> /Parent 6 0 R /First 8 0 R /Last 8 0 R >>")
	writeObj(8, "<< /Title (1.1 Details) /Parent 7 0 R /Next 7 0 R >>") // deliberate cycle to test guard

	xrefOff := buf.Len()
	buf.WriteString("xref\n0 9\n0000000000 65535 f \n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offs[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 9 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)

	dir := t.TempDir()
	src := filepath.Join(dir, "mixed.pdf")
	if err := os.WriteFile(src, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := ConvertFileReport(src, dir)
	if err != nil {
		t.Fatalf("ConvertFileReport: %v (warnings=%v)", err, rep.Warnings)
	}
	mdBytes, err := os.ReadFile(filepath.Join(dir, "mixed.pdf.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{"## 목차", "- 개요", "  - 1.1 Details", "Caption text", "![이미지 1](mixed_img_1.png)"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "mixed_img_1.png")); err != nil {
		t.Errorf("mixed page image not written: %v", err)
	}
}
