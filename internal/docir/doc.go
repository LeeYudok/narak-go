// Package hwpdoc defines the common Intermediate Representation (IR) shared
// across HWP family formats (.hwpx, .hwpml, .hwp) and provides deterministic
// Markdown conversion plus PAE round-trip verification helpers.
package docir

import (
	"bytes"
	"fmt"
	"strings"
)

// Document is the format-agnostic IR for an HWP-family document.
type Document struct {
	Title      string
	Sections   []Section
	Numberings []NumberingDef // optional document-level numbering definitions (1-based IDs)
	Bullets    []BulletDef    // optional document-level bullet definitions (1-based IDs)
	Tabs       []TabDef       // optional document-level non-default tab definitions (1-based IDs)
}

// Section represents one section (e.g. section0) in a document.
type Section struct {
	Name       string
	PageDef    *PageDef       // optional page layout and margins
	Header     string         // optional running header text (legacy single plain BOTH header)
	Footer     string         // optional running footer text (legacy single plain BOTH footer)
	Headers    []HeaderFooter // optional running headers scoped by applyPageType with styled paragraphs
	Footers    []HeaderFooter // optional running footers scoped by applyPageType with styled paragraphs
	PageNum    bool           // true if section displays page numbers
	PageNumDef *PageNumDef    // optional non-default page-number placement/format (nil = default when PageNum is true)
	OutlineID  int            // optional 1-based NumberingDef ID for outline paragraphs (0 = none)
	Blocks     []Block
}

// PageHiding records per-page element visibility suppression flags attached
// to a block on that page.
type PageHiding struct {
	HideHeader     bool
	HideFooter     bool
	HideMasterPage bool
	HideBorder     bool
	HideFill       bool
	HidePageNum    bool
}

// PageNumDef describes automatic page-number placement and formatting.
type PageNumDef struct {
	Pos      string // lowercase e.g. "bottom_center", "top_right", "bottom_outside"
	Format   string // lowercase e.g. "digit", "roman_capital", "roman_small"
	SideChar string // optional side decorator e.g. "-"
}

// AutoNum describes an inline automatic numbering field (e.g. page number).
type AutoNum struct {
	Num        int    // display/start number attribute (e.g. 1)
	NumType    string // lowercase e.g. "page", "footnote", "endnote", "picture", "table", "equation"
	Format     string // lowercase e.g. "digit", "roman_capital"
	UserChar   string
	PrefixChar string
	SuffixChar string
	Supscript  bool
}

// HeaderFooter describes one running header or footer scoped to an applyPageType
// ("both", "even", or "odd") with its styled paragraphs.
type HeaderFooter struct {
	ApplyPage  string      // "", "both", "even", "odd"
	Paragraphs []Paragraph // styled paragraphs inside the header/footer
}

// PageDef describes section page dimensions and margins in HWPUNIT (1/7200 inch).
// Zero values mean default A4 portrait layout.
type PageDef struct {
	Width        uint32 // e.g. 59528 (A4 210mm)
	Height       uint32 // e.g. 84188 (A4 297mm)
	MarginLeft   uint32 // e.g. 8504 (30mm)
	MarginRight  uint32 // e.g. 8504 (30mm)
	MarginTop    uint32 // e.g. 5668 (20mm)
	MarginBottom uint32 // e.g. 4252 (15mm)
	HeaderMargin uint32 // e.g. 4252 (15mm)
	FooterMargin uint32 // e.g. 4252 (15mm)
	Landscape    bool
}

// Block is a Paragraph, Table, or Image in document order. PageBreak and
// ColumnBreak start the block on a new page or column.
type Block struct {
	Paragraph   *Paragraph
	Table       *Table
	Image       *Image
	PageBreak   bool
	ColumnBreak bool
	PageHiding  *PageHiding // optional per-page visibility suppression flags
}

// Image holds an embedded binary image block.
type Image struct {
	ID             string     // optional logical ID (e.g. "image1")
	Format         string     // lowercase extension: "png", "jpg", "bmp", "gif"
	Data           []byte     // raw image bytes
	Width          uint32     // optional width in HWPUNIT (0 = auto)
	Height         uint32     // optional height in HWPUNIT (0 = auto)
	ParaStyle      *ParaStyle // optional enclosing paragraph style
	CharStyle      *CharStyle // optional anchor run character style
	InlineWithPrev bool       // anchored in the same paragraph as the preceding table/image
	InlineSep      string     // optional inline separator text before this object when InlineWithPrev
}

// Paragraph holds a single body paragraph with optional character and
// paragraph styling. Nil style pointers mean default document styling.
// When Runs is non-empty, it carries per-run CharStyle spans while Text
// holds the full concatenated paragraph text for format-agnostic consumers.
type Paragraph struct {
	Text      string
	Heading   int        // 0 = normal paragraph, 1..6 = heading level
	Kind      ParaKind   // body, list item, quote or code block
	Level     int        // list nesting depth from 0; only for ParaList
	Lang      string     // code fence info string; only for ParaCode. A hint: Equal ignores it
	CharStyle *CharStyle // optional default/whole-paragraph character style
	ParaStyle *ParaStyle // optional paragraph style
	Runs      []TextRun  // optional run-level styled spans
	// Blank marks an intentionally empty paragraph, such as an empty line
	// that holds space on the page. Normalize drops other empty paragraphs
	// and sets Blank exactly when the normalized Text is empty.
	Blank bool
}

// ParaKind tells what role a paragraph plays. Codecs that have no matching
// construct write the paragraph as body text.
type ParaKind int

const (
	// ParaBody is an ordinary paragraph or a heading (see Paragraph.Heading).
	ParaBody ParaKind = iota
	// ParaList is one list item. Text keeps its marker ("- ", "1. ") so
	// codecs without list support still show it.
	ParaList
	// ParaQuote is a block quote line. Text has no "> " marker.
	ParaQuote
	// ParaCode is a whole code block. Text keeps its lines, joined with
	// "\n", and its leading indentation.
	ParaCode
)

// MaxListLevel is the deepest list nesting the IR keeps; deeper items are
// clamped to it.
const MaxListLevel = 3

// TextRun is a styled text span (or inline auto-number) within a Paragraph.
type TextRun struct {
	Text      string
	CharStyle *CharStyle
	AutoNum   *AutoNum // optional inline automatic number (e.g. page number in header/footer)
}

// CharStyle describes character-level formatting.
type CharStyle struct {
	Font      string  // e.g. "함초롬바탕", "맑은 고딕"
	SizePt    float64 // e.g. 10.0, 16.0 (0 = default)
	Bold      bool
	Italic    bool
	Underline bool
	Color     string // hex RGB e.g. "#000000" ("" = default)
	Spacing   int    // letter spacing in percent of the font size, e.g. -5 (0 = default)
	Ratio     int    // horizontal width ratio in percent, e.g. 95 (0 = 100% default)
	Shade     string // shade (highlight) hex RGB e.g. "#EEEEEE" ("" = none)
}

