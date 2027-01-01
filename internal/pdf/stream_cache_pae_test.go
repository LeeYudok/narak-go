package pdf

import (
	"bytes"
	"fmt"
	"testing"
)

// buildFormAndImagePDF returns a one-page PDF whose page draws image /Im0
// (object 5) and form /Fm0 (object 6).
func buildFormAndImagePDF() []byte {
	var buf bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	buf.WriteString("%PDF-1.4\n")
	content := "q /Im0 Do Q q /Fm0 Do Q"
	form := "0 0 m 1 1 l S"
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /Resources << /XObject << /Im0 5 0 R /Fm0 6 0 R >> >> /Contents 4 0 R >>")
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	obj("<< /Type /XObject /Subtype /Image /Width 2 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 2 >>\nstream\nab\nendstream")
	obj(fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 1 1] /Length %d >>\nstream\n%s\nendstream", len(form), form))
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return buf.Bytes()
}

// TestPAE_PDF_TextPassSkipsImageStreams_Spec 는 글을 뽑으려고 쪽을 실행할 때
// 그림 XObject 를 풀지 않는지 고정한다. 전에는 Do 연산자마다 그림을 풀어
// 캐시에 쌓았고, 12 MB PDF 하나가 1 GB 를 썼다.
func TestPAE_PDF_TextPassSkipsImageStreams_Spec(t *testing.T) {
	doc, err := Open(buildFormAndImagePDF())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	pages, err := doc.Pages()
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages: %d, %v", len(pages), err)
	}
	doc.pageRuns(pages[0])
	if _, cached := doc.objs[4]; cached {
		t.Fatal("page content retained after text extraction")
	}
	if data, err := doc.streamBytes(refObject(Ref{Num: 4})); err != nil || string(data) != "q /Im0 Do Q q /Fm0 Do Q" {
		t.Fatalf("reload page content: %q %v", data, err)
	}
	if _, ok := doc.objs[5]; ok {
		t.Fatal("image XObject was decoded during the text pass")
	}
	if _, ok := doc.objs[6]; !ok {
		t.Fatal("form XObject was not run during the text pass")
	}
	dict, ok := doc.streamDict(Ref{Num: 5})
	if !ok {
		t.Fatal("streamDict(image) = false")
	}
	if sub, _ := resolveName(doc, dict["Subtype"]); sub != "Image" {
		t.Fatalf("streamDict(image) Subtype = %q", sub)
	}
	if _, ok := doc.streamDict(Ref{Num: 2}); ok {
		t.Fatal("streamDict(pages dict) = true, want false for a non-stream object")
	}
	if _, ok := doc.streamDict(Ref{Num: 99}); ok {
		t.Fatal("streamDict(missing) = true")
	}
}

// TestPAE_PDF_StreamCacheBudget_Spec 는 풀린 스트림 캐시가 상한을 넘지 않는지
// 고정한다. 상한을 넘는 스트림은 돌려주되 캐시하지 않는다.
func TestPAE_PDF_StreamCacheBudget_Spec(t *testing.T) {
	doc, err := Open(buildFormAndImagePDF())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	doc.cachedStreamBytes = maxCachedStreamBytes - 1
	o, err := doc.loadObject(5)
	if err != nil {
		t.Fatalf("loadObject: %v", err)
	}
	if s, ok := o.asStream(); !ok || len(s.Data) != 2 {
		t.Fatalf("loadObject(5) = %#v", o)
	}
	if _, ok := doc.objs[5]; ok {
		t.Fatal("stream over the cache budget was cached")
	}
	doc.cachedStreamBytes = 0
	if _, err := doc.loadObject(5); err != nil {
		t.Fatalf("loadObject: %v", err)
	}
	if _, ok := doc.objs[5]; !ok || doc.cachedStreamBytes != 2 {
		t.Fatalf("stream within budget: cached=%v bytes=%d", ok, doc.cachedStreamBytes)
	}
}

func TestReleasePageContent(t *testing.T) {
	data1 := []byte("hello world")
	data2 := []byte("other data")
	nonstreamData := "not a stream"

	d := &Document{
		objs: map[uint64]object{
			1: streamObject(&Stream{Data: data1}),
			2: streamObject(&Stream{Data: data2}),
			3: stringObject(nonstreamData),
		},
		cachedStreamBytes: len(data1) + len(data2),
		xref: map[uint64]int64{
			1: 100,
			2: 200,
		},
	}

	// Release ref 1
	ref1 := Ref{Num: 1}
	d.releasePageContent(ref1)

	if _, exists := d.objs[1]; exists {
		t.Errorf("expected obj 1 to be deleted")
	}
	if d.cachedStreamBytes != len(data2) {
		t.Errorf("expected cachedStreamBytes=%d, got %d", len(data2), d.cachedStreamBytes)
	}

	// Test idempotence - release again
	d.releasePageContent(ref1)
	if d.cachedStreamBytes != len(data2) {
		t.Errorf("after idempotent release, expected cachedStreamBytes=%d, got %d", len(data2), d.cachedStreamBytes)
	}

	// Release ref with no xref entry
	refNoXref := Ref{Num: 999}
	d.releasePageContent(refNoXref)
	if d.cachedStreamBytes != len(data2) {
		t.Errorf("after releasing non-xref ref, expected cachedStreamBytes=%d, got %d", len(data2), d.cachedStreamBytes)
	}

	// Unrelated object (nonstream) should remain intact
	if _, exists := d.objs[3]; !exists {
		t.Errorf("expected nonstream obj 3 to remain")
	}

	// Object 2 should still exist and be unchanged
	if stream2, ok := d.objs[2].asStream(); !ok {
		t.Errorf("expected obj 2 to still be *Stream")
	} else if string(stream2.Data) != "other data" {
		t.Errorf("expected obj 2 data to be unchanged")
	}
}
