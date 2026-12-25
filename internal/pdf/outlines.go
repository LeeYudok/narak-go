package pdf

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// OutlineItem represents one bookmark entry from the PDF /Outlines tree.
type OutlineItem struct {
	Title string
	Depth int
}

const (
	maxOutlineDepth = 6
	maxOutlineItems = 256
)

// Outlines extracts the document's bookmark hierarchy from /Root -> /Outlines.
// Returns nil when the document has no outlines or the tree is malformed.
func (d *Document) Outlines() []OutlineItem {
	if d == nil || d.root == nil {
		return nil
	}
	catalog, err := resolveDict(d, d.root)
	if err != nil {
		return nil
	}
	outlinesRef, ok := catalog["Outlines"]
	if !ok {
		return nil
	}
	outlinesDict, err := resolveDict(d, outlinesRef)
	if err != nil {
		return nil
	}
	var items []OutlineItem
	visited := make(map[Ref]bool)
	d.walkOutlineChildren(outlinesDict, 0, visited, &items)
	return items
}

func (d *Document) walkOutlineChildren(parent Dict, depth int, visited map[Ref]bool, out *[]OutlineItem) {
	if depth > maxOutlineDepth || len(*out) >= maxOutlineItems {
		return
	}
	cur, ok := parent["First"]
	for ok && cur != nil && len(*out) < maxOutlineItems {
		if ref, isRef := cur.(Ref); isRef {
			if visited[ref] {
				return
			}
			visited[ref] = true
		}
		dict, err := resolveDict(d, cur)
		if err != nil {
			return
		}
		if titleObj, hasTitle := dict["Title"]; hasTitle {
			resolved, err := d.resolveRef(titleObj)
			if err == nil {
				if raw, isStr := resolved.(string); isStr {
					if title := decodePDFOutlineTitle(raw); title != "" {
						*out = append(*out, OutlineItem{Title: title, Depth: depth})
					}
				}
			}
		}
		if _, hasChild := dict["First"]; hasChild {
			d.walkOutlineChildren(dict, depth+1, visited, out)
		}
		cur, ok = dict["Next"]
	}
}

func decodePDFOutlineTitle(raw string) string {
	b := []byte(raw)
	var s string
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		u16 := make([]uint16, 0, (len(b)-2)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u16 = append(u16, uint16(b[i])<<8|uint16(b[i+1]))
		}
		s = string(utf16.Decode(u16))
	} else {
		s = raw
	}
	var sb strings.Builder
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			sb.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		sb.WriteRune(r)
	}
	return strings.TrimSpace(sb.String())
}

func formatOutlinesMarkdown(items []OutlineItem) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 목차\n\n")
	for _, it := range items {
		b.WriteString(strings.Repeat("  ", it.Depth))
		b.WriteString("- ")
		b.WriteString(it.Title)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	return b.String()
}
