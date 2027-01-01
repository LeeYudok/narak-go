// Package html reads HTML documents (slide decks, reports, saved web pages)
// into the Document IR. It is a reader only.
//
// The reader follows reading order and keeps the structure a document format
// can carry: headings, paragraphs, lists, quotes, code blocks, tables with
// merged cells and inline data: images. It does not evaluate CSS layout or
// scripts. Script, style, form controls, SVG and hidden elements are skipped.
//
// A document whose outermost elements carry class "slide" or "deck-slide" is
// a deck: each
// slide becomes one Section, even when hidden (inactive slides), and content
// outside the slides (navigation, toolbars) is dropped. Any other document becomes a single Section.
package html

import (
	"strconv"
	"strings"
	"unicode"

	"narak/internal/docir"
)

// blockElements 는 앞뒤로 문단을 끊는 요소다.
var blockElements = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "body": true, "center": true,
	"dd": true, "details": true, "dialog": true, "dir": true, "div": true, "dl": true, "dt": true,
	"fieldset": true, "figcaption": true, "figure": true, "footer": true, "form": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "header": true,
	"hgroup": true, "hr": true, "li": true, "main": true, "menu": true, "nav": true, "ol": true,
	"p": true, "pre": true, "section": true, "summary": true, "table": true, "tbody": true,
	"thead": true, "tfoot": true, "tr": true, "td": true, "th": true, "caption": true, "ul": true,
	"legend": true, "html": true,
}

// skipElements 는 안의 글자를 문서 내용으로 보지 않는 요소다.
var skipElements = map[string]bool{
	"head": true, "script": true, "style": true, "noscript": true, "template": true, "svg": true,
	"math": true, "canvas": true, "select": true, "button": true, "iframe": true, "object": true,
	"embed": true, "audio": true, "video": true, "textarea": true, "input": true, "datalist": true,
	"noembed": true, "noframes": true, "xmp": true, "plaintext": true, "map": true, "dialog": true,
}

// headElements 는 <head> 안에 올 수 있는 요소다. 다른 요소가 나오면 head 가 끝난 것이다.
var headElements = map[string]bool{
	"head": true, "title": true, "meta": true, "link": true, "style": true, "script": true,
	"base": true, "noscript": true, "template": true,
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

// pxToHWP 는 CSS px 을 HWPUNIT(1/7200 인치)으로 바꾼다. 1px = 1/96 인치.
const pxToHWP = 75

// maxSpan 은 표 칸 병합 수의 상한이다. 깨진 문서가 거대한 격자를 만들지 않게 한다.
const maxSpan = 1000

// Decode 는 HTML 바이트를 Document IR 로 읽는다.
func Decode(b []byte) (*docir.Document, error) {
	bd := newBuilder(hasSlides(b))
	tz := newTokenizer(b)
	for {
		tok, ok := tz.next()
		if !ok {
			break
		}
		switch tok.kind {
		case tokText:
			bd.text(tok)
		case tokStart:
			bd.start(tok)
		case tokEnd:
			bd.end(tok.name)
		}
	}
	bd.finish()
	return &bd.doc, nil
}

// hasSlides 는 문서가 슬라이드 덱인지 본다. 덱은 글자 대부분이 슬라이드 안에 있다.
// 본문 중간에 사진 넘기개(class="carousel slide")를 둔 보통 쪽은 덱이 아니다.
func hasSlides(b []byte) bool {
	type element struct {
		name        string
		slide, skip bool
	}
	var stack []element
	slides, skips, inside, outside := 0, 0, 0, 0
	found := false
	pop := func() {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.slide {
			slides--
		}
		if top.skip {
			skips--
		}
	}
	tz := newTokenizer(b)
	for {
		tok, ok := tz.next()
		if !ok {
			return found && inside >= outside
		}
		switch tok.kind {
		case tokText:
			n := len(strings.Join(strings.Fields(tok.text), ""))
			if slides > 0 {
				inside += n
			} else if skips == 0 {
				outside += n
			}
		case tokStart:
			if voidElements[tok.name] || tok.self {
				continue
			}
			e := element{name: tok.name, slide: isSlide(tok)}
			e.skip = skipElements[tok.name] || tok.name == "title" || isHidden(tok) && !e.slide
			if e.slide {
				found = true
				slides++
			}
			if e.skip {
				skips++
			}
			stack = append(stack, e)
		case tokEnd:
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].name == tok.name {
					for len(stack) > i {
						pop()
					}
					break
				}
			}
		}
	}
}

// isSlide 는 슬라이드 한 장을 감싼 요소인지 본다. 편집기가 저장한 덱은 바깥에
// deck-slide, 안에 slide 를 둔다. 가장 바깥 것만 한 장으로 센다.
func isSlide(tok token) bool { return hasClass(tok, "slide") || hasClass(tok, "deck-slide") }

