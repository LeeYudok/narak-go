// Package odp extracts text, lists, links, tables, images, and speaker notes
// from OpenDocument Presentation (.odp) files. .odp 는 zip + XML 컨테이너로,
// 본문은 content.xml 의 office:presentation 아래 draw:page 에 담긴다.
package odp

import (
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"narak/internal/docir"
)

const maxRepeat = 256

// Document 는 ODP 프레젠테이션의 슬라이드 목록이다.
type Document struct {
	Slides []Slide
}

// Slide 는 한 장의 슬라이드다.
type Slide struct {
	Number int
	Name   string
	Items  []Item
	Notes  string
}

// Item 은 슬라이드 안의 텍스트 문단, 표, 또는 그림이다.
type Item struct {
	Kind      ItemKind
	Text      string     // Kind == ItemParagraph 일 때만 의미 있음
	Rows      [][]string // Kind == ItemTable 일 때만 의미 있음
	MediaPath string     // Kind == ItemImage 일 때 ZIP 내 경로
	Alt       string     // Kind == ItemImage 일 때 대체 텍스트
	RelPath   string     // ConvertFile 추출 후 상대 경로
}

// ItemKind 는 아이템 종류다.
type ItemKind uint8

const (
	// ItemParagraph 는 텍스트 문단이다.
	ItemParagraph ItemKind = iota
	// ItemTable 은 표다.
	ItemTable
	// ItemImage 는 슬라이드 내 그림이다.
	ItemImage
)

// element 는 XML 트리의 한 노드다.
type element struct {
	local string
	name  string // draw:name 속성
	attrs map[string]string
	text  string
	kids  []*element
}

func (e *element) attr(local string) string {
	if e == nil || e.attrs == nil {
		return ""
	}
	return e.attrs[local]
}

func (e *element) attrInt(local string, def int) int {
	v := strings.TrimSpace(e.attr(local))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// parseTree 는 XML 문서를 element 트리로 파싱한다.
func parseTree(r io.Reader) (*element, error) {
	dec := xml.NewDecoder(r)
	root := &element{}
	stack := []*element{root}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			e := &element{local: t.Name.Local}
			if len(t.Attr) > 0 {
				e.attrs = make(map[string]string, len(t.Attr))
				for _, a := range t.Attr {
					e.attrs[a.Name.Local] = a.Value
					if a.Name.Local == "name" {
						e.name = a.Value
					}
				}
			}
			parent := stack[len(stack)-1]
			parent.kids = append(parent.kids, e)
			stack = append(stack, e)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, &element{local: "#text", text: string(t)})
		}
	}
	if len(root.kids) == 0 && root.text == "" {
		return nil, errors.New("odp: content.xml 이 비어 있음")
	}
	return root, nil
}

// Parse 는 content.xml 을 읽어 프레젠테이션 문서로 파싱한다.
func Parse(r io.Reader) (*Document, error) {
	root, err := parseTree(r)
	if err != nil {
		return nil, err
	}
	return buildDocument(root), nil
}

// buildDocument 는 element 트리에서 draw:page 들을 찾아 Document 를 만든다.
func buildDocument(root *element) *Document {
	doc := &Document{}
	for _, page := range findElements(root, "page") {
		s := Slide{Name: page.name}
		collectItems(page, &s)
		doc.Slides = append(doc.Slides, s)
	}
	for i := range doc.Slides {
		doc.Slides[i].Number = i + 1
	}
	return doc
}

// findElements 는 트리에서 local 이름이 일치하는 모든 요소를 반환한다.
func findElements(e *element, local string) []*element {
	var out []*element
	if e == nil {
		return out
	}
	var walk func(n *element)
	walk = func(n *element) {
		if n.local != "#text" && n.local == local {
			out = append(out, n)
		}
		for _, c := range n.kids {
			walk(c)
		}
	}
	walk(e)
	return out
}

// collectItems 는 슬라이드 안의 문단·목록·표·그림·발표자 노트를 수집한다.
func collectItems(page *element, s *Slide) {
	var noteLines []string
	var walk func(n *element, listDepth int)
	walk = func(n *element, listDepth int) {
		switch n.local {
		case "notes":
			for _, frame := range findElements(n, "frame") {
				cls := frame.attr("class")
				if cls == "page" || cls == "page-number" || cls == "header" || cls == "footer" || cls == "date-time" {
					continue
				}
				for _, p := range findElements(frame, "p") {
					if txt := textOf(p); txt != "" {
						noteLines = append(noteLines, txt)
					}
				}
			}
			return
		case "list":
			for _, c := range n.kids {
				walk(c, listDepth+1)
			}
			return
		case "p":
			if text := textOf(n); text != "" {
				if listDepth > 0 {
					text = strings.Repeat("  ", listDepth-1) + "- " + text
				}
				s.Items = append(s.Items, Item{Kind: ItemParagraph, Text: text})
			}
			return
		case "frame":
			if img, ok := frameImage(n); ok {
				s.Items = append(s.Items, img)
			}
			for _, c := range n.kids {
				if c.local != "image" {
					walk(c, listDepth)
				}
			}
			return
		case "table":
			if rows := tableRows(n); len(rows) > 0 {
				s.Items = append(s.Items, Item{Kind: ItemTable, Rows: rows})
			}
			return
		}
		for _, c := range n.kids {
			walk(c, listDepth)
		}
	}
	walk(page, 0)
	s.Notes = strings.Join(noteLines, "\n")
}