// ParaStyle describes paragraph-level layout formatting.
type ParaStyle struct {
	Align           string // "", "left", "center", "right", "justify", "distribute"
	LineSpacingType string // "", "fixed", "between", "at_least" ("" = percent)
	LineSpacing     int    // percent (e.g. 160) when LineSpacingType=="", else HWPUNIT
	MarginLeft      int    // left margin in HWPUNIT (0 = default)
	MarginRight     int    // right margin in HWPUNIT (0 = default)
	Indent          int    // first-line indent in HWPUNIT; negative is hanging indent (0 = default)
	SpaceBefore     int    // spacing above paragraph in HWPUNIT (0 = default)
	SpaceAfter      int    // spacing below paragraph in HWPUNIT (0 = default)
	Condense        int    // letter-width condensation in percent, e.g. 20 (0 = default)
	HeadType        string // "", "outline", "number", "bullet" ("" = none)
	HeadID          int    // 1-based NumberingDef or BulletDef ID (0 = none or section outline)
	HeadLevel       int    // 0-based heading/list level (0..9)
	TabID           int    // 1-based TabDef ID (0 = default tabPr 0)
	BreakLatin      string // "", "break_word", "hyphenation" ("" = keep_word default)
	BreakNonLatin   string // "", "break_word" ("" = keep_word default)
	KeepWithNext    bool   // keep paragraph with the next paragraph on the same page
	KeepLines       bool   // keep all lines of the paragraph together
	PageBreakBefore bool   // start paragraph on a new page
	WidowOrphan     bool   // enable widow/orphan control
}

// TabDef defines a paragraph tab-stop set.
type TabDef struct {
	ID        int
	AutoLeft  bool
	AutoRight bool
	Stops     []TabStop
}

// TabStop describes one explicit tab stop position and style.
type TabStop struct {
	Pos    int    // position in HWPUNIT
	Type   string // "", "left", "right", "center", "decimal", "vertbar"
	Leader string // "", "none", "solid", "dash", "dot", etc. (lowercase)
}

// NumberingDef defines a multi-level paragraph numbering or outline scheme.
type NumberingDef struct {
	ID     int
	Start  int
	Levels []NumberingLevel
}

// NumberingLevel describes one level of a NumberingDef or a bullet's head layout.
type NumberingLevel struct {
	Level          int        // 1..10 for numbering; 0 for bullet
	Start          int        // starting number for this level
	Align          string     // "", "left", "center", "right"
	UseInstWidth   bool       // adjust marker width to actual text width
	AutoIndent     bool       // automatically indent body past marker
	WidthAdjust    int        // width adjustment in HWPUNIT
	TextOffsetType string     // "", "percent", "hwpunit"
	TextOffset     int        // distance between marker and text
	NumFormat      string     // lowercase format e.g. "digit", "hangul_syllable"
	Format         string     // marker template e.g. "^1.", "(^2)"
	CharStyle      *CharStyle // optional marker character style (nil = inherit)
	Checkable      bool
}

// BulletDef defines a bulleted list marker and its optional head layout.
type BulletDef struct {
	ID          int
	Char        string // bullet character
	CheckedChar string // optional checked-state bullet character
	UseImage    bool
	Head        *NumberingLevel // optional head layout (nil = default bullet head)
}

// Table holds a rectangular grid with optional cell spans.
type Table struct {
	Rows           int
	Cols           int
	Cells          []Cell
	OutMargin      *BoxMargin // optional outer margin in HWPUNIT (nil = default)
	InMargin       *BoxMargin // optional default inner cell margin in HWPUNIT (nil = default)
	ParaStyle      *ParaStyle // optional enclosing paragraph style
	CharStyle      *CharStyle // optional anchor run character style
	InlineWithPrev bool       // anchored in the same paragraph as the preceding table/image
	InlineSep      string     // optional inline separator text before this object when InlineWithPrev
	NoRepeatHeader bool       // true when repeatHeader="0" (false = default repeatHeader="1")
}

// BorderSide describes one edge of a table cell border.
type BorderSide struct {
	Style string // "", "none", "solid", "dash", "dot", "double_slim", etc. (lowercase)
	Width string // e.g. "0.12 mm", "0.5 mm" ("" = default)
	Color string // hex RGB e.g. "#000000" ("" = default)
}

// CellBorders describes all four sides of a cell when they differ from a
// uniform default solid or no-border style.
type CellBorders struct {
	Left, Right, Top, Bottom BorderSide
}

// BoxMargin describes left, right, top, and bottom margins in HWPUNIT.
type BoxMargin struct {
	Left, Right, Top, Bottom uint32
}

// Cell is one table cell positioned at (Row, Col) with RowSpan x ColSpan.
type Cell struct {
	Row        int
	Col        int
	RowSpan    int
	ColSpan    int
	Text       string
	Paragraphs []Paragraph  // optional styled multi-paragraph cell content
	Tables     []*Table     // optional nested tables inside this cell
	Images     []*Image     // optional inline images inside this cell
	Width      uint32       // optional width in HWPUNIT (0 = auto)
	Height     uint32       // optional height in HWPUNIT (0 = auto)
	BgColor    string       // optional background hex RGB e.g. "#D9E2F3"
	Border     string       // "", "solid", "none"
	Borders    *CellBorders // optional per-side borders when non-uniform or custom width/color/style
	Margin     *BoxMargin   // optional cell inner padding in HWPUNIT (nil = default)
	VertAlign  string       // "", "top", "bottom" ("" = center default)
	// Order interleaves Paragraphs, Tables and Images: each entry stands for
	// the next item of its kind. Nil means all paragraphs, then tables, then
	// images; Normalize sets it to nil when it says no more than that.
	Order []CellPart
}

// CellPart names the kind of one item of a cell's content in Cell.Order.
type CellPart int

const (
	CellParagraph CellPart = iota // the next of Cell.Paragraphs
	CellTable                     // the next of Cell.Tables
	CellImage                     // the next of Cell.Images
)

// ContentOrder returns the order to write the content of c in: c.Order, or
// without one all paragraphs, then tables, then images.
func (c *Cell) ContentOrder() []CellPart {
	if c.Order != nil {
		return c.Order
	}
	out := make([]CellPart, 0, len(c.Paragraphs)+len(c.Tables)+len(c.Images))
	for range c.Paragraphs {
		out = append(out, CellParagraph)
	}
	for range c.Tables {
		out = append(out, CellTable)
	}
	for range c.Images {
		out = append(out, CellImage)
	}
	return out
}

// IsDefaultCellOrder reports whether order puts all paragraphs before all
// tables and all tables before all images, which a nil Cell.Order also says.
func IsDefaultCellOrder(order []CellPart) bool {
	for i := 1; i < len(order); i++ {
		if order[i] < order[i-1] {
			return false
		}
	}
	return true
}

func equalCellOrder(a, b []CellPart) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// normalizeCellOrder rewrites order for the items Normalize keeps: kept[k][i]
// tells whether the i-th item of kind k survived. Entries for dropped or
// missing items go, items order leaves out follow in the default order, and
// an order that is the default becomes nil.
func normalizeCellOrder(order []CellPart, kept [3][]bool) []CellPart {
	var next [3]int
	var out []CellPart
	add := func(part CellPart) {
		i := next[part]
		next[part]++
		if i < len(kept[part]) && kept[part][i] {
			out = append(out, part)
		}
	}
	for _, part := range order {
		if part >= CellParagraph && part <= CellImage {
			add(part)
		}
	}
	for part := CellParagraph; part <= CellImage; part++ {
		for next[part] < len(kept[part]) {
			add(part)
		}
	}
	if IsDefaultCellOrder(out) {
		return nil
	}
	return out
}

type headRemap struct {
	hasNum bool
	hasBul bool
	hasTab bool
	num    map[int]int
	bul    map[int]int
	tab    map[int]int
}

func defaultBulletHead() NumberingLevel {
	return NumberingLevel{
		Level:          0,
		Start:          0,
		Align:          "left",
		AutoIndent:     true,
		TextOffsetType: "percent",
		TextOffset:     50,
		NumFormat:      "digit",
	}
}

