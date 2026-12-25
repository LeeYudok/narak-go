package pdf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// imagePDF returns a one-page PDF whose page resources hold the XObject
// entries xobj ("/Im0 5 0 R ...") and whose objects 5.. are the given image
// stream dictionaries, each with a 1-byte body. Offsets are computed after
// the content is fixed, so the xref stays valid.
func imagePDF(xobj string, images ...string) []byte {
	var buf bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	buf.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /Resources << /XObject << " + xobj + " >> >> /Contents 4 0 R >>")
	obj("<< /Length 0 >>\nstream\n\nendstream")
	for _, d := range images {
		obj(d + "\nstream\nd\nendstream")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return buf.Bytes()
}

// grayImage1x1 is a decodable 1x1 DeviceGray image stream dictionary.
const grayImage1x1 = "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1 >>"

// TestPAE_PDF_DanglingImageRefWarns_Spec pins #26: an image XObject whose
// reference cannot be resolved used to be dropped without a trace. The good
// image is still written and the dangling one is named in a warning.
func TestPAE_PDF_DanglingImageRefWarns_Spec(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(src, imagePDF("/Im0 5 0 R /Im9 99 0 R", grayImage1x1), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := ConvertFileReport(src, dir)
	if err != nil {
		t.Fatalf("ConvertFileReport: %v", err)
	}
	if len(rep.Warnings) != 1 {
		t.Fatalf("warnings = %q, want one", rep.Warnings)
	}
	if w := rep.Warnings[0]; !strings.HasPrefix(w, "pdf: page 1 image /Im9: resolve ref: ") {
		t.Fatalf("warning = %q", w)
	}
	md, err := os.ReadFile(filepath.Join(dir, "scan.pdf.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "scan_img_1.png") {
		t.Fatalf("good image not linked:\n%s", md)
	}
	// ConvertFile keeps its old contract: same output, no error.
	if err := ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
}

// TestPAE_PDF_WritePNGFailureWarns_Spec pins #26: a PNG that cannot be saved
// used to be skipped silently. It is now reported and not linked.
func TestPAE_PDF_WritePNGFailureWarns_Spec(t *testing.T) {
	doc, err := Open(buildImagePagePDF(2))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := doc.Pages()
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages: %d, %v", len(pages), err)
	}
	missing := filepath.Join(t.TempDir(), "no-such-dir")
	n := 0
	saved, warnings := writePageImages(doc, pages[0], 1, missing, "scan", &n)
	if len(saved) != 0 {
		t.Fatalf("saved = %v, want none", saved)
	}
	want := []string{"pdf: page 1 image scan_img_1.png: write png: ", "pdf: page 1 image scan_img_2.png: write png: "}
	if len(warnings) != len(want) {
		t.Fatalf("warnings = %q", warnings)
	}
	for i, w := range warnings {
		if !strings.HasPrefix(w, want[i]) {
			t.Errorf("warning %d = %q, want prefix %q", i, w, want[i])
		}
	}
}

// TestPAE_PDF_UndecodableImageWarns_Spec pins #26: an image the decoder does
// not support is named in a warning rather than vanishing.
func TestPAE_PDF_UndecodableImageWarns_Spec(t *testing.T) {
	indexed := strings.Replace(grayImage1x1, "/DeviceGray", "/Indexed", 1)
	doc, err := Open(imagePDF("/Im0 5 0 R", indexed))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := doc.Pages()
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages: %d, %v", len(pages), err)
	}
	imgs, warnings := doc.pageImages(pages[0], 1)
	if len(imgs) != 0 {
		t.Fatalf("images = %d, want 0", len(imgs))
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "pdf: page 1 image /Im0: decode: ") {
		t.Fatalf("warnings = %q", warnings)
	}
}
