package pdf

import (
	"bytes"
	"fmt"
	"image"
	"sort"
	"testing"
)

// buildImagePagePDF returns a one-page PDF whose page draws n 1x1 DeviceGray
// images named /Im0../Im<n-1>. Image i has gray value 100+i, so the extraction
// order can be read back from the pixels.
func buildImagePagePDF(n int) []byte {
	var buf bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	buf.WriteString("%PDF-1.4\n")
	var xobj bytes.Buffer
	for i := 0; i < n; i++ {
		fmt.Fprintf(&xobj, "/Im%d %d 0 R ", i, 5+i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /Resources << /XObject << " + xobj.String() + ">> >> /Contents 4 0 R >>")
	obj("<< /Length 0 >>\nstream\n\nendstream")
	for i := 0; i < n; i++ {
		obj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1 >>\nstream\n%c\nendstream", byte(100+i)))
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return buf.Bytes()
}

// TestPAE_PDF_ImageOrderDeterministic_Spec pins #13: page images come out in
// resource-name order on every call. Before the fix pageImages ranged over the
// XObject map, so a 66-image race-card PDF numbered its PNGs differently on
// every run.
func TestPAE_PDF_ImageOrderDeterministic_Spec(t *testing.T) {
	const n = 12
	doc, err := Open(buildImagePagePDF(n))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	pages, err := doc.Pages()
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages: %d, %v", len(pages), err)
	}
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("Im%d", i)
	}
	sort.Strings(names)
	var want []uint8
	for _, name := range names {
		var v int
		fmt.Sscanf(name, "Im%d", &v)
		want = append(want, uint8(100+v))
	}
	for run := 0; run < 20; run++ {
		imgs, warnings := doc.pageImages(pages[0], 1)
		if len(warnings) != 0 {
			t.Fatalf("pageImages warnings: %v", warnings)
		}
		if len(imgs) != n {
			t.Fatalf("run %d: %d images, want %d", run, len(imgs), n)
		}
		for i, im := range imgs {
			g, ok := im.pixels.(*image.Gray)
			if !ok {
				t.Fatalf("run %d image %d: %T, want *image.Gray", run, i, im)
			}
			if got := g.GrayAt(0, 0).Y; got != want[i] {
				t.Fatalf("run %d image %d: gray %d, want %d (order %v)", run, i, got, want[i], want)
			}
		}
	}
}