func normalizeNumberingLevel(l NumberingLevel) NumberingLevel {
	align := strings.ToLower(strings.TrimSpace(l.Align))
	if align == "" {
		align = "left"
	}
	offsetType := strings.ToLower(strings.TrimSpace(l.TextOffsetType))
	if offsetType == "" {
		offsetType = "percent"
	}
	numFmt := strings.ToLower(strings.TrimSpace(l.NumFormat))
	if numFmt == "" {
		numFmt = "digit"
	}
	return NumberingLevel{
		Level:          l.Level,
		Start:          l.Start,
		Align:          align,
		UseInstWidth:   l.UseInstWidth,
		AutoIndent:     l.AutoIndent,
		WidthAdjust:    l.WidthAdjust,
		TextOffsetType: offsetType,
		TextOffset:     l.TextOffset,
		NumFormat:      numFmt,
		Format:         l.Format,
		CharStyle:      cloneCharStyle(l.CharStyle),
		Checkable:      l.Checkable,
	}
}

func equalNumberingLevel(a, b NumberingLevel) bool {
	return a.Level == b.Level &&
		a.Start == b.Start &&
		a.Align == b.Align &&
		a.UseInstWidth == b.UseInstWidth &&
		a.AutoIndent == b.AutoIndent &&
		a.WidthAdjust == b.WidthAdjust &&
		a.TextOffsetType == b.TextOffsetType &&
		a.TextOffset == b.TextOffset &&
		a.NumFormat == b.NumFormat &&
		a.Format == b.Format &&
		a.Checkable == b.Checkable &&
		equalCharStyle(a.CharStyle, b.CharStyle)
}

func equalNumberingLevelPtr(a, b *NumberingLevel) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return equalNumberingLevel(*a, *b)
}

func cloneNumberingDef(n NumberingDef, id int) NumberingDef {
	var levels []NumberingLevel
	if len(n.Levels) > 0 {
		levels = make([]NumberingLevel, len(n.Levels))
		for i, l := range n.Levels {
			levels[i] = normalizeNumberingLevel(l)
		}
	}
	return NumberingDef{
		ID:     id,
		Start:  n.Start,
		Levels: levels,
	}
}

func cloneBulletDef(b BulletDef, id int) BulletDef {
	var head *NumberingLevel
	if b.Head != nil {
		nl := normalizeNumberingLevel(*b.Head)
		if !equalNumberingLevel(nl, defaultBulletHead()) {
			head = &nl
		}
	}
	return BulletDef{
		ID:          id,
		Char:        b.Char,
		CheckedChar: b.CheckedChar,
		UseImage:    b.UseImage,
		Head:        head,
	}
}

func normalizeTabStop(s TabStop) TabStop {
	pos := s.Pos
	if pos < 0 {
		pos = 0
	}
	typ := strings.ToLower(strings.TrimSpace(s.Type))
	if typ == "" {
		typ = "left"
	}
	leader := strings.ToLower(strings.TrimSpace(s.Leader))
	if leader == "" {
		leader = "none"
	}
	return TabStop{Pos: pos, Type: typ, Leader: leader}
}

func cloneTabDef(td TabDef, id int) TabDef {
	var stops []TabStop
	if len(td.Stops) > 0 {
		stops = make([]TabStop, len(td.Stops))
		for i, s := range td.Stops {
			stops[i] = normalizeTabStop(s)
		}
	}
	return TabDef{
		ID:        id,
		AutoLeft:  td.AutoLeft,
		AutoRight: td.AutoRight,
		Stops:     stops,
	}
}

func (r headRemap) applyPara(ps *ParaStyle) {
	if ps == nil {
		return
	}
	if ps.HeadID > 0 {
		switch ps.HeadType {
		case "number", "outline":
			if r.hasNum {
				ps.HeadID = r.num[ps.HeadID]
			}
		case "bullet":
			if r.hasBul {
				ps.HeadID = r.bul[ps.HeadID]
			}
		}
	}
	if ps.TabID > 0 && r.hasTab {
		ps.TabID = r.tab[ps.TabID]
	}
}

// Normalize fills default spans (1) and trims trailing spaces so comparisons
// and encodings are deterministic.
func (d *Document) Normalize() *Document {
	if d == nil {
		return &Document{}
	}
	out := &Document{
		Title:    strings.TrimSpace(d.Title),
		Sections: make([]Section, 0, len(d.Sections)),
	}
	var remap headRemap
	if len(d.Numberings) > 0 {
		remap.hasNum = true
		remap.num = make(map[int]int, len(d.Numberings))
		out.Numberings = make([]NumberingDef, len(d.Numberings))
		for i, n := range d.Numberings {
			newID := i + 1
			if n.ID > 0 {
				remap.num[n.ID] = newID
			}
			out.Numberings[i] = cloneNumberingDef(n, newID)
		}
	}
	if len(d.Bullets) > 0 {
		remap.hasBul = true
		remap.bul = make(map[int]int, len(d.Bullets))
		out.Bullets = make([]BulletDef, len(d.Bullets))
		for i, b := range d.Bullets {
			newID := i + 1
			if b.ID > 0 {
				remap.bul[b.ID] = newID
			}
			out.Bullets[i] = cloneBulletDef(b, newID)
		}
	}
	if len(d.Tabs) > 0 {
		remap.hasTab = true
		remap.tab = make(map[int]int, len(d.Tabs))
		out.Tabs = make([]TabDef, len(d.Tabs))
		for i, td := range d.Tabs {
			newID := i + 1
			if td.ID > 0 {
				remap.tab[td.ID] = newID
			}
			out.Tabs[i] = cloneTabDef(td, newID)
		}
	}
	for i, sec := range d.Sections {
		name := sec.Name
		if name == "" {
			name = fmt.Sprintf("section%d", i)
		}
		outlineID := sec.OutlineID
		if outlineID > 0 {
			outlineID = remap.num[outlineID]
		} else {
			outlineID = 0
		}
		header, headers := normalizeHeaderFooters(sec.Headers, sec.Header, remap)
		footer, footers := normalizeHeaderFooters(sec.Footers, sec.Footer, remap)
		pageNum, pageNumDef := normalizePageNum(sec.PageNum, sec.PageNumDef)
		ns := Section{
			Name:       name,
			PageDef:    clonePageDef(sec.PageDef),
			Header:     header,
			Footer:     footer,
			Headers:    headers,
			Footers:    footers,
			PageNum:    pageNum,
			PageNumDef: pageNumDef,
			OutlineID:  outlineID,
			Blocks:     make([]Block, 0, len(sec.Blocks)),
		}
		prevWasObj := false
		for _, b := range sec.Blocks {
			ph := clonePageHiding(b.PageHiding)
			if b.Paragraph != nil {
				np, ok := normalizeParagraphWithRemap(b.Paragraph, remap)
				if !ok {
					continue
				}
				ns.Blocks = append(ns.Blocks, Block{Paragraph: np, PageBreak: b.PageBreak, ColumnBreak: b.ColumnBreak, PageHiding: ph})
				prevWasObj = false
			} else if b.Table != nil {
				t := normalizeTable(b.Table, remap)
				if !prevWasObj || b.PageBreak || b.ColumnBreak || ph != nil {
					t.InlineWithPrev = false
					t.InlineSep = ""
				}
				ns.Blocks = append(ns.Blocks, Block{Table: t, PageBreak: b.PageBreak, ColumnBreak: b.ColumnBreak, PageHiding: ph})
				prevWasObj = true
			} else if b.Image != nil && len(b.Image.Data) > 0 {
				ci := cloneImage(b.Image)
				remap.applyPara(ci.ParaStyle)
				if !prevWasObj || b.PageBreak || b.ColumnBreak || ph != nil {
					ci.InlineWithPrev = false
					ci.InlineSep = ""
				}
				ns.Blocks = append(ns.Blocks, Block{Image: ci, PageBreak: b.PageBreak, ColumnBreak: b.ColumnBreak, PageHiding: ph})
				prevWasObj = true
			}
		}
		out.Sections = append(out.Sections, ns)
	}
	return out
}