func hasClass(tok token, name string) bool {
	cls, ok := tok.attr("class")
	if !ok {
		return false
	}
	for _, c := range strings.Fields(cls) {
		if c == name {
			return true
		}
	}
	return false
}

// isHidden 은 hidden·aria-hidden·인라인 display:none 으로 감춘 요소인지 본다.
func isHidden(tok token) bool {
	if _, ok := tok.attr("hidden"); ok {
		return true
	}
	if v, ok := tok.attr("aria-hidden"); ok && strings.EqualFold(strings.TrimSpace(v), "true") {
		return true
	}
	style, ok := tok.attr("style")
	if !ok {
		return false
	}
	compact := strings.ToLower(strings.Join(strings.Fields(style), ""))
	return strings.Contains(compact, "display:none") || strings.Contains(compact, "visibility:hidden")
}

// frame 은 열린 요소 하나와, 닫힐 때 되돌릴 상태다.
type frame struct {
	name    string
	skip    bool
	page    bool
	heading bool
	pre     bool
	list    bool
	item    bool
	quote   bool
	table   bool
	flat    bool // 칸 안에 든 표: 글자만 바깥 칸에 붙인다
	row     bool
	cell    bool
}

type listState struct {
	ordered bool
	next    int
}

type cellBuf struct {
	rowSpan int
	colSpan int
	text    strings.Builder
}

type tableBuf struct {
	rows    [][]*cellBuf
	open    *cellBuf
	rowOpen bool
}

type builder struct {
	doc      docir.Document
	slides   bool
	inSlide  int
	haveSec  bool
	stack    []frame
	buf      strings.Builder
	skip     int
	heading  int
	pre      int
	lists    []listState
	items    int
	marker   string
	quote    int
	tables   []*tableBuf
	flat     int
	gotTitle bool
}

func newBuilder(slides bool) *builder { return &builder{slides: slides} }

// dropping 은 슬라이드 덱에서 슬라이드 바깥에 있는지 본다(덱 자체 화면 요소).
func (b *builder) dropping() bool { return b.slides && b.inSlide == 0 }

func (b *builder) section() *docir.Section {
	if !b.haveSec {
		b.doc.Sections = append(b.doc.Sections, docir.Section{})
		b.haveSec = true
	}
	return &b.doc.Sections[len(b.doc.Sections)-1]
}

func (b *builder) table() *tableBuf {
	if len(b.tables) == 0 {
		return nil
	}
	return b.tables[len(b.tables)-1]
}

func (b *builder) openCell() *cellBuf {
	if t := b.table(); t != nil {
		return t.open
	}
	return nil
}

func (b *builder) text(tok token) {
	if tok.name == "title" {
		if !b.gotTitle {
			b.doc.Title = collapse(tok.text)
			b.gotTitle = true
		}
		return
	}
	if b.skip > 0 || b.dropping() || tok.name != "" {
		return
	}
	if c := b.openCell(); c != nil {
		c.text.WriteString(tok.text)
		return
	}
	b.buf.WriteString(tok.text)
}

// lineBreak 는 문단 안 줄바꿈(<br>)이나 칸 안 블록 경계를 넣는다.
func (b *builder) lineBreak() {
	if c := b.openCell(); c != nil {
		c.text.WriteByte('\n')
		return
	}
	if b.pre > 0 {
		b.buf.WriteByte('\n')
		return
	}
	b.flush()
}

func (b *builder) start(tok token) {
	name := tok.name
	if name == "body" || (!headElements[name] && b.open("head")) {
		b.popTo("head")
	}
	if voidElements[name] {
		b.void(tok)
		return
	}
	if tok.self {
		return
	}
	f := frame{name: name}
	slide := b.slides && b.inSlide == 0 && b.skip == 0 && isSlide(tok)
	if skipElements[name] || (isHidden(tok) && !slide) {
		f.skip = true
		b.skip++
		b.stack = append(b.stack, f)
		return
	}
	if b.skip > 0 {
		b.stack = append(b.stack, f)
		return
	}
	if slide {
		b.flush()
		f.page = true
		b.inSlide++
		// 빈 슬라이드도 한 장으로 남긴다.
		b.doc.Sections = append(b.doc.Sections, docir.Section{})
		b.haveSec = true
	}
	if blockElements[name] {
		if b.openCell() != nil {
			b.cellBlock(&f, tok)
			b.stack = append(b.stack, f)
			return
		}
		b.flush()
	}
	switch name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		f.heading = true
		b.heading = int(name[1] - '0')
	case "pre":
		f.pre = true
		b.pre++
	case "ul", "ol", "menu", "dir":
		f.list = true
		st := listState{ordered: name == "ol", next: 1}
		if v, ok := tok.attr("start"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				st.next = n
			}
		}
		b.lists = append(b.lists, st)
	case "li":
		f.item = true
		b.items++
		b.marker = "- "
		if n := len(b.lists); n > 0 && b.lists[n-1].ordered {
			b.marker = strconv.Itoa(b.lists[n-1].next) + ". "
			b.lists[n-1].next++
		}
	case "blockquote":
		f.quote = true
		b.quote++
	case "table":
		f.table = true
		b.tables = append(b.tables, &tableBuf{})
	case "tr":
		if t := b.table(); t != nil {
			f.row = true
			t.startRow()
		}
	case "td", "th":
		if t := b.table(); t != nil {
			f.cell = true
			t.startCell(span(tok, "rowspan"), span(tok, "colspan"))
		}
	}
	b.stack = append(b.stack, f)
}