func frameImage(frame *element) (Item, bool) {
	var mediaPath, alt string
	for _, c := range frame.kids {
		switch c.local {
		case "image":
			if href := strings.TrimSpace(c.attr("href")); href != "" {
				mediaPath = strings.TrimPrefix(href, "./")
			}
		case "title", "desc":
			if alt == "" {
				alt = strings.TrimSpace(textOf(c))
			}
		}
	}
	if mediaPath == "" {
		return Item{}, false
	}
	if alt == "" {
		alt = strings.TrimSpace(frame.name)
	}
	if alt == "" {
		alt = "image"
	}
	return Item{Kind: ItemImage, MediaPath: mediaPath, Alt: alt}, true
}

// textOf 는 요소와 그 자손의 문자 데이터를 순서대로 합친 문자열을 반환한다.
// tab/line-break/s 는 공백으로, text:a 는 마크다운 링크로 치환한다.
func textOf(e *element) string {
	var b strings.Builder
	var walk func(n *element)
	walk = func(n *element) {
		if n.local == "#text" {
			b.WriteString(n.text)
			return
		}
		switch n.local {
		case "tab", "line-break", "s":
			b.WriteByte(' ')
			return
		case "a":
			href := strings.TrimSpace(n.attr("href"))
			var lb strings.Builder
			for _, c := range n.kids {
				lb.WriteString(textOf(c))
			}
			label := strings.TrimSpace(lb.String())
			if isSafeODPHref(href) && label != "" {
				b.WriteString("[" + label + "](" + docir.URLTarget(href) + ")")
			} else {
				b.WriteString(label)
			}
			return
		}
		b.WriteString(n.text)
		for _, c := range n.kids {
			walk(c)
		}
	}
	walk(e)
	return strings.TrimSpace(b.String())
}

func isSafeODPHref(href string) bool {
	if href == "" || strings.HasPrefix(href, "#") {
		return false
	}
	lower := strings.ToLower(href)
	return !strings.HasPrefix(lower, "javascript:") && !strings.HasPrefix(lower, "vbscript:")
}

type odpCell struct {
	text    string
	colSpan int
	rowSpan int
	covered bool
}

// tableRows 는 table 요소에서 병합·반복 셀을 반영한 행/셀 텍스트를 추출한다.
func tableRows(t *element) [][]string {
	var rawRows [][]odpCell
	for _, tr := range findElements(t, "table-row") {
		var row []odpCell
		nonEmpty := false
		for _, c := range tr.kids {
			if c.local != "table-cell" && c.local != "covered-table-cell" {
				continue
			}
			covered := c.local == "covered-table-cell"
			var parts []string
			if !covered {
				for _, p := range findElements(c, "p") {
					if txt := textOf(p); txt != "" {
						parts = append(parts, txt)
					}
				}
			}
			txt := strings.TrimSpace(strings.Join(parts, " "))
			if txt != "" {
				nonEmpty = true
			}
			rep := c.attrInt("number-columns-repeated", 1)
			if rep < 1 {
				rep = 1
			}
			if rep > maxRepeat {
				rep = maxRepeat
			}
			cs := c.attrInt("number-columns-spanned", 1)
			if cs < 1 {
				cs = 1
			}
			rs := c.attrInt("number-rows-spanned", 1)
			if rs < 1 {
				rs = 1
			}
			for k := 0; k < rep; k++ {
				row = append(row, odpCell{text: txt, colSpan: cs, rowSpan: rs, covered: covered})
			}
		}
		for len(row) > 0 && row[len(row)-1].text == "" && !row[len(row)-1].covered {
			row = row[:len(row)-1]
		}
		if nonEmpty && len(row) > 0 {
			rawRows = append(rawRows, row)
		}
	}
	if len(rawRows) == 0 {
		return nil
	}
	cols := 0
	for _, r := range rawRows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	grid := make([][]string, len(rawRows))
	filled := make([][]bool, len(rawRows))
	for i := range grid {
		grid[i] = make([]string, cols)
		filled[i] = make([]bool, cols)
	}
	for r, row := range rawRows {
		for c, cell := range row {
			if c >= cols {
				break
			}
			if cell.covered {
				continue
			}
			for dr := 0; dr < cell.rowSpan && r+dr < len(rawRows); dr++ {
				for dc := 0; dc < cell.colSpan && c+dc < cols; dc++ {
					if !filled[r+dr][c+dc] || (dr == 0 && dc == 0) {
						grid[r+dr][c+dc] = cell.text
						filled[r+dr][c+dc] = true
					}
				}
			}
		}
	}
	return grid
}