func normalizeTable(t *Table, remap headRemap) *Table {
	ps := cloneParaStyle(t.ParaStyle)
	remap.applyPara(ps)
	inlineSep := t.InlineSep
	if !t.InlineWithPrev {
		inlineSep = ""
	}
	nt := &Table{
		Rows:           t.Rows,
		Cols:           t.Cols,
		Cells:          make([]Cell, 0, len(t.Cells)),
		OutMargin:      cloneBoxMargin(t.OutMargin),
		InMargin:       cloneBoxMargin(t.InMargin),
		ParaStyle:      ps,
		CharStyle:      cloneCharStyle(t.CharStyle),
		InlineWithPrev: t.InlineWithPrev,
		InlineSep:      inlineSep,
		NoRepeatHeader: t.NoRepeatHeader,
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
		if c.Row+rs > nt.Rows {
			nt.Rows = c.Row + rs
		}
		if c.Col+cs > nt.Cols {
			nt.Cols = c.Col + cs
		}
		var kept [3][]bool
		var normParas []Paragraph
		for i := range c.Paragraphs {
			np, ok := normalizeParagraphWithRemap(&c.Paragraphs[i], remap)
			kept[CellParagraph] = append(kept[CellParagraph], ok)
			if ok {
				normParas = append(normParas, *np)
			}
		}
		cellText := strings.TrimSpace(c.Text)
		if cellText == "" && len(normParas) > 0 {
			parts := make([]string, len(normParas))
			for i, p := range normParas {
				parts[i] = p.Text
			}
			// Trimmed like c.Text so a second Normalize keeps the text
			// when blank paragraphs lead or trail.
			cellText = strings.TrimSpace(strings.Join(parts, "\n"))
		}
		var normTables []*Table
		for _, sub := range c.Tables {
			kept[CellTable] = append(kept[CellTable], sub != nil)
			if sub != nil {
				normTables = append(normTables, normalizeTable(sub, remap))
			}
		}
		var normImages []*Image
		for _, img := range c.Images {
			ok := img != nil && len(img.Data) > 0
			kept[CellImage] = append(kept[CellImage], ok)
			if ok {
				normImages = append(normImages, cloneImage(img))
			}
		}
		bg := strings.ToUpper(strings.TrimSpace(c.BgColor))
		if bg == "NONE" {
			bg = ""
		}
		va := strings.ToLower(strings.TrimSpace(c.VertAlign))
		if va != "top" && va != "bottom" {
			va = ""
		}
		normOrder := normalizeCellOrder(c.Order, kept)
		cell := Cell{
			Row:        c.Row,
			Col:        c.Col,
			RowSpan:    rs,
			ColSpan:    cs,
			Text:       cellText,
			Paragraphs: normParas,
			Tables:     normTables,
			Images:     normImages,
			Order:      normOrder,
			Width:      c.Width,
			Height:     c.Height,
			BgColor:    bg,
			Border:     strings.ToLower(strings.TrimSpace(c.Border)),
			Borders:    cloneCellBorders(c.Borders),
			Margin:     cloneBoxMargin(c.Margin),
			VertAlign:  va,
		}
		var ti, ii int
		prevWasObj := false
		for _, part := range cell.ContentOrder() {
			switch part {
			case CellParagraph:
				prevWasObj = false
			case CellTable:
				if ti < len(cell.Tables) && cell.Tables[ti] != nil {
					if !prevWasObj {
						cell.Tables[ti].InlineWithPrev = false
						cell.Tables[ti].InlineSep = ""
					}
					prevWasObj = true
				}
				ti++
			case CellImage:
				if ii < len(cell.Images) && cell.Images[ii] != nil {
					if !prevWasObj {
						cell.Images[ii].InlineWithPrev = false
						cell.Images[ii].InlineSep = ""
					}
					prevWasObj = true
				}
				ii++
			}
		}
		nt.Cells = append(nt.Cells, cell)
	}
	return nt
}

// Equal compares two normalized Documents and returns (true, "") if they match,
// or (false, reason) describing the first difference.
func Equal(a, b *Document) (bool, string) {
	na, nb := a.Normalize(), b.Normalize()
	if len(na.Numberings) != len(nb.Numberings) {
		return false, fmt.Sprintf("numbering count: got %d, want %d", len(nb.Numberings), len(na.Numberings))
	}
	for i := range na.Numberings {
		xa, xb := na.Numberings[i], nb.Numberings[i]
		if xa.ID != xb.ID || xa.Start != xb.Start || len(xa.Levels) != len(xb.Levels) {
			return false, fmt.Sprintf("numbering[%d]: got id=%d start=%d levels=%d, want id=%d start=%d levels=%d",
				i, xb.ID, xb.Start, len(xb.Levels), xa.ID, xa.Start, len(xa.Levels))
		}
		for li := range xa.Levels {
			if !equalNumberingLevel(xa.Levels[li], xb.Levels[li]) {
				return false, fmt.Sprintf("numbering[%d].level[%d]: got %+v, want %+v", i, li, xb.Levels[li], xa.Levels[li])
			}
		}
	}
	if len(na.Bullets) != len(nb.Bullets) {
		return false, fmt.Sprintf("bullet count: got %d, want %d", len(nb.Bullets), len(na.Bullets))
	}
	for i := range na.Bullets {
		xa, xb := na.Bullets[i], nb.Bullets[i]
		if xa.ID != xb.ID || xa.Char != xb.Char || xa.CheckedChar != xb.CheckedChar || xa.UseImage != xb.UseImage || !equalNumberingLevelPtr(xa.Head, xb.Head) {
			return false, fmt.Sprintf("bullet[%d]: got %+v, want %+v", i, xb, xa)
		}
	}
	if len(na.Tabs) != len(nb.Tabs) {
		return false, fmt.Sprintf("tab count: got %d, want %d", len(nb.Tabs), len(na.Tabs))
	}
	for i := range na.Tabs {
		xa, xb := na.Tabs[i], nb.Tabs[i]
		if xa.ID != xb.ID || xa.AutoLeft != xb.AutoLeft || xa.AutoRight != xb.AutoRight || len(xa.Stops) != len(xb.Stops) {
			return false, fmt.Sprintf("tab[%d]: got %+v, want %+v", i, xb, xa)
		}
		for si := range xa.Stops {
			if xa.Stops[si] != xb.Stops[si] {
				return false, fmt.Sprintf("tab[%d].stop[%d]: got %+v, want %+v", i, si, xb.Stops[si], xa.Stops[si])
			}
		}
	}
	if len(na.Sections) != len(nb.Sections) {
		return false, fmt.Sprintf("section count: got %d, want %d", len(nb.Sections), len(na.Sections))
	}
	for si := range na.Sections {
		sa, sb := na.Sections[si], nb.Sections[si]
		if !equalPageDef(sa.PageDef, sb.PageDef) {
			return false, fmt.Sprintf("section[%d] pageDef: got %+v, want %+v", si, sb.PageDef, sa.PageDef)
		}
		if sa.Header != sb.Header {
			return false, fmt.Sprintf("section[%d] header: got %q, want %q", si, sb.Header, sa.Header)
		}
		if sa.Footer != sb.Footer {
			return false, fmt.Sprintf("section[%d] footer: got %q, want %q", si, sb.Footer, sa.Footer)
		}
		if ok, msg := equalHeaderFooters(sa.Headers, sb.Headers); !ok {
			return false, fmt.Sprintf("section[%d] headers: %s", si, msg)
		}
		if ok, msg := equalHeaderFooters(sa.Footers, sb.Footers); !ok {
			return false, fmt.Sprintf("section[%d] footers: %s", si, msg)
		}
		if sa.PageNum != sb.PageNum {
			return false, fmt.Sprintf("section[%d] pageNum: got %v, want %v", si, sb.PageNum, sa.PageNum)
		}
		if !equalPageNumDef(sa.PageNumDef, sb.PageNumDef) {
			return false, fmt.Sprintf("section[%d] pageNumDef: got %+v, want %+v", si, sb.PageNumDef, sa.PageNumDef)
		}
		if sa.OutlineID != sb.OutlineID {
			return false, fmt.Sprintf("section[%d] outlineID: got %d, want %d", si, sb.OutlineID, sa.OutlineID)
		}
		if len(sa.Blocks) != len(sb.Blocks) {
			return false, fmt.Sprintf("section[%d] block count: got %d, want %d", si, len(sb.Blocks), len(sa.Blocks))
		}
		for bi := range sa.Blocks {
			ba, bb := sa.Blocks[bi], sb.Blocks[bi]
			if (ba.Paragraph != nil) != (bb.Paragraph != nil) || (ba.Table != nil) != (bb.Table != nil) || (ba.Image != nil) != (bb.Image != nil) {
				return false, fmt.Sprintf("section[%d].block[%d] kind mismatch", si, bi)
			}
			if ba.PageBreak != bb.PageBreak || ba.ColumnBreak != bb.ColumnBreak {
				return false, fmt.Sprintf("section[%d].block[%d] break: got page=%v column=%v, want page=%v column=%v",
					si, bi, bb.PageBreak, bb.ColumnBreak, ba.PageBreak, ba.ColumnBreak)
			}
			if !equalPageHiding(ba.PageHiding, bb.PageHiding) {
				return false, fmt.Sprintf("section[%d].block[%d] pageHiding: got %+v, want %+v", si, bi, bb.PageHiding, ba.PageHiding)
			}
			if ba.Paragraph != nil {
				if ok, msg := equalParagraph(ba.Paragraph, bb.Paragraph); !ok {
					return false, fmt.Sprintf("section[%d].block[%d] paragraph: %s", si, bi, msg)
				}
			}
			if ba.Table != nil {
				if ok, msg := equalTable(ba.Table, bb.Table); !ok {
					return false, fmt.Sprintf("section[%d].block[%d] table: %s", si, bi, msg)
				}
			}
			if ba.Image != nil {
				if ok, msg := equalImage(ba.Image, bb.Image); !ok {
					return false, fmt.Sprintf("section[%d].block[%d] image: %s", si, bi, msg)
				}
			}
		}
	}
	return true, ""
}

