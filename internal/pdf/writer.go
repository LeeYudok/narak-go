package pdf

import (
	"os"
	"strings"

	"narak/internal/docir"
)

// Codec implements docir.Codec for PDF documents.
//
// Encode lays the IR out as pages: Korean through the non-embedded Adobe-Korea1
// CID font HYGoThic-Medium (UniKS-UTF16-H), Latin through the standard
// Helvetica and Courier fonts, headings, lists, quotes, code, tables with
// merged cells and PNG/JPEG images, page size from Section.PageDef. Each
// Section starts a new page.
//
// Encode also stores each Section as Markdown in a private catalog stream
// (/NarakIR), the way hybrid PDFs carry their source. Decode reads that stream
// back when present, so narak PDFs round-trip; any other PDF falls back to
// text extraction. Images are drawn but not stored in /NarakIR.
type Codec struct{}

func (Codec) Format() string { return "pdf" }

// Encode serializes a Document IR into a deterministic PDF byte slice.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	r := newRenderer()
	for i := range nd.Sections {
		r.section(&nd.Sections[i])
	}
	if len(r.pages) == 0 {
		r.section(&docir.Section{})
	}
	return assemble(nd.Title, r, encodeIR(nd))
}

// Decode parses a PDF byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	pdoc, err := Open(b)
	if err != nil {
		return nil, err
	}
	if src, ok := pdoc.narakIR(); ok {
		if doc, ok := decodeIR(src); ok {
			return doc, nil
		}
	}
	pages, err := pdoc.Pages()
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	for i, page := range pages {
		runs, err := pdoc.pageRuns(page)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(pageMarkdown(runs))
	}
	return docir.FromMarkdown(sb.String()), nil
}

// WriteFile encodes doc as .pdf and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// escapePDFString 은 리터럴 문자열 안의 특수 문자를 이스케이프한다. ASCII 밖
// 글자는 '?' 로 바꾼다(그런 글자는 CID 글꼴의 16진 문자열로 쓴다).
func escapePDFString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '(', ')':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			if r >= 0x20 && r <= 0x7E {
				b.WriteRune(r)
			} else {
				b.WriteByte('?')
			}
		}
	}
	return b.String()
}