// cellBlock 은 표 칸 안의 블록 요소를 처리한다. 칸 안 문단은 줄바꿈으로, 칸 안 표는
// 글자만 바깥 칸에 이어 붙인다.
func (b *builder) cellBlock(f *frame, tok token) {
	switch tok.name {
	case "table":
		f.flat = true
		b.flat++
	case "tr":
		if b.flat > 0 {
			b.lineBreak()
			return
		}
		// </td></tr> 를 생략한 표: 칸을 닫고 새 행을 연다.
		f.row = true
		b.table().startRow()
	case "td", "th":
		if b.flat > 0 {
			b.openCell().text.WriteByte(' ')
			return
		}
		f.cell = true
		b.table().startCell(span(tok, "rowspan"), span(tok, "colspan"))
	default:
		b.lineBreak()
	}
}

func (b *builder) void(tok token) {
	if b.skip > 0 || b.dropping() {
		return
	}
	switch tok.name {
	case "br":
		b.lineBreak()
	case "hr":
		if b.openCell() == nil {
			b.flush()
		}
	case "img":
		b.image(tok)
	}
}

func (b *builder) image(tok token) {
	if b.openCell() != nil || isHidden(tok) {
		return
	}
	src, _ := tok.attr("src")
	format, data, ok := dataImage(src)
	if !ok {
		return
	}
	b.flush()
	img := &docir.Image{Format: format, Data: data}
	w, wok := pxAttr(tok, "width")
	h, hok := pxAttr(tok, "height")
	if wok && hok {
		img.Width, img.Height = w*pxToHWP, h*pxToHWP
	}
	sec := b.section()
	sec.Blocks = append(sec.Blocks, docir.Block{Image: img})
}

func (b *builder) end(name string) {
	idx := -1
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i].name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		if name == "br" && b.skip == 0 && !b.dropping() {
			b.lineBreak()
		}
		return
	}
	for len(b.stack) > idx {
		b.pop()
	}
}

func (b *builder) open(name string) bool {
	for _, f := range b.stack {
		if f.name == name {
			return true
		}
	}
	return false
}

func (b *builder) popTo(name string) {
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i].name == name {
			for len(b.stack) > i {
				b.pop()
			}
			return
		}
	}
}

// pop 은 맨 위 요소를 닫고 그 요소가 바꾼 상태를 되돌린다.
func (b *builder) pop() {
	f := b.stack[len(b.stack)-1]
	b.stack = b.stack[:len(b.stack)-1]
	if f.skip {
		b.skip--
		return
	}
	if b.skip > 0 {
		return
	}
	inCell := b.openCell() != nil
	if blockElements[f.name] && !f.cell && !f.table && !f.row {
		if inCell {
			// 칸 안 표의 칸 끝은 공백으로 이미 나눴다. 그 밖의 블록 끝은 줄바꿈.
			flatCell := b.flat > 0 && (f.name == "td" || f.name == "th")
			if !f.flat && !flatCell {
				b.lineBreak()
			}
		} else {
			b.flush()
		}
	}
	switch {
	case f.heading:
		b.heading = 0
	case f.pre:
		b.pre--
	case f.list:
		b.lists = b.lists[:len(b.lists)-1]
	case f.item:
		b.items--
	case f.quote:
		b.quote--
	case f.flat:
		b.flat--
	case f.table:
		b.endTable()
	case f.row:
		if t := b.table(); t != nil {
			t.closeCell()
			t.rowOpen = false
		}
	case f.cell:
		if t := b.table(); t != nil {
			t.closeCell()
		}
	}
	if f.page {
		b.flush()
		b.inSlide--
	}
}

func (b *builder) endTable() {
	t := b.table()
	b.tables = b.tables[:len(b.tables)-1]
	b.flush()
	tbl, ok := t.build()
	if !ok || b.dropping() {
		return
	}
	sec := b.section()
	sec.Blocks = append(sec.Blocks, docir.Block{Table: tbl})
}