func clonePageHiding(h *PageHiding) *PageHiding {
	if h == nil {
		return nil
	}
	cp := *h
	if cp == (PageHiding{}) {
		return nil
	}
	return &cp
}

func equalPageHiding(a, b *PageHiding) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func defaultPageNumDef() PageNumDef {
	return PageNumDef{Pos: "bottom_center", Format: "digit", SideChar: "-"}
}

func normalizePageNum(pageNum bool, def *PageNumDef) (bool, *PageNumDef) {
	if def == nil {
		return pageNum, nil
	}
	cp := PageNumDef{
		Pos:      strings.ToLower(strings.TrimSpace(def.Pos)),
		Format:   strings.ToLower(strings.TrimSpace(def.Format)),
		SideChar: def.SideChar,
	}
	if cp.Pos == "" {
		cp.Pos = "bottom_center"
	}
	if cp.Format == "" {
		cp.Format = "digit"
	}
	if cp == defaultPageNumDef() {
		return true, nil
	}
	return true, &cp
}

func equalPageNumDef(a, b *PageNumDef) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func cloneAutoNum(a *AutoNum) *AutoNum {
	if a == nil {
		return nil
	}
	cp := *a
	cp.NumType = strings.ToLower(strings.TrimSpace(cp.NumType))
	if cp.NumType == "" {
		cp.NumType = "page"
	}
	cp.Format = strings.ToLower(strings.TrimSpace(cp.Format))
	if cp.Format == "" {
		cp.Format = "digit"
	}
	return &cp
}

func equalAutoNum(a, b *AutoNum) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func normalizeApplyPage(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "even":
		return "even"
	case "odd":
		return "odd"
	default:
		return "both"
	}
}

func isPlainNonBlankParagraph(p Paragraph) bool {
	return !p.Blank && p.Text != "" && p.Kind == ParaBody && p.Heading == 0 && p.CharStyle == nil && p.ParaStyle == nil && len(p.Runs) == 0
}

func normalizeHeaderFooters(list []HeaderFooter, legacy string, remap headRemap) (string, []HeaderFooter) {
	var out []HeaderFooter
	for _, hf := range list {
		var paras []Paragraph
		for i := range hf.Paragraphs {
			if np, ok := normalizeParagraphWithRemap(&hf.Paragraphs[i], remap); ok {
				paras = append(paras, *np)
			}
		}
		if len(paras) == 0 {
			continue
		}
		out = append(out, HeaderFooter{
			ApplyPage:  normalizeApplyPage(hf.ApplyPage),
			Paragraphs: paras,
		})
	}
	if len(out) == 1 && out[0].ApplyPage == "both" && len(out[0].Paragraphs) == 1 && isPlainNonBlankParagraph(out[0].Paragraphs[0]) {
		return out[0].Paragraphs[0].Text, nil
	}
	if len(out) > 0 {
		return "", out
	}
	return strings.TrimSpace(legacy), nil
}

func equalHeaderFooters(a, b []HeaderFooter) (bool, string) {
	if len(a) != len(b) {
		return false, fmt.Sprintf("count: got %d, want %d", len(b), len(a))
	}
	for i := range a {
		if a[i].ApplyPage != b[i].ApplyPage {
			return false, fmt.Sprintf("[%d] applyPage: got %q, want %q", i, b[i].ApplyPage, a[i].ApplyPage)
		}
		if len(a[i].Paragraphs) != len(b[i].Paragraphs) {
			return false, fmt.Sprintf("[%d] paragraph count: got %d, want %d", i, len(b[i].Paragraphs), len(a[i].Paragraphs))
		}
		for pi := range a[i].Paragraphs {
			if ok, msg := equalParagraph(&a[i].Paragraphs[pi], &b[i].Paragraphs[pi]); !ok {
				return false, fmt.Sprintf("[%d].para[%d]: %s", i, pi, msg)
			}
		}
	}
	return true, ""
}

func clonePageDef(p *PageDef) *PageDef {
	if p == nil {
		return nil
	}
	cp := *p
	if cp == (PageDef{}) {
		return nil
	}
	return &cp
}

func equalPageDef(a, b *PageDef) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func cloneImage(img *Image) *Image {
	if img == nil {
		return nil
	}
	data := make([]byte, len(img.Data))
	copy(data, img.Data)
	fmtExt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(img.Format), "."))
	if fmtExt == "" {
		fmtExt = "png"
	}
	inlineSep := img.InlineSep
	if !img.InlineWithPrev {
		inlineSep = ""
	}
	return &Image{
		ID:             strings.TrimSpace(img.ID),
		Format:         fmtExt,
		Data:           data,
		Width:          img.Width,
		Height:         img.Height,
		ParaStyle:      cloneParaStyle(img.ParaStyle),
		CharStyle:      cloneCharStyle(img.CharStyle),
		InlineWithPrev: img.InlineWithPrev,
		InlineSep:      inlineSep,
	}
}

