package pdf

import (
	"bytes"
	"fmt"
	"strings"
)

// objWriter 는 번호를 미리 정한 간접 객체를 차례로 쓰고 xref 오프셋을 모은다.
type objWriter struct {
	out     bytes.Buffer
	offsets []int
	next    int
}

func newObjWriter() *objWriter {
	w := &objWriter{next: 1}
	w.out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	return w
}

func (w *objWriter) reserve() int {
	id := w.next
	w.next++
	w.offsets = append(w.offsets, 0)
	return id
}

func (w *objWriter) put(id int, body string) {
	w.offsets[id-1] = w.out.Len()
	fmt.Fprintf(&w.out, "%d 0 obj\n%s\nendobj\n", id, body)
}

func (w *objWriter) putStream(id int, dict string, data []byte) {
	w.offsets[id-1] = w.out.Len()
	fmt.Fprintf(&w.out, "%d 0 obj\n<< %s /Length %d >>\nstream\n", id, dict, len(data))
	w.out.Write(data)
	w.out.WriteString("\nendstream\nendobj\n")
}

// putFlate 는 data 를 FlateDecode 로 압축해 스트림으로 쓴다.
func (w *objWriter) putFlate(id int, dict string, data []byte) error {
	z, err := deflate(data)
	if err != nil {
		return err
	}
	w.putStream(id, strings.TrimSpace(dict+" /Filter /FlateDecode"), z)
	return nil
}

func (w *objWriter) finish(root, info int) []byte {
	xref := w.out.Len()
	fmt.Fprintf(&w.out, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets)+1)
	for _, off := range w.offsets {
		fmt.Fprintf(&w.out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&w.out, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets)+1, root, info, xref)
	return w.out.Bytes()
}

// assemble 은 배치한 쪽·글꼴·그림·원본 IR 을 PDF 파일 하나로 묶는다.
func assemble(title string, r *renderer, ir []byte) ([]byte, error) {
	w := newObjWriter()
	catalog, pages := w.reserve(), w.reserve()
	type0, cidFont, descriptor, toUnicode := w.reserve(), w.reserve(), w.reserve(), w.reserve()
	sans, mono, latinMap, info, irObj := w.reserve(), w.reserve(), w.reserve(), w.reserve(), w.reserve()
	imageIDs := make([]int, len(r.images))
	for i := range r.images {
		imageIDs[i] = w.reserve()
	}
	pageIDs := make([]int, len(r.pages))
	contentIDs := make([]int, len(r.pages))
	for i := range r.pages {
		pageIDs[i], contentIDs[i] = w.reserve(), w.reserve()
	}

	cat := fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /NarakIR %d 0 R", pages, irObj)
	if title != "" {
		cat += " /ViewerPreferences << /DisplayDocTitle true >>"
	}
	w.put(catalog, cat+" >>")
	kids := make([]string, len(pageIDs))
	for i, id := range pageIDs {
		kids[i] = fmt.Sprintf("%d 0 R", id)
	}
	w.put(pages, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pageIDs)))
	t0, cid, desc := koreanFontDicts(cidFont, descriptor, toUnicode)
	w.put(type0, t0)
	w.put(cidFont, cid)
	w.put(descriptor, desc)
	if err := w.putFlate(toUnicode, "", identityToUnicode()); err != nil {
		return nil, err
	}
	w.put(sans, latinFontDict("Helvetica", false, latinMap))
	w.put(mono, latinFontDict("Courier", true, latinMap))
	if err := w.putFlate(latinMap, "", latinToUnicode()); err != nil {
		return nil, err
	}
	infoDict := "<< /Producer (narak)"
	if title != "" {
		infoDict += " /Title " + pdfTextString(title)
	}
	w.put(info, infoDict+" >>")
	if err := w.putFlate(irObj, "/Type /NarakIR", ir); err != nil {
		return nil, err
	}
	for i, img := range r.images {
		dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8 /Filter /%s",
			img.w, img.h, img.colorSpace, img.filter)
		w.putStream(imageIDs[i], dict, img.data)
	}
	fonts := fmt.Sprintf("/Font << /%s %d 0 R /%s %d 0 R /%s %d 0 R >>", fontKR, type0, fontSans, sans, fontMono, mono)
	for i, p := range r.pages {
		res := fonts
		if len(p.images) > 0 {
			var xo strings.Builder
			for _, idx := range p.images {
				fmt.Fprintf(&xo, " /Im%d %d 0 R", idx+1, imageIDs[idx])
			}
			res += " /XObject <<" + xo.String() + " >>"
		}
		w.put(pageIDs[i], fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << %s >> /Contents %d 0 R >>",
			pages, num(p.w), num(p.h), res, contentIDs[i]))
		if err := w.putFlate(contentIDs[i], "", p.content.Bytes()); err != nil {
			return nil, err
		}
	}
	return w.finish(catalog, info), nil
}
