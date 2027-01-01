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
	// Page is the 1-based page the bookmark opens, 0 when it is unknown.
	Page int
}

const (
	maxOutlineDepth = 6
	maxOutlineItems = 256
)

// Outlines extracts the document's bookmark hierarchy from /Root -> /Outlines.
// Returns nil when the document has no outlines or the tree is malformed.
func (d *Document) Outlines() []OutlineItem {
	if d == nil || d.root.kind == objNull {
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
	for ok && cur.kind != objNull && len(*out) < maxOutlineItems {
		if ref, isRef := cur.asRef(); isRef {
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
				if raw, isStr := resolved.asString(); isStr {
					if title := decodePDFOutlineTitle(raw); title != "" {
						*out = append(*out, OutlineItem{Title: title, Depth: depth, Page: d.bookmarkPage(dict)})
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

// bookmarkPage returns the page number a bookmark opens, 0 when unknown.
func (d *Document) bookmarkPage(item Dict) int {
	if page := d.destPage(item, "Dest"); page > 0 {
		return page
	}
	action, err := resolveDict(d, item["A"])
	if err != nil {
		return 0
	}
	return d.destPage(action, "D")
}

// destPage returns the page of the destination stored in holder under key: an
// array that starts with the page, a dictionary holding one, or a name.
func (d *Document) destPage(holder Dict, key string) int {
	dest, err := d.resolveRef(holder[key])
	if err != nil {
		return 0
	}
	if name, ok := dest.asString(); ok {
		return d.namedDests()[name]
	}
	if name, ok := dest.asName(); ok {
		return d.namedDests()[string(name)]
	}
	if inner, ok := dest.asDict(); ok {
		if _, nested := inner["D"].asDict(); nested {
			return 0
		}
		dest = inner["D"]
	}
	parts, ok := d.array(dest)
	if !ok || len(parts) == 0 {
		return 0
	}
	page, _ := parts[0].asRef()
	return d.pageNumbers[page.Num]
}

// namedDests maps the destination names of the document to page numbers.
func (d *Document) namedDests() map[string]int {
	if d.dests != nil {
		return d.dests
	}
	d.dests = map[string]int{}
	catalog, err := resolveDict(d, d.root)
	if err != nil {
		return d.dests
	}
	if old, err := resolveDict(d, catalog["Dests"]); err == nil {
		for name := range old {
			d.addNamedDest(name, old, name)
		}
	}
	if names, err := resolveDict(d, catalog["Names"]); err == nil {
		if tree, err := resolveDict(d, names["Dests"]); err == nil {
			d.walkNamedDests(tree, 0)
		}
	}
	return d.dests
}

const maxNamedDests = 100000

func (d *Document) walkNamedDests(node Dict, depth int) {
	if depth > maxStructDepth || len(d.dests) >= maxNamedDests {
		return
	}
	names, _ := d.array(node["Names"])
	for i := 0; i+1 < len(names); i += 2 {
		if name, ok := names[i].asString(); ok {
			d.addNamedDest(name, Dict{"D": names[i+1]}, "D")
		}
	}
	kids, _ := d.array(node["Kids"])
	for _, k := range kids {
		if kid, err := resolveDict(d, k); err == nil {
			d.walkNamedDests(kid, depth+1)
		}
	}
}

// addNamedDest records the page of a named destination. A name that stands for
// another name is left out.
func (d *Document) addNamedDest(name string, holder Dict, key string) {
	dest, err := d.resolveRef(holder[key])
	if err != nil {
		return
	}
	if _, ok := dest.asString(); ok {
		return
	}
	if _, ok := dest.asName(); ok {
		return
	}
	if page := d.destPage(holder, key); page > 0 {
		d.dests[name] = page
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