func equalImage(a, b *Image) (bool, string) {
	if a.Format != b.Format {
		return false, fmt.Sprintf("format got %q, want %q", b.Format, a.Format)
	}
	if a.Width != b.Width || a.Height != b.Height {
		return false, fmt.Sprintf("size got %dx%d, want %dx%d", b.Width, b.Height, a.Width, a.Height)
	}
	if !equalParaStyle(a.ParaStyle, b.ParaStyle) {
		return false, fmt.Sprintf("paraStyle got %+v, want %+v", b.ParaStyle, a.ParaStyle)
	}
	if !equalCharStyle(a.CharStyle, b.CharStyle) {
		return false, fmt.Sprintf("charStyle got %+v, want %+v", b.CharStyle, a.CharStyle)
	}
	if a.InlineWithPrev != b.InlineWithPrev || a.InlineSep != b.InlineSep {
		return false, fmt.Sprintf("inline got prev=%v sep=%q, want prev=%v sep=%q", b.InlineWithPrev, b.InlineSep, a.InlineWithPrev, a.InlineSep)
	}
	if !bytes.Equal(a.Data, b.Data) {
		return false, fmt.Sprintf("data mismatch (got %d bytes, want %d bytes)", len(b.Data), len(a.Data))
	}
	return true, ""
}

func cloneCharStyle(c *CharStyle) *CharStyle {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Font = strings.TrimSpace(cp.Font)
	cp.Color = strings.ToUpper(strings.TrimSpace(cp.Color))
	cp.Shade = strings.ToUpper(strings.TrimSpace(cp.Shade))
	if cp.Shade == "NONE" {
		cp.Shade = ""
	}
	if cp.Ratio == 100 || cp.Ratio < 0 {
		cp.Ratio = 0
	}
	if cp == (CharStyle{}) {
		return nil
	}
	return &cp
}

func cloneParaStyle(p *ParaStyle) *ParaStyle {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Align = strings.ToLower(strings.TrimSpace(cp.Align))
	cp.LineSpacingType = strings.ToLower(strings.TrimSpace(cp.LineSpacingType))
	switch cp.LineSpacingType {
	case "percent":
		cp.LineSpacingType = ""
	case "between_lines":
		cp.LineSpacingType = "between"
	}
	if cp.LineSpacing < 0 {
		cp.LineSpacing = 0
	}
	if cp.Condense < 0 {
		cp.Condense = 0
	}
	if cp.TabID < 0 {
		cp.TabID = 0
	}
	cp.HeadType = strings.ToLower(strings.TrimSpace(cp.HeadType))
	if cp.HeadType == "none" {
		cp.HeadType = ""
	}
	if cp.HeadType == "" {
		cp.HeadID = 0
		cp.HeadLevel = 0
	} else {
		if cp.HeadID < 0 {
			cp.HeadID = 0
		}
		if cp.HeadLevel < 0 {
			cp.HeadLevel = 0
		}
	}
	switch strings.ToLower(strings.TrimSpace(cp.BreakLatin)) {
	case "break_word":
		cp.BreakLatin = "break_word"
	case "hyphenation":
		cp.BreakLatin = "hyphenation"
	default:
		cp.BreakLatin = ""
	}
	switch strings.ToLower(strings.TrimSpace(cp.BreakNonLatin)) {
	case "break_word":
		cp.BreakNonLatin = "break_word"
	default:
		cp.BreakNonLatin = ""
	}
	if cp == (ParaStyle{}) {
		return nil
	}
	return &cp
}

func equalCharStyle(a, b *CharStyle) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func equalParaStyle(a, b *ParaStyle) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func normalizeParagraph(p *Paragraph) (*Paragraph, bool) {
	return normalizeParagraphWithRemap(p, headRemap{})
}

func normalizeParagraphWithRemap(p *Paragraph, remap headRemap) (*Paragraph, bool) {
	if p == nil {
		return nil, false
	}
	var runs []TextRun
	hasAutoNum := false
	if len(p.Runs) > 0 {
		for _, r := range p.Runs {
			if r.Text == "" && r.AutoNum == nil {
				continue
			}
			an := cloneAutoNum(r.AutoNum)
			if an != nil {
				hasAutoNum = true
			}
			runs = append(runs, TextRun{
				Text:      r.Text,
				CharStyle: cloneCharStyle(r.CharStyle),
				AutoNum:   an,
			})
		}
	}
	txt := strings.TrimSpace(p.Text)
	if txt == "" && len(runs) > 0 {
		var sb strings.Builder
		for _, r := range runs {
			sb.WriteString(r.Text)
		}
		txt = strings.TrimSpace(sb.String())
	}
	if txt == "" && !p.Blank && !hasAutoNum {
		return nil, false
	}
	ps := cloneParaStyle(p.ParaStyle)
	remap.applyPara(ps)
	np := &Paragraph{
		Text:      txt,
		Heading:   p.Heading,
		Kind:      p.Kind,
		CharStyle: cloneCharStyle(p.CharStyle),
		ParaStyle: ps,
		Runs:      runs,
	}
	switch p.Kind {
	case ParaList:
		np.Level = min(max(p.Level, 0), MaxListLevel)
	case ParaCode:
		// Code keeps its leading indentation; only trailing blanks go.
		np.Text = trimCodeText(p.Text)
		np.Lang = strings.TrimSpace(p.Lang)
	case ParaQuote:
	default:
		np.Kind = ParaBody
	}
	if np.Kind != ParaBody {
		np.Heading = 0
	}
	np.Blank = np.Text == "" && !hasAutoNum
	return np, true
}

// trimCodeText normalizes line endings, expands tabs to four spaces (word
// processors have no fixed tab width), drops trailing spaces on each line and
// drops leading and trailing blank lines, keeping indentation.
func trimCodeText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(l, "\t", "    "), " \r")
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func equalParagraph(a, b *Paragraph) (bool, string) {
	if a.Text != b.Text || a.Blank != b.Blank {
		return false, fmt.Sprintf("text: got %q blank=%v, want %q blank=%v", b.Text, b.Blank, a.Text, a.Blank)
	}
	// Lang is a rendering hint that formats without a place for it drop, so
	// it is not compared.
	if a.Heading != b.Heading || a.Kind != b.Kind || a.Level != b.Level {
		return false, fmt.Sprintf("role: got heading=%d kind=%d level=%d, want heading=%d kind=%d level=%d",
			b.Heading, b.Kind, b.Level, a.Heading, a.Kind, a.Level)
	}
	if !equalCharStyle(a.CharStyle, b.CharStyle) {
		return false, fmt.Sprintf("charStyle: got %+v, want %+v", b.CharStyle, a.CharStyle)
	}
	if !equalParaStyle(a.ParaStyle, b.ParaStyle) {
		return false, fmt.Sprintf("paraStyle: got %+v, want %+v", b.ParaStyle, a.ParaStyle)
	}
	if len(a.Runs) != len(b.Runs) {
		return false, fmt.Sprintf("runs count: got %d, want %d", len(b.Runs), len(a.Runs))
	}
	for i := range a.Runs {
		if a.Runs[i].Text != b.Runs[i].Text || !equalCharStyle(a.Runs[i].CharStyle, b.Runs[i].CharStyle) || !equalAutoNum(a.Runs[i].AutoNum, b.Runs[i].AutoNum) {
			return false, fmt.Sprintf("run[%d]: got %+v, want %+v", i, b.Runs[i], a.Runs[i])
		}
	}
	return true, ""
}

