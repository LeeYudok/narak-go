package html

import (
	"strconv"
	"strings"

	"narak/internal/docir"
)

// ToMarkdown renders HTML bytes into structured Markdown using the pure-Go
// tokenizer. Unlike Decode (which produces plain-text IR for cross-format
// codecs), ToMarkdown preserves Markdown inline emphasis, hyperlinks,
// fenced code languages, horizontal rules, image alt links, merged GFM
// tables, and slide separators.
func ToMarkdown(b []byte) string {
	mb := newMDBuilder(hasSlides(b))
	tz := newTokenizer(b)
	for {
		tok, ok := tz.next()
		if !ok {
			break
		}
		switch tok.kind {
		case tokText:
			mb.text(tok)
		case tokStart:
			mb.start(tok)
		case tokEnd:
			mb.end(tok.name)
		}
	}
	mb.finish()
	return mb.render()
}

type mdInlineKind uint8

const (
	mdInlineNone mdInlineKind = iota
	mdInlineBold
	mdInlineItalic
	mdInlineStrike
	mdInlineCode
	mdInlineLink
)

type mdFrame struct {
	name    string
	skip    bool
	page    bool
	heading bool
	pre     bool
	list    bool
	item    bool
	quote   bool
	table   bool
	flat    bool
	row     bool
	cell    bool
	inline  mdInlineKind
	href    string
	buf     strings.Builder
}

type mdSection struct {
	blocks []string
}

type mdBuilder struct {
	sections []mdSection
	slides   bool
	inSlide  int
	haveSec  bool
	stack    []*mdFrame
	buf      strings.Builder
	skip     int
	heading  int
	pre      int
	preLang  string
	inCode   int
	lists    []listState
	items    int
	marker   string
	quote    int
	tables   []*tableBuf
	flat     int
}

func newMDBuilder(slides bool) *mdBuilder { return &mdBuilder{slides: slides} }

func (b *mdBuilder) dropping() bool { return b.slides && b.inSlide == 0 }

func (b *mdBuilder) section() *mdSection {
	if !b.haveSec {
		b.sections = append(b.sections, mdSection{})
		b.haveSec = true
	}
	return &b.sections[len(b.sections)-1]
}

func (b *mdBuilder) table() *tableBuf {
	if len(b.tables) == 0 {
		return nil
	}
	return b.tables[len(b.tables)-1]
}

func (b *mdBuilder) openCell() *cellBuf {
	if t := b.table(); t != nil {
		return t.open
	}
	return nil
}

func (b *mdBuilder) activeInline() *mdFrame {
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i].inline != mdInlineNone {
			return b.stack[i]
		}
	}
	return nil
}

func (b *mdBuilder) writeRaw(s string) {
	if f := b.activeInline(); f != nil {
		f.buf.WriteString(s)
		return
	}
	if c := b.openCell(); c != nil {
		c.text.WriteString(s)
		return
	}
	b.buf.WriteString(s)
}

func (b *mdBuilder) text(tok token) {
	if b.skip > 0 || b.dropping() || tok.name != "" {
		return
	}
	b.writeRaw(tok.text)
}

