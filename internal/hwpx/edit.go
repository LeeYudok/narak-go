package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"

	"narak/internal/docir"
)

const paragraphNS = "http://www.hancom.co.kr/hwpml/2011/paragraph"

type xmlPatch struct {
	start, end int
	text       string
}

type textSpan struct {
	start, end int
	text       string
}

type editParagraph struct {
	depth, textDepth int
	run              bool
	cacheStart       int
	caches           []xmlPatch
	spans            []textSpan
	changed          bool
}

// ReplaceText edits OWPML text nodes while leaving unrelated XML byte-identical.
func ReplaceText(input []byte, editor *docir.TextEditor) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		return nil, err
	}
	if err := checkZipEntryCount(zr, MaxZipEntries); err != nil {
		return nil, err
	}
	edited := make(map[string][]byte)
	names := make(map[string]bool, len(zr.File))
	remaining := MaxDocDecompressedBytes
	for _, file := range zr.File {
		if names[file.Name] {
			return nil, fmt.Errorf("hwpx: duplicate package entry %q", file.Name)
		}
		names[file.Name] = true
		if !strings.HasPrefix(file.Name, "Contents/") || !isSectionEntry(file.Name) {
			continue
		}
		data, err := readZipEntryLimited(file, min(remaining, MaxEntryDecompressedBytes))
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(data))
		out, changed, err := replaceSection(data, editor)
		if err != nil {
			return nil, fmt.Errorf("hwpx: %s: %w", file.Name, err)
		}
		if changed {
			edited[file.Name] = out
		}
	}
	if _, err := editor.Result(); err != nil {
		return nil, err
	}
	if len(edited) == 0 {
		return input, nil
	}
	out, err := copyEditedPackage(zr, edited)
	if err != nil {
		return nil, err
	}
	if err := ValidatePackageRefs(out); err != nil {
		return nil, err
	}
	return out, nil
}

func copyEditedPackage(zr *zip.Reader, edited map[string][]byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		if data, ok := edited[file.Name]; ok {
			if err := docir.AddZipEntry(zw, file.Name, file.Method, data); err != nil {
				return nil, err
			}
			continue
		}
		// Editing can invalidate both previews and expose text that has been replaced.
		if strings.HasPrefix(file.Name, "Preview/") {
			continue
		}
		if err := zw.Copy(file); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func replaceSection(data []byte, editor *docir.TextEditor) ([]byte, bool, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var patches []xmlPatch
	var stack []editParagraph
	depth := 0
	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name == (xml.Name{Space: paragraphNS, Local: "p"}) {
				if len(stack) > 0 {
					stack[len(stack)-1].flush(editor, &patches)
				}
				stack = append(stack, editParagraph{depth: depth})
			} else if len(stack) > 0 {
				stack[len(stack)-1].open(t.Name, depth, start, editor, &patches)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				p := &stack[len(stack)-1]
				p.close(t.Name, depth, end)
				if p.depth == depth {
					p.flush(editor, &patches)
					changed := p.changed
					if changed {
						patches = append(patches, p.caches...)
					}
					stack = stack[:len(stack)-1]
					if changed && len(stack) > 0 {
						stack[len(stack)-1].changed = true
					}
				}
			}
			depth--
		case xml.CharData:
			if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if p.textDepth == depth && end > start {
					p.spans = append(p.spans, textSpan{start, end, string(t)})
				}
			}
		}
	}
	if len(patches) == 0 {
		return data, false, nil
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].start < patches[j].start })
	var out bytes.Buffer
	last := 0
	for _, patch := range patches {
		if patch.start < last {
			return nil, false, fmt.Errorf("hwpx: overlapping XML edits")
		}
		out.Write(data[last:patch.start])
		out.WriteString(patch.text)
		last = patch.end
	}
	out.Write(data[last:])
	return out.Bytes(), true, nil
}

func (p *editParagraph) open(name xml.Name, depth, start int, editor *docir.TextEditor, patches *[]xmlPatch) {
	switch {
	case depth == p.depth+1:
		p.run = name == (xml.Name{Space: paragraphNS, Local: "run"})
		if !p.run {
			p.flush(editor, patches)
		}
		if isLayoutCache(name) {
			p.cacheStart = start
		}
	case depth == p.depth+2:
		if p.run && name == (xml.Name{Space: paragraphNS, Local: "t"}) {
			p.textDepth = depth
		} else {
			p.flush(editor, patches)
		}
	case p.textDepth > 0:
		// Inline controls such as tabs and line breaks are match boundaries.
		p.flush(editor, patches)
	}
}

func (p *editParagraph) close(name xml.Name, depth, end int) {
	if depth == p.textDepth {
		p.textDepth = 0
	}
	if depth == p.depth+1 && isLayoutCache(name) {
		p.caches = append(p.caches, xmlPatch{start: p.cacheStart, end: end})
	}
}

func isLayoutCache(name xml.Name) bool {
	switch name {
	case xml.Name{Space: paragraphNS, Local: "linesegarray"}, xml.Name{Space: paragraphNS, Local: "lineSegArray"}:
		return true
	default:
		return false
	}
}

func (p *editParagraph) flush(editor *docir.TextEditor, patches *[]xmlPatch) {
	if len(p.spans) == 0 {
		return
	}
	parts := make([]string, len(p.spans))
	for i, span := range p.spans {
		parts[i] = span.text
	}
	replaced, changed := editor.Replace(parts)
	if changed {
		for i, span := range p.spans {
			if replaced[i] != span.text {
				*patches = append(*patches, xmlPatch{span.start, span.end, docir.EscapeXML(replaced[i])})
			}
		}
		p.changed = true
	}
	p.spans = p.spans[:0]
}