func cloneBoxMargin(m *BoxMargin) *BoxMargin {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

func equalBoxMargin(a, b *BoxMargin) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func normalizeBorderSide(s BorderSide) BorderSide {
	st := strings.ToLower(strings.TrimSpace(s.Style))
	if st == "" || st == "none" {
		return BorderSide{Style: "none"}
	}
	w := strings.TrimSpace(s.Width)
	if w == "" {
		w = "0.12 mm"
	}
	c := strings.ToUpper(strings.TrimSpace(s.Color))
	if c == "" {
		c = "#000000"
	}
	return BorderSide{Style: st, Width: w, Color: c}
}

func cloneCellBorders(b *CellBorders) *CellBorders {
	if b == nil {
		return nil
	}
	cp := CellBorders{
		Left:   normalizeBorderSide(b.Left),
		Right:  normalizeBorderSide(b.Right),
		Top:    normalizeBorderSide(b.Top),
		Bottom: normalizeBorderSide(b.Bottom),
	}
	return &cp
}

func equalCellBorders(a, b *CellBorders) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func equalTable(a, b *Table) (bool, string) {
	if a.Rows != b.Rows || a.Cols != b.Cols {
		return false, fmt.Sprintf("dims got %dx%d, want %dx%d", b.Rows, b.Cols, a.Rows, a.Cols)
	}
	if !equalBoxMargin(a.OutMargin, b.OutMargin) {
		return false, fmt.Sprintf("outMargin got %+v, want %+v", b.OutMargin, a.OutMargin)
	}
	if !equalBoxMargin(a.InMargin, b.InMargin) {
		return false, fmt.Sprintf("inMargin got %+v, want %+v", b.InMargin, a.InMargin)
	}
	if !equalParaStyle(a.ParaStyle, b.ParaStyle) {
		return false, fmt.Sprintf("paraStyle got %+v, want %+v", b.ParaStyle, a.ParaStyle)
	}
	if !equalCharStyle(a.CharStyle, b.CharStyle) {
		return false, fmt.Sprintf("charStyle got %+v, want %+v", b.CharStyle, a.CharStyle)
	}
	if a.InlineWithPrev != b.InlineWithPrev || a.InlineSep != b.InlineSep {
		return false, fmt.Sprintf("inline got prev=%v sep=%q, want prev=%v sep=%q", b.InlineWithPrev, b.InlineSep, a.InlineWithPrev, a.InlineSep)
	}
	if a.NoRepeatHeader != b.NoRepeatHeader {
		return false, fmt.Sprintf("noRepeatHeader got %v, want %v", b.NoRepeatHeader, a.NoRepeatHeader)
	}
	if len(a.Cells) != len(b.Cells) {
		return false, fmt.Sprintf("cell count got %d, want %d", len(b.Cells), len(a.Cells))
	}
	for i := range a.Cells {
		ca, cb := a.Cells[i], b.Cells[i]
		if ca.Row != cb.Row || ca.Col != cb.Col || ca.RowSpan != cb.RowSpan || ca.ColSpan != cb.ColSpan ||
			ca.Text != cb.Text || ca.Width != cb.Width || ca.Height != cb.Height ||
			ca.BgColor != cb.BgColor || ca.Border != cb.Border || ca.VertAlign != cb.VertAlign ||
			!equalCellBorders(ca.Borders, cb.Borders) || !equalBoxMargin(ca.Margin, cb.Margin) {
			return false, fmt.Sprintf("cell[%d] got %+v, want %+v", i, cb, ca)
		}
		if len(ca.Paragraphs) != len(cb.Paragraphs) {
			return false, fmt.Sprintf("cell[%d] paragraphs count got %d, want %d", i, len(cb.Paragraphs), len(ca.Paragraphs))
		}
		for pi := range ca.Paragraphs {
			if ok, msg := equalParagraph(&ca.Paragraphs[pi], &cb.Paragraphs[pi]); !ok {
				return false, fmt.Sprintf("cell[%d].para[%d]: %s", i, pi, msg)
			}
		}
		if len(ca.Tables) != len(cb.Tables) || len(ca.Images) != len(cb.Images) {
			return false, fmt.Sprintf("cell[%d] tables/images got %d/%d, want %d/%d", i, len(cb.Tables), len(cb.Images), len(ca.Tables), len(ca.Images))
		}
		for ti := range ca.Tables {
			if ok, msg := equalTable(ca.Tables[ti], cb.Tables[ti]); !ok {
				return false, fmt.Sprintf("cell[%d].table[%d]: %s", i, ti, msg)
			}
		}
		for ii := range ca.Images {
			if ok, msg := equalImage(ca.Images[ii], cb.Images[ii]); !ok {
				return false, fmt.Sprintf("cell[%d].image[%d]: %s", i, ii, msg)
			}
		}
		if !equalCellOrder(ca.Order, cb.Order) {
			return false, fmt.Sprintf("cell[%d] order got %v, want %v", i, cb.Order, ca.Order)
		}
	}
	return true, ""
}

// FromMarkdown parses a Markdown document into a normalized Document IR.
// It reads headings, GFM tables, list items, block quotes and fenced code
// blocks. A leading front matter block (+++ or ---) and thematic breaks are
// skipped. Every other non-blank line becomes one body paragraph.
func FromMarkdown(md string) *Document {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	sec := Section{Name: "section0"}

	for i := skipFrontMatter(lines); i < len(lines); {
		raw := lines[i]
		line := strings.TrimSpace(raw)
		if line == "" {
			i++
			continue
		}
		if fence, info, ok := codeFenceOpen(line); ok {
			code, next := readCodeFence(lines, i+1, fence)
			sec.Blocks = append(sec.Blocks, Block{
				Paragraph: &Paragraph{Text: code, Kind: ParaCode, Lang: info},
			})
			i = next
			continue
		}
		if strings.HasPrefix(line, "|") && i+1 < len(lines) && isTableSep(lines[i+1]) {
			tbl, next := parseMDTable(lines, i)
			sec.Blocks = append(sec.Blocks, Block{Table: tbl})
			i = next
			continue
		}
		i++
		if isThematicBreak(line) {
			continue
		}
		sec.Blocks = append(sec.Blocks, Block{Paragraph: parseMDLine(raw, line)})
	}
	return (&Document{Sections: []Section{sec}}).Normalize()
}

// parseMDLine reads one non-blank, non-table line: a heading, a quote, a
// list item or body text. raw is the line as written; line is it trimmed.
func parseMDLine(raw, line string) *Paragraph {
	if strings.HasPrefix(line, "#") {
		trimmed := strings.TrimLeft(line, "#")
		lvl := len(line) - len(trimmed)
		if lvl >= 1 && lvl <= 6 && strings.HasPrefix(trimmed, " ") {
			return &Paragraph{Text: strings.TrimSpace(trimmed), Heading: lvl}
		}
	}
	if line == ">" || strings.HasPrefix(line, "> ") {
		return &Paragraph{Text: strings.TrimSpace(line[1:]), Kind: ParaQuote}
	}
	if marker, rest, ok := listMarker(line); ok {
		return &Paragraph{Text: marker + " " + rest, Kind: ParaList, Level: listLevel(raw)}
	}
	return &Paragraph{Text: line}
}

// skipFrontMatter returns the index of the first line after a front matter
// block that opens on line 0 with "+++" (TOML) or "---" (YAML) and closes
// with the same delimiter. Every line inside must look like front matter
// (blank, a comment, a key with ':' or '=', or a continuation that starts
// with space, '-', '[' or ']'), so a document that merely opens with a
// thematic break keeps its text. Otherwise it returns 0.
func skipFrontMatter(lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	delim := strings.TrimSpace(lines[0])
	if delim != "+++" && delim != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		l := lines[i]
		if strings.TrimSpace(l) == delim {
			return i + 1
		}
		if !isFrontMatterLine(l) {
			return 0
		}
	}
	return 0
}