func (b *mdBuilder) lineBreak() {
	if f := b.activeInline(); f != nil {
		f.buf.WriteByte('\n')
		return
	}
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

func (b *mdBuilder) start(tok token) {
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
	f := &mdFrame{name: name}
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
		b.sections = append(b.sections, mdSection{})
		b.haveSec = true
	}
	if blockElements[name] {
		if b.openCell() != nil {
			b.cellBlock(f, tok)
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
		b.preLang = codeLang(tok)
	case "code":
		if b.pre > 0 {
			if b.preLang == "" {
				b.preLang = codeLang(tok)
			}
		} else {
			f.inline = mdInlineCode
			b.inCode++
		}
	case "b", "strong":
		if b.pre == 0 && b.inCode == 0 {
			f.inline = mdInlineBold
		}
	case "i", "em":
		if b.pre == 0 && b.inCode == 0 {
			f.inline = mdInlineItalic
		}
	case "s", "del", "strike":
		if b.pre == 0 && b.inCode == 0 {
			f.inline = mdInlineStrike
		}
	case "a":
		if b.pre == 0 && b.inCode == 0 {
			f.inline = mdInlineLink
			if href, ok := tok.attr("href"); ok {
				f.href = strings.TrimSpace(href)
			}
		}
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

func (b *mdBuilder) cellBlock(f *mdFrame, tok token) {
	switch tok.name {
	case "table":
		f.flat = true
		b.flat++
	case "tr":
		if b.flat > 0 {
			b.lineBreak()
			return
		}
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

func (b *mdBuilder) void(tok token) {
	if b.skip > 0 || b.dropping() {
		return
	}
	switch tok.name {
	case "br":
		b.lineBreak()
	case "hr":
		if b.openCell() == nil {
			b.flush()
			sec := b.section()
			sec.blocks = append(sec.blocks, "---")
		}
	case "img":
		if isHidden(tok) {
			return
		}
		alt, _ := tok.attr("alt")
		alt = sanitizeMDAlt(collapse(alt))
		if alt == "" {
			return
		}
		src, _ := tok.attr("src")
		src = strings.TrimSpace(src)
		if src == "" || strings.HasPrefix(strings.ToLower(src), "data:") || strings.HasPrefix(strings.ToLower(src), "javascript:") {
			src = "image"
		}
		mdImg := "![" + alt + "](" + docir.URLTarget(src) + ")"
		if b.openCell() != nil || b.activeInline() != nil {
			b.writeRaw(mdImg)
			return
		}
		b.flush()
		sec := b.section()
		sec.blocks = append(sec.blocks, mdImg)
	}
}

func (b *mdBuilder) end(name string) {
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

func (b *mdBuilder) open(name string) bool {
	for _, f := range b.stack {
		if f.name == name {
			return true
		}
	}
	return false
}

func (b *mdBuilder) popTo(name string) {
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i].name == name {
			for len(b.stack) > i {
				b.pop()
			}
			return
		}
	}
}

func (b *mdBuilder) pop() {
	f := b.stack[len(b.stack)-1]
	b.stack = b.stack[:len(b.stack)-1]
	if f.skip {
		b.skip--
		return
	}
	if b.skip > 0 {
		return
	}
	if f.inline != mdInlineNone {
		if f.inline == mdInlineCode {
			b.inCode--
		}
		rendered := formatInline(f.inline, f.buf.String(), f.href)
		if rendered != "" {
			b.writeRaw(rendered)
		}
		return
	}
	inCell := b.openCell() != nil
	if blockElements[f.name] && !f.cell && !f.table && !f.row {
		if inCell {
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
		if b.pre == 0 {
			b.preLang = ""
		}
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

func (b *mdBuilder) endTable() {
	t := b.table()
	b.tables = b.tables[:len(b.tables)-1]
	b.flush()
	tbl, ok := t.build()
	if !ok || b.dropping() {
		return
	}
	md := renderMDTable(tbl)
	if md == "" {
		return
	}
	sec := b.section()
	sec.blocks = append(sec.blocks, md)
}

func (b *mdBuilder) flush() {
	raw := b.buf.String()
	b.buf.Reset()
	if b.dropping() {
		return
	}
	var block string
	if b.pre > 0 && b.heading == 0 {
		code := strings.Trim(strings.ReplaceAll(raw, "\u00a0", " "), "\r\n")
		if strings.TrimSpace(code) == "" {
			return
		}
		fence := "```"
		for strings.Contains(code, fence) {
			fence += "`"
		}
		block = fence + b.preLang + "\n" + code + "\n" + fence
	} else {
		text := collapse(raw)
		if text == "" {
			return
		}
		switch {
		case b.heading > 0:
			block = strings.Repeat("#", b.heading) + " " + text
		case b.items > 0:
			level := len(b.lists) - 1
			if level < 0 {
				level = 0
			}
			if level > docir.MaxListLevel {
				level = docir.MaxListLevel
			}
			block = strings.Repeat("  ", level) + b.marker + text
		case b.quote > 0:
			lines := strings.Split(text, "\n")
			for i, l := range lines {
				lines[i] = "> " + l
			}
			block = strings.Join(lines, "\n")
		default:
			block = text
		}
	}
	sec := b.section()
	sec.blocks = append(sec.blocks, block)
}

func (b *mdBuilder) finish() {
	for len(b.stack) > 0 {
		b.pop()
	}
	for len(b.tables) > 0 {
		b.endTable()
	}
	b.flush()
}

func (b *mdBuilder) render() string {
	var parts []string
	for _, sec := range b.sections {
		if len(sec.blocks) == 0 {
			continue
		}
		parts = append(parts, strings.Join(sec.blocks, "\n\n"))
	}
	if len(parts) == 0 {
		return ""
	}
	if b.slides && len(parts) > 1 {
		return strings.Join(parts, "\n\n---\n\n")
	}
	return strings.Join(parts, "\n\n")
}

func formatInline(kind mdInlineKind, raw, href string) string {
	if kind == mdInlineCode {
		code := strings.TrimSpace(raw)
		if code == "" {
			return ""
		}
		tick := "`"
		for strings.Contains(code, tick) {
			tick += "`"
		}
		if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") {
			return tick + " " + code + " " + tick
		}
		return tick + code + tick
	}
	lead, core, trail := splitOuterSpaces(raw)
	if core == "" {
		return lead + trail
	}
	switch kind {
	case mdInlineBold:
		return lead + "**" + core + "**" + trail
	case mdInlineItalic:
		return lead + "*" + core + "*" + trail
	case mdInlineStrike:
		return lead + "~~" + core + "~~" + trail
	case mdInlineLink:
		if isSafeHref(href) {
			return lead + "[" + core + "](" + docir.URLTarget(href) + ")" + trail
		}
		return lead + core + trail
	default:
		return raw
	}
}

func splitOuterSpaces(s string) (lead, core, trail string) {
	trimmedLeft := strings.TrimLeft(s, " \t\r\n")
	if len(trimmedLeft) < len(s) {
		lead = " "
	}
	trimmed := strings.TrimRight(trimmedLeft, " \t\r\n")
	if len(trimmed) < len(trimmedLeft) {
		trail = " "
	}
	return lead, trimmed, trail
}

func isSafeHref(href string) bool {
	if href == "" || strings.HasPrefix(href, "#") {
		return false
	}
	lower := strings.ToLower(href)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") || strings.HasPrefix(lower, "data:") {
		return false
	}
	return true
}

func codeLang(tok token) string {
	cls, ok := tok.attr("class")
	if !ok {
		return ""
	}
	for _, c := range strings.Fields(cls) {
		if lang, ok := strings.CutPrefix(c, "language-"); ok && lang != "" {
			return lang
		}
		if lang, ok := strings.CutPrefix(c, "lang-"); ok && lang != "" {
			return lang
		}
	}
	return ""
}

func sanitizeMDAlt(s string) string {
	s = strings.ReplaceAll(s, "[", " ")
	s = strings.ReplaceAll(s, "]", " ")
	return strings.TrimSpace(s)
}

func renderMDTable(t *docir.Table) string {
	if t.Rows == 0 || t.Cols == 0 {
		return ""
	}
	grid := make([][]string, t.Rows)
	for r := range grid {
		grid[r] = make([]string, t.Cols)
	}
	for _, c := range t.Cells {
		rs := c.RowSpan
		if rs < 1 {
			rs = 1
		}
		cs := c.ColSpan
		if cs < 1 {
			cs = 1
		}
		txt := escapeHTMLMDCell(c.Text)
		for rr := c.Row; rr < c.Row+rs && rr < t.Rows; rr++ {
			for cc := c.Col; cc < c.Col+cs && cc < t.Cols; cc++ {
				if rr >= 0 && cc >= 0 {
					grid[rr][cc] = txt
				}
			}
		}
	}
	var b strings.Builder
	for r := 0; r < t.Rows; r++ {
		b.WriteByte('|')
		b.WriteString(strings.Join(grid[r], "|"))
		b.WriteByte('|')
		if r == 0 {
			b.WriteByte('\n')
			b.WriteByte('|')
			for c := 0; c < t.Cols; c++ {
				b.WriteString("---|")
			}
		}
		if r < t.Rows-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func escapeHTMLMDCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return strings.TrimSpace(s)
}