// flush 는 모은 글자를 지금 상태(제목·목록·인용·코드)의 문단 하나로 낸다.
func (b *builder) flush() {
	raw := b.buf.String()
	b.buf.Reset()
	if b.dropping() {
		return
	}
	var text string
	if b.pre > 0 && b.heading == 0 {
		text = strings.Trim(strings.ReplaceAll(raw, " ", " "), "\r\n")
		if strings.TrimSpace(text) == "" {
			return
		}
	} else {
		text = collapse(raw)
		if text == "" {
			return
		}
	}
	p := &docir.Paragraph{Text: text}
	switch {
	case b.heading > 0:
		p.Heading = b.heading
	case b.pre > 0:
		p.Kind = docir.ParaCode
	case b.items > 0:
		p.Kind = docir.ParaList
		p.Level = len(b.lists) - 1
		if p.Level < 0 {
			p.Level = 0
		}
		if p.Level > docir.MaxListLevel {
			p.Level = docir.MaxListLevel
		}
		p.Text = b.marker + text
	case b.quote > 0:
		p.Kind = docir.ParaQuote
	}
	sec := b.section()
	sec.Blocks = append(sec.Blocks, docir.Block{Paragraph: p})
}

func (b *builder) finish() {
	for len(b.stack) > 0 {
		b.pop()
	}
	for len(b.tables) > 0 {
		b.endTable()
	}
	b.flush()
	if len(b.doc.Sections) == 0 {
		b.doc.Sections = []docir.Section{{}}
	}
}

func (t *tableBuf) startRow() {
	t.closeCell()
	t.rows = append(t.rows, nil)
	t.rowOpen = true
}

func (t *tableBuf) startCell(rowSpan, colSpan int) {
	if !t.rowOpen || len(t.rows) == 0 {
		t.startRow()
	}
	t.closeCell()
	c := &cellBuf{rowSpan: rowSpan, colSpan: colSpan}
	last := len(t.rows) - 1
	t.rows[last] = append(t.rows[last], c)
	t.open = c
}

func (t *tableBuf) closeCell() { t.open = nil }

// build 는 행·칸 목록을 병합을 반영한 격자로 바꾼다. 빈 표면 ok=false.
func (t *tableBuf) build() (*docir.Table, bool) {
	rows := make([][]*cellBuf, 0, len(t.rows))
	for _, r := range t.rows {
		if len(r) > 0 {
			rows = append(rows, r)
		}
	}
	nRows := len(rows)
	if nRows == 0 {
		return &docir.Table{}, false
	}
	occupied := make([][]bool, nRows)
	tbl := &docir.Table{Rows: nRows}
	hasText := false
	for r, row := range rows {
		col := 0
		for _, c := range row {
			for col < len(occupied[r]) && occupied[r][col] {
				col++
			}
			rs := c.rowSpan
			if rs <= 0 || r+rs > nRows {
				rs = nRows - r
			}
			cs := c.colSpan
			if cs <= 0 {
				cs = 1
			}
			for rr := r; rr < r+rs; rr++ {
				for len(occupied[rr]) < col+cs {
					occupied[rr] = append(occupied[rr], false)
				}
				for cc := col; cc < col+cs; cc++ {
					occupied[rr][cc] = true
				}
			}
			text := cellText(c.text.String())
			if text != "" {
				hasText = true
			}
			tbl.Cells = append(tbl.Cells, docir.Cell{Row: r, Col: col, RowSpan: rs, ColSpan: cs, Text: text})
			col += cs
			if col > tbl.Cols {
				tbl.Cols = col
			}
		}
	}
	return tbl, hasText
}

// cellText 는 칸 글자를 줄마다 공백 정리하고 빈 줄을 뺀 뒤 줄바꿈으로 잇는다.
func cellText(raw string) string {
	var lines []string
	for _, l := range strings.Split(raw, "\n") {
		if s := collapse(l); s != "" {
			lines = append(lines, s)
		}
	}
	return strings.Join(lines, "\n")
}

func span(tok token, key string) int {
	v, ok := tok.attr(key)
	if !ok {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 1
	}
	if n > maxSpan {
		return maxSpan
	}
	return n
}

// pxAttr 는 width="120" 같은 px 크기 속성을 읽는다. % 등 다른 단위는 받지 않는다.
func pxAttr(tok token, key string) (uint32, bool) {
	v, ok := tok.attr(key)
	if !ok {
		return 0, false
	}
	v = strings.TrimSuffix(strings.TrimSpace(v), "px")
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n <= 0 || n > 20000 {
		return 0, false
	}
	return uint32(n + 0.5), true
}

// collapse 는 HTML 공백 규칙대로 공백 덩어리를 한 칸으로 줄이고 앞뒤를 자른다.
func collapse(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if r == 0xA0 || unicode.IsSpace(r) {
			space = true
			continue
		}
		if r == 0xAD || r == 0x200B || unicode.IsControl(r) {
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}