func isFrontMatterLine(l string) bool {
	t := strings.TrimSpace(l)
	if t == "" || strings.ContainsAny(l[:1], " \t-[]#") {
		return true
	}
	return strings.ContainsAny(t, ":=")
}

// codeFenceOpen reports whether line opens a fenced code block. It returns
// the fence (three or more backticks or tildes) and the info string.
func codeFenceOpen(line string) (string, string, bool) {
	for _, ch := range []byte{'`', '~'} {
		n := 0
		for n < len(line) && line[n] == ch {
			n++
		}
		if n >= 3 {
			info := strings.TrimSpace(line[n:])
			if ch == '`' && strings.Contains(info, "`") {
				return "", "", false
			}
			return line[:n], info, true
		}
	}
	return "", "", false
}

// CodeFenceEnd reports whether lines[start] opens a fenced code block, and
// returns the index of the first line after the block.
func CodeFenceEnd(lines []string, start int) (int, bool) {
	fence, _, ok := codeFenceOpen(strings.TrimSpace(lines[start]))
	if !ok {
		return start, false
	}
	_, end := readCodeFence(lines, start+1, fence)
	return end, true
}

// readCodeFence collects lines from start up to the closing fence, keeping
// their indentation. It returns the code and the index after the fence.
// An unclosed fence runs to the end of the document.
func readCodeFence(lines []string, start int, fence string) (string, int) {
	var code []string
	for i := start; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
			return strings.Join(code, "\n"), i + 1
		}
		code = append(code, strings.TrimRight(lines[i], " \t\r"))
	}
	return strings.Join(code, "\n"), len(lines)
}

// isThematicBreak reports a line of three or more '-', '*' or '_' (spaces
// allowed between them), such as "---" or "* * *".
func isThematicBreak(line string) bool {
	s := strings.ReplaceAll(line, " ", "")
	if len(s) < 3 {
		return false
	}
	return strings.Trim(s, s[:1]) == "" && strings.ContainsAny(s[:1], "-*_")
}

// listMarker splits a trimmed list item line into its marker and text.
// Bullets ("-", "*", "+") come back as "-"; ordered markers ("1.", "2)")
// come back as written.
func listMarker(line string) (string, string, bool) {
	if len(line) >= 2 && strings.ContainsAny(line[:1], "-*+") && line[1] == ' ' {
		rest := strings.TrimSpace(line[2:])
		return "-", rest, rest != ""
	}
	n := 0
	for n < len(line) && n < 9 && line[n] >= '0' && line[n] <= '9' {
		n++
	}
	if n == 0 || n+1 >= len(line) || (line[n] != '.' && line[n] != ')') || line[n+1] != ' ' {
		return "", "", false
	}
	rest := strings.TrimSpace(line[n+2:])
	return line[:n+1], rest, rest != ""
}

// listLevel turns a list item's leading indentation into a nesting depth:
// every two spaces (a tab counts as four) is one level.
func listLevel(raw string) int {
	w := 0
	for _, r := range raw {
		switch r {
		case ' ':
			w++
		case '\t':
			w += 4
		default:
			return min(w/2, MaxListLevel)
		}
	}
	return 0
}

func isTableSep(line string) bool {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "|") {
		return false
	}
	for _, r := range s {
		if r != '|' && r != '-' && r != ':' && r != ' ' && r != '\t' {
			return false
		}
	}
	return strings.Contains(s, "-")
}

func parseMDTable(lines []string, start int) (*Table, int) {
	var rows [][]string
	i := start
	for i < len(lines) {
		s := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(s, "|") {
			break
		}
		if i == start+1 && isTableSep(s) {
			i++
			continue
		}
		rows = append(rows, splitMDRow(s))
		i++
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	t := &Table{Rows: len(rows), Cols: cols}
	for rIdx, row := range rows {
		for cIdx := 0; cIdx < cols; cIdx++ {
			txt := ""
			if cIdx < len(row) {
				txt = row[cIdx]
			}
			t.Cells = append(t.Cells, Cell{
				Row:     rIdx,
				Col:     cIdx,
				RowSpan: 1,
				ColSpan: 1,
				Text:    txt,
			})
		}
	}
	return t, i
}

func splitMDRow(line string) []string {
	s := strings.TrimPrefix(strings.TrimSpace(line), "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteString(`\|`)
			i++
		case s[i] == '|':
			out = append(out, unescapeMDCell(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(out, unescapeMDCell(cur.String()))
}

// escapeMDCell makes cell text safe inside one GFM table row: a pipe would
// end the cell and a line break would end the row, so pipes are escaped and
// line breaks become <br>, as the docx renderer writes them.
func escapeMDCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "<br>")
}

// unescapeMDCell reverses escapeMDCell for one split cell, also accepting the
// <br/> and <br /> spellings.
func unescapeMDCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, `\|`, "|")
	for _, br := range []string{"<br>", "<br/>", "<br />", "<BR>", "<BR/>", "<BR />"} {
		s = strings.ReplaceAll(s, br, "\n")
	}
	return s
}

// ToMarkdown renders a Document IR into normalized Markdown.
func ToMarkdown(doc *Document) string {
	nd := doc.Normalize()
	var b strings.Builder
	first := true
	for _, sec := range nd.Sections {
		for _, blk := range sec.Blocks {
			if !first {
				b.WriteString("\n\n")
			}
			first = false
			if blk.Paragraph != nil {
				writeMDParagraph(&b, blk.Paragraph)
			} else if blk.Table != nil {
				writeMDTable(&b, blk.Table)
			}
		}
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	return b.String()
}

// writeMDParagraph writes one paragraph in the Markdown form FromMarkdown
// reads back to the same IR.
func writeMDParagraph(b *strings.Builder, p *Paragraph) {
	switch p.Kind {
	case ParaList:
		b.WriteString(strings.Repeat("  ", p.Level))
		b.WriteString(p.Text)
	case ParaQuote:
		b.WriteString("> ")
		b.WriteString(p.Text)
	case ParaCode:
		fence := "```"
		for strings.Contains(p.Text, fence) {
			fence += "`"
		}
		for _, s := range []string{fence, p.Lang, "\n", p.Text, "\n", fence} {
			b.WriteString(s)
		}
	default:
		if p.Heading > 0 {
			b.WriteString(strings.Repeat("#", p.Heading))
			b.WriteByte(' ')
		}
		b.WriteString(p.Text)
	}
}

func writeMDTable(b *strings.Builder, t *Table) {
	if t.Rows == 0 || t.Cols == 0 {
		return
	}
	grid := make([][]string, t.Rows)
	for r := range grid {
		grid[r] = make([]string, t.Cols)
	}
	for _, c := range t.Cells {
		if c.Row >= 0 && c.Row < t.Rows && c.Col >= 0 && c.Col < t.Cols {
			grid[c.Row][c.Col] = escapeMDCell(c.Text)
		}
	}
	for r := 0; r < t.Rows; r++ {
		b.WriteString("| ")
		b.WriteString(strings.Join(grid[r], " | "))
		b.WriteString(" |")
		if r == 0 {
			b.WriteByte('\n')
			b.WriteString("|")
			for c := 0; c < t.Cols; c++ {
				b.WriteString(" --- |")
			}
		}
		if r < t.Rows-1 {
			b.WriteByte('\n')
		}
	}
}
