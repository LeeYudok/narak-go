package docir

import (
	"fmt"
	"math"
	"strings"
)

// DocPreset selects a built-in layout contract for Compose.
type DocPreset string

const (
	// PresetOfficial lays out an official administrative letter (공문).
	PresetOfficial DocPreset = "official"
	// PresetSummary lays out a concise executive summary report (요약보고).
	PresetSummary DocPreset = "summary"
	// PresetPlan lays out a multi-page plan report with a cover page (계획보고).
	PresetPlan DocPreset = "plan"
	// PresetPress lays out a press release with masthead and release metadata (보도자료).
	PresetPress DocPreset = "press"
	// PresetMinutes lays out meeting minutes with attendees and sign-off table (회의록).
	PresetMinutes DocPreset = "minutes"
	// PresetGaejosik lays out a hierarchical Korean outline report (개조식: □ → ○ → - → ※).
	PresetGaejosik DocPreset = "gaejosik"
	// PresetBriefing lays out an executive work briefing with metadata and highlight box (업무보고).
	PresetBriefing DocPreset = "briefing"
	// PresetNotice lays out a public announcement or notice letter (공고·통지문).
	PresetNotice DocPreset = "notice"
)

// ComposeErrKind classifies validation errors returned by Compose.
type ComposeErrKind int

const (
	ComposeErrInvalidPreset ComposeErrKind = iota + 1
	ComposeErrMissingRequired
	ComposeErrInvalidLayout
	ComposeErrInvalidBlock
	ComposeErrInvalidTable
)

// ComposeError reports a contract violation in a ComposeSpec.
type ComposeError struct {
	Kind  ComposeErrKind
	Field string
	Msg   string
}

func (e *ComposeError) Error() string {
	if e.Field == "" {
		return "docir compose: " + e.Msg
	}
	return fmt.Sprintf("docir compose: %s: %s", e.Field, e.Msg)
}

// ComposeSpec is the input contract for generating official letters,
// summary reports, and plan reports in the common Document IR.
type ComposeSpec struct {
	Preset      DocPreset
	Title       string
	Subtitle    string
	Org         string
	Author      string
	Date        string
	DocNumber   string
	Page        *PageSpec
	Header      string
	Footer      string
	ShowPageNum *bool
	Official    *OfficialMeta
	Press       *PressMeta
	Minutes     *MinutesMeta
	Briefing    *BriefingMeta
	Notice      *NoticeMeta
	Cover       *CoverSpec
	Summary     string
	Sections    []ComposeSection
}

// PageSpec defines page size and margins in millimeters. Zero values fall back
// to the preset's default A4 layout.
type PageSpec struct {
	WidthMM      float64
	HeightMM     float64
	MarginLeft   float64
	MarginRight  float64
	MarginTop    float64
	MarginBottom float64
	HeaderMargin float64
	FooterMargin float64
	Landscape    bool
}

// OfficialMeta holds header and footer metadata for PresetOfficial.
type OfficialMeta struct {
	Recipient   string
	Via         string
	Subject     string
	Sender      string
	Attachments []string
	Enforcement string
	Contact     string
	Disclosure  string
	ShowEndMark bool
}

// CoverSpec configures an optional cover page.
type CoverSpec struct {
	Enabled  bool
	Category string
	Title    string
	Subtitle string
	Org      string
	Date     string
	Author   string
	Meta     []KeyValue
}

// KeyValue represents one label/value row in a metadata table.
type KeyValue struct {
	Key   string
	Value string
}

// BriefingMeta holds department, contact, and highlight items for PresetBriefing.
type BriefingMeta struct {
	Department string
	Contact    string
	Highlights []string
}

// NoticeMeta holds key announcement metadata for PresetNotice.
type NoticeMeta struct {
	Kind     string
	Target   string
	Schedule string
	Location string
	Contact  string
	Issuer   string
}

// ComposeSection groups a heading and ordered content blocks.
type ComposeSection struct {
	Heading   string
	Level     int
	PageBreak bool
	Blocks    []ComposeBlock
}

// PressMeta holds masthead and contact fields for PresetPress.
type PressMeta struct {
	Embargo     string
	ReleaseDate string
	Department  string
	Contact     string
	Attachments []string
}

// MinutesMeta holds meeting header and sign-off fields for PresetMinutes.
type MinutesMeta struct {
	DateTime   string
	Location   string
	Department string
	Attendees  string
	Recorder   string
	Approvers  []string
}

// ComposeImage defines an embedded image block inside a ComposeSection.
type ComposeImage struct {
	Format   string
	Data     []byte
	WidthMM  float64
	HeightMM float64
	Caption  string
}

// ComposeBlock is one structured content block inside a ComposeSection.
type ComposeBlock struct {
	Kind  string
	Text  string
	Items []string
	Level int
	Align string
	Lang  string
	Title string
	Table *ComposeTable
	Image *ComposeImage
}

// ComposeTable defines a table using Headers/Rows and/or explicit Cells.
type ComposeTable struct {
	Caption      string
	Headers      []string
	Rows         [][]string
	Cells        []ComposeCell
	ColWeights   []int
	Aligns       []string
	HeaderBg     string
	RepeatHeader *bool
}

// ComposeCell defines one positioned cell with optional spans and styling.
type ComposeCell struct {
	Row       int
	Col       int
	RowSpan   int
	ColSpan   int
	Text      string
	Align     string
	VertAlign string
	BgColor   string
	Bold      bool
}

const (
	composeAccentColor = "#1F4E79"
	composeBannerBg    = "#EEF4FA"
	composeCalloutBg   = "#F4F7FB"
	composeLabelBg     = "#F2F5F9"
	composeHeaderBg    = "#D9E2F3"
	composeMutedColor  = "#555555"
)

func mmToHWPUnit(mm float64) uint32 {
	if mm <= 0 {
		return 0
	}
	return uint32(math.Round(mm * 7200.0 / 25.4))
}

func defaultPageDefForPreset(preset DocPreset) PageDef {
	w, h := mmToHWPUnit(210), mmToHWPUnit(297)
	switch preset {
	case PresetPlan:
		return PageDef{
			Width:        w,
			Height:       h,
			MarginLeft:   mmToHWPUnit(24),
			MarginRight:  mmToHWPUnit(24),
			MarginTop:    mmToHWPUnit(20),
			MarginBottom: mmToHWPUnit(18),
			HeaderMargin: mmToHWPUnit(12),
			FooterMargin: mmToHWPUnit(12),
		}
	default:
		return PageDef{
			Width:        w,
			Height:       h,
			MarginLeft:   mmToHWPUnit(20),
			MarginRight:  mmToHWPUnit(20),
			MarginTop:    mmToHWPUnit(18),
			MarginBottom: mmToHWPUnit(15),
			HeaderMargin: mmToHWPUnit(10),
			FooterMargin: mmToHWPUnit(10),
		}
	}
}

func resolvePageDef(preset DocPreset, ps *PageSpec) (PageDef, error) {
	pd := defaultPageDefForPreset(preset)
	if ps == nil {
		return pd, nil
	}
	if ps.WidthMM < 0 || ps.HeightMM < 0 ||
		ps.MarginLeft < 0 || ps.MarginRight < 0 ||
		ps.MarginTop < 0 || ps.MarginBottom < 0 ||
		ps.HeaderMargin < 0 || ps.FooterMargin < 0 {
		return PageDef{}, &ComposeError{Kind: ComposeErrInvalidLayout, Field: "page", Msg: "dimensions and margins must not be negative"}
	}
	if ps.WidthMM > 0 {
		pd.Width = mmToHWPUnit(ps.WidthMM)
	}
	if ps.HeightMM > 0 {
		pd.Height = mmToHWPUnit(ps.HeightMM)
	}
	if ps.MarginLeft > 0 {
		pd.MarginLeft = mmToHWPUnit(ps.MarginLeft)
	}
	if ps.MarginRight > 0 {
		pd.MarginRight = mmToHWPUnit(ps.MarginRight)
	}
	if ps.MarginTop > 0 {
		pd.MarginTop = mmToHWPUnit(ps.MarginTop)
	}
	if ps.MarginBottom > 0 {
		pd.MarginBottom = mmToHWPUnit(ps.MarginBottom)
	}
	if ps.HeaderMargin > 0 {
		pd.HeaderMargin = mmToHWPUnit(ps.HeaderMargin)
	}
	if ps.FooterMargin > 0 {
		pd.FooterMargin = mmToHWPUnit(ps.FooterMargin)
	}
	pd.Landscape = ps.Landscape
	w, h := pd.Width, pd.Height
	if pd.Landscape && h > w {
		w, h = h, w
	}
	if w <= pd.MarginLeft+pd.MarginRight {
		return PageDef{}, &ComposeError{Kind: ComposeErrInvalidLayout, Field: "page", Msg: "printable width must be positive"}
	}
	if h <= pd.MarginTop+pd.MarginBottom {
		return PageDef{}, &ComposeError{Kind: ComposeErrInvalidLayout, Field: "page", Msg: "printable height must be positive"}
	}
	return pd, nil
}

func printableWidth(pd PageDef) uint32 {
	w := pd.Width
	if pd.Landscape && pd.Height > w {
		w = pd.Height
	}
	if w <= pd.MarginLeft+pd.MarginRight {
		return 42520
	}
	return w - pd.MarginLeft - pd.MarginRight
}

func totalBlockCount(sections []ComposeSection) int {
	n := 0
	for _, s := range sections {
		n += len(s.Blocks)
	}
	return n
}

// ValidateComposeSpec checks spec against the document composition contract.
func ValidateComposeSpec(spec ComposeSpec) error {
	switch spec.Preset {
	case PresetOfficial, PresetSummary, PresetPlan, PresetPress, PresetMinutes, PresetGaejosik, PresetBriefing, PresetNotice:
	default:
		return &ComposeError{Kind: ComposeErrInvalidPreset, Field: "preset", Msg: fmt.Sprintf("unknown preset %q (want official, summary, plan, press, minutes, gaejosik, briefing, or notice)", spec.Preset)}
	}
	if _, err := resolvePageDef(spec.Preset, spec.Page); err != nil {
		return err
	}

	switch spec.Preset {
	case PresetOfficial:
		subj := strings.TrimSpace(spec.Title)
		recip := ""
		if spec.Official != nil {
			if strings.TrimSpace(spec.Official.Subject) != "" {
				subj = strings.TrimSpace(spec.Official.Subject)
			}
			recip = strings.TrimSpace(spec.Official.Recipient)
		}
		if subj == "" {
			return &ComposeError{Kind: ComposeErrMissingRequired, Field: "official.subject", Msg: "subject or title is required for official preset"}
		}
		if recip == "" {
			return &ComposeError{Kind: ComposeErrMissingRequired, Field: "official.recipient", Msg: "recipient is required for official preset"}
		}
		if totalBlockCount(spec.Sections) == 0 {
			return &ComposeError{Kind: ComposeErrMissingRequired, Field: "sections", Msg: "at least one body block is required"}
		}
	case PresetSummary, PresetPlan, PresetPress, PresetMinutes, PresetGaejosik, PresetBriefing, PresetNotice:
		if strings.TrimSpace(spec.Title) == "" {
			return &ComposeError{Kind: ComposeErrMissingRequired, Field: "title", Msg: "title is required"}
		}
		if totalBlockCount(spec.Sections) == 0 && strings.TrimSpace(spec.Summary) == "" {
			return &ComposeError{Kind: ComposeErrMissingRequired, Field: "sections", Msg: "summary or at least one body block is required"}
		}
	}

	for si, sec := range spec.Sections {
		if sec.Level < 0 || sec.Level > 6 {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: fmt.Sprintf("sections[%d].level", si), Msg: "heading level must be between 1 and 6"}
		}
		for bi, blk := range sec.Blocks {
			field := fmt.Sprintf("sections[%d].blocks[%d]", si, bi)
			if err := validateComposeBlock(field, blk); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateComposeBlock(field string, blk ComposeBlock) error {
	kind := strings.ToLower(strings.TrimSpace(blk.Kind))
	if kind == "" {
		if blk.Table != nil {
			kind = "table"
		} else if blk.Image != nil {
			kind = "image"
		} else if len(blk.Items) > 0 {
			kind = "list"
		} else {
			kind = "paragraph"
		}
	}
	switch kind {
	case "paragraph", "quote", "code", "callout", "page_break":
		return nil
	case "image":
		if blk.Image == nil || len(blk.Image.Data) == 0 {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".image", Msg: "image block requires non-empty data"}
		}
		if !isSupportedImageFormat(blk.Image.Format) {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".image.format", Msg: fmt.Sprintf("unsupported image format %q", blk.Image.Format)}
		}
		if blk.Image.WidthMM < 0 || blk.Image.HeightMM < 0 {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".image", Msg: "image dimensions must not be negative"}
		}
		return nil
	case "heading":
		if blk.Level < 0 || blk.Level > 6 {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".level", Msg: "heading level must be between 1 and 6"}
		}
		return nil
	case "list":
		if strings.TrimSpace(blk.Text) == "" && len(blk.Items) == 0 {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field, Msg: "list block requires text or items"}
		}
		return nil
	case "table":
		if blk.Table == nil {
			return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".table", Msg: "table block requires table definition"}
		}
		return validateComposeTable(field+".table", blk.Table)
	default:
		return &ComposeError{Kind: ComposeErrInvalidBlock, Field: field + ".kind", Msg: fmt.Sprintf("unsupported block kind %q", blk.Kind)}
	}
}

func composeTableDims(t *ComposeTable) (rows, cols int) {
	if len(t.Headers) > 0 {
		rows = 1
		if len(t.Headers) > cols {
			cols = len(t.Headers)
		}
	}
	if len(t.Rows) > 0 {
		rows += len(t.Rows)
		for _, r := range t.Rows {
			if len(r) > cols {
				cols = len(r)
			}
		}
	}
	for _, c := range t.Cells {
		rs := c.RowSpan
		if rs <= 0 {
			rs = 1
		}
		cs := c.ColSpan
		if cs <= 0 {
			cs = 1
		}
		if c.Row+rs > rows {
			rows = c.Row + rs
		}
		if c.Col+cs > cols {
			cols = c.Col + cs
		}
	}
	return rows, cols
}

func validateComposeTable(field string, t *ComposeTable) error {
	rows, cols := composeTableDims(t)
	if rows <= 0 || cols <= 0 {
		return &ComposeError{Kind: ComposeErrInvalidTable, Field: field, Msg: "table must have at least one row and one column"}
	}
	if len(t.ColWeights) > 0 {
		if len(t.ColWeights) != cols {
			return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".col_weights", Msg: fmt.Sprintf("got %d weights for %d columns", len(t.ColWeights), cols)}
		}
		for i, w := range t.ColWeights {
			if w <= 0 {
				return &ComposeError{Kind: ComposeErrInvalidTable, Field: fmt.Sprintf("%s.col_weights[%d]", field, i), Msg: "column weight must be positive"}
			}
		}
	}
	occupied := make([][]bool, rows)
	for r := range occupied {
		occupied[r] = make([]bool, cols)
	}
	// Track base rows populated by Headers/Rows.
	baseRows := 0
	if len(t.Headers) > 0 {
		baseRows = 1
	}
	baseRows += len(t.Rows)
	for _, c := range t.Cells {
		if c.Row < 0 || c.Col < 0 {
			return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".cells", Msg: "cell row and col must be non-negative"}
		}
		if c.RowSpan < 0 || c.ColSpan < 0 {
			return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".cells", Msg: "cell span must be positive"}
		}
		rs, cs := c.RowSpan, c.ColSpan
		if rs == 0 {
			rs = 1
		}
		if cs == 0 {
			cs = 1
		}
		if c.Row+rs > rows || c.Col+cs > cols {
			return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".cells", Msg: "cell span exceeds table dimensions"}
		}
		for rr := c.Row; rr < c.Row+rs; rr++ {
			for cc := c.Col; cc < c.Col+cs; cc++ {
				if occupied[rr][cc] {
					return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".cells", Msg: fmt.Sprintf("overlapping cell at (%d,%d)", rr, cc)}
				}
				occupied[rr][cc] = true
			}
		}
	}
	// If Headers/Rows are mixed with Cells, verify no cell overlaps a populated row.
	if baseRows > 0 && len(t.Cells) > 0 {
		for r := 0; r < baseRows; r++ {
			for c := 0; c < cols; c++ {
				if occupied[r][c] {
					return &ComposeError{Kind: ComposeErrInvalidTable, Field: field + ".cells", Msg: fmt.Sprintf("explicit cell overlaps header/row data at (%d,%d)", r, c)}
				}
			}
		}
	}
	return nil
}

// Compose builds a normalized Document IR from spec using the preset's layout
// contract. Output uses canonical default styles so HWPX round-trips stay exact.
func Compose(spec ComposeSpec) (*Document, error) {
	if err := ValidateComposeSpec(spec); err != nil {
		return nil, err
	}
	pd, err := resolvePageDef(spec.Preset, spec.Page)
	if err != nil {
		return nil, err
	}
	bodyW := printableWidth(pd)

	sec := Section{
		Name:    "section0",
		PageDef: &pd,
	}

	switch spec.Preset {
	case PresetOfficial:
		sec.Header = strings.TrimSpace(spec.Header)
		sec.Footer = strings.TrimSpace(spec.Footer)
		if spec.ShowPageNum != nil && *spec.ShowPageNum {
			sec.PageNum = true
		}
		sec.Blocks = composeOfficialBlocks(spec, bodyW)
	case PresetSummary:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Title)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composeSummaryBlocks(spec, bodyW)
	case PresetPlan:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Title)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		if sec.Footer == "" {
			sec.Footer = strings.TrimSpace(spec.Org)
		}
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composePlanBlocks(spec, bodyW)
	case PresetPress:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Org)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composePressBlocks(spec, bodyW)
	case PresetMinutes:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Title)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composeMinutesBlocks(spec, bodyW)
	case PresetGaejosik:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Title)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		if sec.Footer == "" {
			sec.Footer = strings.TrimSpace(spec.Org)
		}
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composeGaejosikBlocks(spec, bodyW)
	case PresetBriefing:
		sec.Header = strings.TrimSpace(spec.Header)
		if sec.Header == "" {
			sec.Header = strings.TrimSpace(spec.Org)
		}
		sec.Footer = strings.TrimSpace(spec.Footer)
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composeBriefingBlocks(spec, bodyW)
	case PresetNotice:
		sec.Header = strings.TrimSpace(spec.Header)
		sec.Footer = strings.TrimSpace(spec.Footer)
		if sec.Footer == "" {
			sec.Footer = strings.TrimSpace(spec.Org)
		}
		sec.PageNum = true
		if spec.ShowPageNum != nil {
			sec.PageNum = *spec.ShowPageNum
		}
		sec.Blocks = composeNoticeBlocks(spec, bodyW)
	}

	doc := &Document{
		Title:    strings.TrimSpace(spec.Title),
		Sections: []Section{sec},
	}
	if doc.Title == "" && spec.Official != nil {
		doc.Title = strings.TrimSpace(spec.Official.Subject)
	}
	return doc.Normalize(), nil
}

func distributeWidths(total uint32, weights []int) []uint32 {
	cols := len(weights)
	if cols == 0 {
		return nil
	}
	sum := 0
	for _, w := range weights {
		sum += w
	}
	if sum <= 0 {
		sum = cols
		weights = make([]int, cols)
		for i := range weights {
			weights[i] = 1
		}
	}
	out := make([]uint32, cols)
	var used uint32
	for i := 0; i < cols-1; i++ {
		cw := uint32(int(total) * weights[i] / sum)
		out[i] = cw
		used += cw
	}
	out[cols-1] = total - used
	return out
}

func spanWidth(widths []uint32, col, colSpan int) uint32 {
	var w uint32
	for c := col; c < col+colSpan && c < len(widths); c++ {
		w += widths[c]
	}
	return w
}

func styledTextParagraph(text string, cs *CharStyle, ps *ParaStyle) *Paragraph {
	p := &Paragraph{
		Text:      strings.TrimSpace(text),
		CharStyle: cloneCharStyle(cs),
		ParaStyle: cloneParaStyle(ps),
	}
	applyMarkdownBold(p)
	return p
}

func plainOrStyledCell(row, col, rowSpan, colSpan int, width uint32, text string, cs *CharStyle, ps *ParaStyle, bg string, borders *CellBorders, vertAlign string) Cell {
	if rowSpan < 1 {
		rowSpan = 1
	}
	if colSpan < 1 {
		colSpan = 1
	}
	c := Cell{
		Row:       row,
		Col:       col,
		RowSpan:   rowSpan,
		ColSpan:   colSpan,
		Width:     width,
		BgColor:   bg,
		Borders:   borders,
		VertAlign: vertAlign,
	}
	raw := strings.ReplaceAll(text, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "<br/>", "\n")
	raw = strings.ReplaceAll(raw, "<br />", "\n")
	raw = strings.ReplaceAll(raw, "<br>", "\n")
	hasStyle := cs != nil || ps != nil
	if !hasStyle && !strings.Contains(raw, "*") && !strings.Contains(raw, "++") {
		c.Text = strings.TrimSpace(raw)
		return c
	}
	if !strings.ContainsRune(raw, '\n') {
		p := Paragraph{
			Text:      strings.TrimSpace(raw),
			CharStyle: cloneCharStyle(cs),
			ParaStyle: cloneParaStyle(ps),
		}
		if hasStyle || applyMarkdownBold(&p) {
			c.Text = p.Text
			c.Paragraphs = []Paragraph{p}
			return c
		}
		c.Text = p.Text
		return c
	}
	lines := strings.Split(raw, "\n")
	plainLines := make([]string, len(lines))
	paras := make([]Paragraph, 0, len(lines))
	styled := hasStyle
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			plainLines[i] = ""
			paras = append(paras, Paragraph{Blank: true})
			continue
		}
		p := Paragraph{
			Text:      trimmed,
			CharStyle: cloneCharStyle(cs),
			ParaStyle: cloneParaStyle(ps),
		}
		if applyMarkdownBold(&p) {
			styled = true
		}
		plainLines[i] = p.Text
		paras = append(paras, p)
	}
	if styled {
		c.Text = strings.Join(plainLines, "\n")
		c.Paragraphs = paras
		return c
	}
	c.Text = strings.Join(plainLines, "\n")
	return c
}

func composeCalloutBlock(title, text string, bodyW uint32) Block {
	var paras []Paragraph
	if t := strings.TrimSpace(title); t != "" {
		paras = append(paras, Paragraph{
			Text:      t,
			CharStyle: &CharStyle{Bold: true, Color: composeAccentColor},
			ParaStyle: &ParaStyle{SpaceAfter: 200},
		})
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		p := Paragraph{Text: trimmed}
		applyMarkdownBold(&p)
		paras = append(paras, p)
	}
	plainParts := make([]string, len(paras))
	for i, p := range paras {
		plainParts[i] = p.Text
	}
	borders := &CellBorders{
		Left:   BorderSide{Style: "solid", Width: "1.0 mm", Color: composeAccentColor},
		Right:  BorderSide{Style: "none"},
		Top:    BorderSide{Style: "none"},
		Bottom: BorderSide{Style: "none"},
	}
	cell := Cell{
		Row:        0,
		Col:        0,
		RowSpan:    1,
		ColSpan:    1,
		Width:      bodyW,
		BgColor:    composeCalloutBg,
		Borders:    borders,
		Margin:     &BoxMargin{Left: 700, Right: 500, Top: 350, Bottom: 350},
		Text:       strings.Join(plainParts, "\n"),
		Paragraphs: paras,
	}
	return Block{
		Table: &Table{
			Rows:           1,
			Cols:           1,
			NoRepeatHeader: true,
			Cells:          []Cell{cell},
		},
	}
}

func composeCoverBlocks(cover CoverSpec, spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	hide := &PageHiding{HideHeader: true, HideFooter: true, HidePageNum: true}

	cat := strings.TrimSpace(cover.Category)
	if cat == "" {
		cat = strings.TrimSpace(spec.Org)
	}
	if cat != "" {
		blocks = append(blocks, Block{
			PageHiding: hide,
			Paragraph: &Paragraph{
				Text:      cat,
				CharStyle: &CharStyle{SizePt: 13, Bold: true, Color: composeAccentColor},
				ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 2400, SpaceAfter: 800},
			},
		})
	} else {
		blocks = append(blocks, Block{
			PageHiding: hide,
			Paragraph:  &Paragraph{Blank: true},
		})
	}

	title := strings.TrimSpace(cover.Title)
	if title == "" {
		title = strings.TrimSpace(spec.Title)
	}
	blocks = append(blocks,
		Block{Paragraph: &Paragraph{Blank: true}},
		Block{Paragraph: &Paragraph{Blank: true}},
		Block{Paragraph: &Paragraph{
			Text:      title,
			CharStyle: &CharStyle{SizePt: 22, Bold: true, Color: composeAccentColor},
			ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 1200, SpaceAfter: 600, LineSpacing: 140},
		}},
	)
	sub := strings.TrimSpace(cover.Subtitle)
	if sub == "" {
		sub = strings.TrimSpace(spec.Subtitle)
	}
	if sub != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      sub,
			CharStyle: &CharStyle{SizePt: 13, Color: composeMutedColor},
			ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 1200},
		}})
	}
	blocks = append(blocks,
		Block{Paragraph: &Paragraph{Blank: true}},
		Block{Paragraph: &Paragraph{Blank: true}},
	)

	meta := cover.Meta
	if len(meta) == 0 {
		org := strings.TrimSpace(cover.Org)
		if org == "" {
			org = strings.TrimSpace(spec.Org)
		}
		author := strings.TrimSpace(cover.Author)
		if author == "" {
			author = strings.TrimSpace(spec.Author)
		}
		date := strings.TrimSpace(cover.Date)
		if date == "" {
			date = strings.TrimSpace(spec.Date)
		}
		if org != "" {
			meta = append(meta, KeyValue{Key: "기관", Value: org})
		}
		if author != "" {
			meta = append(meta, KeyValue{Key: "작성", Value: author})
		}
		if date != "" {
			meta = append(meta, KeyValue{Key: "일자", Value: date})
		}
		if strings.TrimSpace(spec.DocNumber) != "" {
			meta = append(meta, KeyValue{Key: "문서번호", Value: strings.TrimSpace(spec.DocNumber)})
		}
	}
	if len(meta) > 0 {
		widths := distributeWidths(bodyW, []int{25, 75})
		tbl := &Table{
			Rows:           len(meta),
			Cols:           2,
			NoRepeatHeader: true,
		}
		for i, kv := range meta {
			tbl.Cells = append(tbl.Cells,
				plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, nil, ""),
				plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, nil, nil, "", nil, ""),
			)
		}
		blocks = append(blocks, Block{Table: tbl})
	}
	return blocks
}

func composeOfficialBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	meta := spec.Official
	if org := strings.TrimSpace(spec.Org); org != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      org,
			CharStyle: &CharStyle{SizePt: 18, Bold: true, Color: composeAccentColor},
			ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 800},
		}})
	}

	subj := strings.TrimSpace(spec.Title)
	if meta != nil && strings.TrimSpace(meta.Subject) != "" {
		subj = strings.TrimSpace(meta.Subject)
	}
	kvRows := []KeyValue{{Key: "수신", Value: strings.TrimSpace(meta.Recipient)}}
	if strings.TrimSpace(meta.Via) != "" {
		kvRows = append(kvRows, KeyValue{Key: "경유", Value: strings.TrimSpace(meta.Via)})
	}
	kvRows = append(kvRows, KeyValue{Key: "제목", Value: subj})

	widths := distributeWidths(bodyW, []int{18, 82})
	hdrTbl := &Table{
		Rows:           len(kvRows),
		Cols:           2,
		NoRepeatHeader: true,
	}
	for i, kv := range kvRows {
		isLast := i == len(kvRows)-1
		var borders *CellBorders
		if isLast {
			borders = &CellBorders{
				Left:   BorderSide{Style: "none"},
				Right:  BorderSide{Style: "none"},
				Top:    BorderSide{Style: "solid", Width: "0.12 mm", Color: "#000000"},
				Bottom: BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
			}
		} else {
			borders = &CellBorders{
				Left:   BorderSide{Style: "none"},
				Right:  BorderSide{Style: "none"},
				Top:    BorderSide{Style: "solid", Width: "0.12 mm", Color: "#D9E2F3"},
				Bottom: BorderSide{Style: "none"},
			}
		}
		var valStyle *CharStyle
		if isLast {
			valStyle = &CharStyle{Bold: true}
		}
		hdrTbl.Cells = append(hdrTbl.Cells,
			plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, borders, ""),
			plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, valStyle, nil, "", borders, ""),
		)
	}
	blocks = append(blocks, Block{Table: hdrTbl})

	bodyBlocks := composeSectionsBlocks(spec.Preset, spec.Sections, bodyW)
	blocks = append(blocks, bodyBlocks...)

	if len(meta.Attachments) > 0 {
		for i, att := range meta.Attachments {
			prefix := "붙임  "
			if i > 0 {
				prefix = "      "
			}
			blocks = append(blocks, Block{Paragraph: styledTextParagraph(fmt.Sprintf("%s%d. %s", prefix, i+1, strings.TrimSpace(att)), nil, &ParaStyle{SpaceBefore: 200})})
		}
	}
	if meta.ShowEndMark {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      "끝.",
			ParaStyle: &ParaStyle{SpaceBefore: 300, SpaceAfter: 600},
		}})
	}
	if sender := strings.TrimSpace(meta.Sender); sender != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      sender,
			CharStyle: &CharStyle{SizePt: 15, Bold: true},
			ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 900, SpaceAfter: 600},
		}})
	}

	var footRows []KeyValue
	if strings.TrimSpace(meta.Enforcement) != "" {
		footRows = append(footRows, KeyValue{Key: "시행", Value: strings.TrimSpace(meta.Enforcement)})
	}
	if strings.TrimSpace(meta.Contact) != "" {
		footRows = append(footRows, KeyValue{Key: "연락처", Value: strings.TrimSpace(meta.Contact)})
	}
	if strings.TrimSpace(meta.Disclosure) != "" {
		footRows = append(footRows, KeyValue{Key: "공개구분", Value: strings.TrimSpace(meta.Disclosure)})
	}
	if len(footRows) > 0 {
		ftbl := &Table{
			Rows:           len(footRows),
			Cols:           2,
			NoRepeatHeader: true,
		}
		for i, kv := range footRows {
			borders := &CellBorders{
				Left:   BorderSide{Style: "none"},
				Right:  BorderSide{Style: "none"},
				Top:    BorderSide{Style: "solid", Width: "0.12 mm", Color: "#D9E2F3"},
				Bottom: BorderSide{Style: "none"},
			}
			ftbl.Cells = append(ftbl.Cells,
				plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{SizePt: 9, Bold: true, Color: composeMutedColor}, &ParaStyle{Align: "center"}, composeLabelBg, borders, ""),
				plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, &CharStyle{SizePt: 9, Color: composeMutedColor}, nil, "", borders, ""),
			)
		}
		blocks = append(blocks, Block{Table: ftbl})
	}
	return blocks
}

func composeSummaryBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	needBreak := false
	if spec.Cover != nil && spec.Cover.Enabled {
		blocks = append(blocks, composeCoverBlocks(*spec.Cover, spec, bodyW)...)
		needBreak = true
	}

	bannerParas := []Paragraph{{
		Text:      strings.TrimSpace(spec.Title),
		CharStyle: &CharStyle{SizePt: 16, Bold: true, Color: composeAccentColor},
		ParaStyle: &ParaStyle{SpaceAfter: 200},
	}}
	if sub := strings.TrimSpace(spec.Subtitle); sub != "" {
		bannerParas = append(bannerParas, Paragraph{
			Text:      sub,
			CharStyle: &CharStyle{SizePt: 11, Color: composeMutedColor},
			ParaStyle: &ParaStyle{SpaceAfter: 150},
		})
	}
	var metaParts []string
	for _, s := range []string{spec.Org, spec.Date, spec.Author} {
		if t := strings.TrimSpace(s); t != "" {
			metaParts = append(metaParts, t)
		}
	}
	if len(metaParts) > 0 {
		bannerParas = append(bannerParas, Paragraph{
			Text:      strings.Join(metaParts, "  |  "),
			CharStyle: &CharStyle{SizePt: 9, Color: composeMutedColor},
			ParaStyle: &ParaStyle{Align: "right"},
		})
	}
	bannerText := make([]string, len(bannerParas))
	for i, p := range bannerParas {
		bannerText[i] = p.Text
	}
	banner := Block{
		PageBreak: needBreak,
		Table: &Table{
			Rows:           1,
			Cols:           1,
			NoRepeatHeader: true,
			Cells: []Cell{{
				Row:        0,
				Col:        0,
				RowSpan:    1,
				ColSpan:    1,
				Width:      bodyW,
				BgColor:    composeBannerBg,
				Margin:     &BoxMargin{Left: 700, Right: 700, Top: 450, Bottom: 450},
				Text:       strings.Join(bannerText, "\n"),
				Paragraphs: bannerParas,
				Borders: &CellBorders{
					Left:   BorderSide{Style: "none"},
					Right:  BorderSide{Style: "none"},
					Top:    BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
					Bottom: BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
				},
			}},
		},
	}
	blocks = append(blocks, banner)

	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("핵심 요약", sum, bodyW))
	}
	blocks = append(blocks, composeSectionsBlocks(spec.Preset, spec.Sections, bodyW)...)
	return blocks
}

func composePlanBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	includeCover := true
	if spec.Cover != nil && !spec.Cover.Enabled {
		includeCover = false
	}
	needBreak := false
	if includeCover {
		var cover CoverSpec
		if spec.Cover != nil {
			cover = *spec.Cover
		}
		blocks = append(blocks, composeCoverBlocks(cover, spec, bodyW)...)
		needBreak = true
	}

	bodyStart := len(blocks)
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("추진 요약", sum, bodyW))
	}
	blocks = append(blocks, composeSectionsBlocks(spec.Preset, spec.Sections, bodyW)...)
	if needBreak && len(blocks) > bodyStart {
		blocks[bodyStart].PageBreak = true
	}
	return blocks
}

func composePressBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	meta := spec.Press
	widths := distributeWidths(bodyW, []int{30, 70})
	border := &CellBorders{
		Left:   BorderSide{Style: "none"},
		Right:  BorderSide{Style: "none"},
		Top:    BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
		Bottom: BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
	}
	subLines := []string{}
	if strings.TrimSpace(spec.Org) != "" {
		subLines = append(subLines, strings.TrimSpace(spec.Org))
	}
	if meta != nil {
		if t := strings.TrimSpace(meta.ReleaseDate); t != "" {
			subLines = append(subLines, "배포: "+t)
		}
		if t := strings.TrimSpace(meta.Embargo); t != "" {
			subLines = append(subLines, "보도시점: "+t)
		}
		if t := strings.TrimSpace(meta.Department); t != "" {
			subLines = append(subLines, "담당부서: "+t)
		}
		if t := strings.TrimSpace(meta.Contact); t != "" {
			subLines = append(subLines, "연락처: "+t)
		}
	}
	rightText := strings.Join(subLines, "\n")
	if rightText == "" {
		rightText = strings.TrimSpace(spec.Date)
	}
	masthead := &Table{
		Rows:           1,
		Cols:           2,
		NoRepeatHeader: true,
		Cells: []Cell{
			plainOrStyledCell(0, 0, 1, 1, widths[0], "보 도 자 료", &CharStyle{SizePt: 18, Bold: true, Color: composeAccentColor}, &ParaStyle{Align: "center"}, composeBannerBg, border, "center"),
			plainOrStyledCell(0, 1, 1, 1, widths[1], rightText, &CharStyle{SizePt: 9, Color: composeMutedColor}, &ParaStyle{Align: "left"}, "", border, "center"),
		},
	}
	blocks = append(blocks, Block{Table: masthead})
	blocks = append(blocks, Block{Paragraph: &Paragraph{
		Text:      strings.TrimSpace(spec.Title),
		CharStyle: &CharStyle{SizePt: 18, Bold: true, Color: composeAccentColor},
		ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 600, SpaceAfter: 250},
	}})
	if sub := strings.TrimSpace(spec.Subtitle); sub != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      sub,
			CharStyle: &CharStyle{SizePt: 12, Color: composeMutedColor},
			ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 500},
		}})
	}
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("주요 내용", sum, bodyW))
	}
	blocks = append(blocks, composeSectionsBlocks(spec.Preset, spec.Sections, bodyW)...)
	if meta != nil && len(meta.Attachments) > 0 {
		for i, att := range meta.Attachments {
			prefix := "붙임  "
			if i > 0 {
				prefix = "      "
			}
			blocks = append(blocks, Block{Paragraph: styledTextParagraph(fmt.Sprintf("%s%d. %s", prefix, i+1, strings.TrimSpace(att)), nil, &ParaStyle{SpaceBefore: 200})})
		}
	}
	return blocks
}

func composeMinutesBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	meta := spec.Minutes
	bannerBorder := &CellBorders{
		Left:   BorderSide{Style: "none"},
		Right:  BorderSide{Style: "none"},
		Top:    BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
		Bottom: BorderSide{Style: "solid", Width: "0.5 mm", Color: composeAccentColor},
	}
	bannerParas := []Paragraph{
		{
			Text:      "회 의 록",
			CharStyle: &CharStyle{SizePt: 11, Bold: true, Color: composeAccentColor},
			ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 100},
		},
		{
			Text:      strings.TrimSpace(spec.Title),
			CharStyle: &CharStyle{SizePt: 17, Bold: true, Color: composeAccentColor},
			ParaStyle: &ParaStyle{Align: "center"},
		},
	}
	blocks = append(blocks, Block{
		Table: &Table{
			Rows:           1,
			Cols:           1,
			NoRepeatHeader: true,
			Cells: []Cell{{
				Row:        0,
				Col:        0,
				RowSpan:    1,
				ColSpan:    1,
				Width:      bodyW,
				BgColor:    composeBannerBg,
				Margin:     &BoxMargin{Left: 600, Right: 600, Top: 400, Bottom: 400},
				Text:       "회 의 록\n" + strings.TrimSpace(spec.Title),
				Paragraphs: bannerParas,
				Borders:    bannerBorder,
			}},
		},
	})

	var kvRows []KeyValue
	if meta != nil {
		if t := strings.TrimSpace(meta.DateTime); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "일시", Value: t})
		}
		if t := strings.TrimSpace(meta.Location); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "장소", Value: t})
		}
		if t := strings.TrimSpace(meta.Department); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "주관부서", Value: t})
		}
		if t := strings.TrimSpace(meta.Attendees); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "참석자", Value: t})
		}
		if t := strings.TrimSpace(meta.Recorder); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "작성자", Value: t})
		}
	}
	if len(kvRows) == 0 {
		if t := strings.TrimSpace(spec.Date); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "일시", Value: t})
		}
		if t := strings.TrimSpace(spec.Org); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "주관부서", Value: t})
		}
		if t := strings.TrimSpace(spec.Author); t != "" {
			kvRows = append(kvRows, KeyValue{Key: "작성자", Value: t})
		}
	}
	if len(kvRows) > 0 {
		widths := distributeWidths(bodyW, []int{20, 80})
		infoTbl := &Table{Rows: len(kvRows), Cols: 2, NoRepeatHeader: true}
		for i, kv := range kvRows {
			infoTbl.Cells = append(infoTbl.Cells,
				plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, nil, ""),
				plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, nil, nil, "", nil, ""),
			)
		}
		blocks = append(blocks, Block{Table: infoTbl})
	}
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("회의 요약", sum, bodyW))
	}
	blocks = append(blocks, composeSectionsBlocks(spec.Preset, spec.Sections, bodyW)...)

	if meta != nil && len(meta.Approvers) > 0 {
		cols := len(meta.Approvers)
		weights := make([]int, cols)
		for i := range weights {
			weights[i] = 1
		}
		widths := distributeWidths(bodyW, weights)
		signTbl := &Table{Rows: 2, Cols: cols, NoRepeatHeader: true}
		for c, role := range meta.Approvers {
			signTbl.Cells = append(signTbl.Cells,
				plainOrStyledCell(0, c, 1, 1, widths[c], strings.TrimSpace(role), &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, nil, ""),
			)
		}
		for c := range meta.Approvers {
			signTbl.Cells = append(signTbl.Cells,
				Cell{Row: 1, Col: c, RowSpan: 1, ColSpan: 1, Width: widths[c], Height: 3000, Text: ""},
			)
		}
		blocks = append(blocks, Block{Paragraph: &Paragraph{Text: "확인", CharStyle: &CharStyle{Bold: true, Color: composeAccentColor}, ParaStyle: &ParaStyle{KeepWithNext: true, SpaceBefore: 500, SpaceAfter: 120}}})
		blocks = append(blocks, Block{Table: signTbl})
	}
	return blocks
}

func composeSectionsBlocks(preset DocPreset, sections []ComposeSection, bodyW uint32) []Block {
	var blocks []Block
	pendingBreak := false
	headingSize := 13.0
	if preset == PresetPlan {
		headingSize = 14.0
	}
	for _, sec := range sections {
		if sec.PageBreak {
			pendingBreak = true
		}
		if h := strings.TrimSpace(sec.Heading); h != "" {
			level := sec.Level
			if level == 0 {
				level = 1
			}
			p := &Paragraph{
				Text:      h,
				Heading:   level,
				CharStyle: &CharStyle{SizePt: headingSize, Bold: true, Color: composeAccentColor},
				ParaStyle: &ParaStyle{KeepWithNext: true, SpaceBefore: 600, SpaceAfter: 250},
			}
			applyMarkdownBold(p)
			blocks = append(blocks, Block{Paragraph: p, PageBreak: pendingBreak})
			pendingBreak = false
		}
		for _, cb := range sec.Blocks {
			kind := strings.ToLower(strings.TrimSpace(cb.Kind))
			if kind == "" {
				if cb.Table != nil {
					kind = "table"
				} else if cb.Image != nil {
					kind = "image"
				} else if len(cb.Items) > 0 {
					kind = "list"
				} else {
					kind = "paragraph"
				}
			}
			switch kind {
			case "page_break":
				pendingBreak = true
			case "heading":
				level := cb.Level
				if level == 0 {
					level = 2
				}
				p := &Paragraph{
					Text:      strings.TrimSpace(cb.Text),
					Heading:   level,
					ParaStyle: &ParaStyle{KeepWithNext: true, SpaceBefore: 400, SpaceAfter: 200},
				}
				applyMarkdownBold(p)
				blocks = append(blocks, Block{Paragraph: p, PageBreak: pendingBreak})
				pendingBreak = false
			case "paragraph":
				var ps *ParaStyle
				if align := normalizeComposeAlign(cb.Align); align != "" {
					ps = &ParaStyle{Align: align}
				}
				p := styledTextParagraph(cb.Text, nil, ps)
				blocks = append(blocks, Block{Paragraph: p, PageBreak: pendingBreak})
				pendingBreak = false
			case "list":
				items := cb.Items
				if len(items) == 0 && strings.TrimSpace(cb.Text) != "" {
					items = []string{cb.Text}
				}
				lvl := min(max(cb.Level, 0), MaxListLevel)
				for _, item := range items {
					txt := strings.TrimSpace(item)
					if txt == "" {
						continue
					}
					if _, _, ok := listMarker(txt); !ok {
						txt = "- " + txt
					}
					p := &Paragraph{
						Text:  txt,
						Kind:  ParaList,
						Level: lvl,
					}
					applyMarkdownBold(p)
					blocks = append(blocks, Block{Paragraph: p, PageBreak: pendingBreak})
					pendingBreak = false
				}
			case "quote":
				p := &Paragraph{
					Text: strings.TrimSpace(cb.Text),
					Kind: ParaQuote,
				}
				applyMarkdownBold(p)
				blocks = append(blocks, Block{Paragraph: p, PageBreak: pendingBreak})
				pendingBreak = false
			case "code":
				blocks = append(blocks, Block{
					PageBreak: pendingBreak,
					Paragraph: &Paragraph{
						Text: cb.Text,
						Kind: ParaCode,
						Lang: strings.TrimSpace(cb.Lang),
					},
				})
				pendingBreak = false
			case "callout":
				b := composeCalloutBlock(cb.Title, cb.Text, bodyW)
				b.PageBreak = pendingBreak
				blocks = append(blocks, b)
				pendingBreak = false
			case "image":
				fmtName := strings.ToLower(strings.TrimSpace(cb.Image.Format))
				if fmtName == "jpeg" {
					fmtName = "jpg"
				}
				wMM, hMM := cb.Image.WidthMM, cb.Image.HeightMM
				if wMM <= 0 {
					wMM = 120
				}
				if hMM <= 0 {
					hMM = 70
				}
				blocks = append(blocks, Block{
					PageBreak: pendingBreak,
					Image: &Image{
						Format: fmtName,
						Data:   append([]byte(nil), cb.Image.Data...),
						Width:  mmToHWPUnit(wMM),
						Height: mmToHWPUnit(hMM),
					},
				})
				pendingBreak = false
				if capTxt := strings.TrimSpace(cb.Image.Caption); capTxt != "" {
					blocks = append(blocks, Block{Paragraph: &Paragraph{
						Text:      capTxt,
						CharStyle: &CharStyle{SizePt: 9, Color: composeMutedColor},
						ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 100, SpaceAfter: 250},
					}})
				}
			case "table":
				if capTxt := strings.TrimSpace(cb.Table.Caption); capTxt != "" {
					blocks = append(blocks, Block{
						PageBreak: pendingBreak,
						Paragraph: &Paragraph{
							Text:      capTxt,
							CharStyle: &CharStyle{Bold: true, Color: composeAccentColor},
							ParaStyle: &ParaStyle{KeepWithNext: true, SpaceBefore: 300, SpaceAfter: 120},
						},
					})
					pendingBreak = false
				}
				b := Block{
					PageBreak: pendingBreak,
					Table:     composeTable(cb.Table, bodyW),
				}
				blocks = append(blocks, b)
				pendingBreak = false
			}
		}
	}
	return blocks
}

func composeGaejosikBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	if spec.Cover != nil && spec.Cover.Enabled {
		blocks = append(blocks, composeCoverBlocks(*spec.Cover, spec, bodyW)...)
		blocks = append(blocks, Block{PageBreak: true, Paragraph: &Paragraph{Blank: true}})
	}
	if org := strings.TrimSpace(spec.Org); org != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      org,
			CharStyle: &CharStyle{SizePt: 10, Bold: true, Color: composeMutedColor},
			ParaStyle: &ParaStyle{Align: "left", SpaceAfter: 100},
		}})
	}
	blocks = append(blocks, Block{Paragraph: &Paragraph{
		Text:      strings.TrimSpace(spec.Title),
		Heading:   1,
		CharStyle: &CharStyle{SizePt: 18, Bold: true, Color: composeAccentColor},
		ParaStyle: &ParaStyle{Align: "left", SpaceAfter: 250},
	}})
	if sub := strings.TrimSpace(spec.Subtitle); sub != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      sub,
			CharStyle: &CharStyle{SizePt: 11, Color: composeMutedColor},
			ParaStyle: &ParaStyle{SpaceAfter: 300},
		}})
	}
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("핵심 요약", sum, bodyW))
	}
	// Render sections with Korean outline markers (□ / ○ / -).
	markers := []string{"□ ", "○ ", "- "}
	for si, sec := range spec.Sections {
		if sec.PageBreak && si > 0 {
			blocks = append(blocks, Block{PageBreak: true, Paragraph: &Paragraph{Blank: true}})
		}
		if h := strings.TrimSpace(sec.Heading); h != "" {
			prefix := fmt.Sprintf("%d. ", si+1)
			blocks = append(blocks, Block{Paragraph: &Paragraph{
				Text:      prefix + h,
				Heading:   2,
				CharStyle: &CharStyle{SizePt: 13, Bold: true, Color: composeAccentColor},
				ParaStyle: &ParaStyle{SpaceBefore: 350, SpaceAfter: 150},
			}})
		}
		for _, blk := range sec.Blocks {
			kind := strings.ToLower(strings.TrimSpace(blk.Kind))
			if kind == "" {
				if blk.Table != nil {
					kind = "table"
				} else if blk.Image != nil {
					kind = "image"
				} else if len(blk.Items) > 0 {
					kind = "list"
				} else {
					kind = "paragraph"
				}
			}
			switch kind {
			case "table":
				if blk.Table != nil {
					blocks = append(blocks, Block{Table: composeTable(blk.Table, bodyW)})
				}
			case "image":
				blocks = append(blocks, composeSectionsBlocks(PresetSummary, []ComposeSection{{Blocks: []ComposeBlock{blk}}}, bodyW)...)
			case "callout":
				blocks = append(blocks, composeCalloutBlock(blk.Title, blk.Text, bodyW))
			case "list":
				lvl := blk.Level
				if lvl < 0 {
					lvl = 0
				}
				if lvl >= len(markers) {
					lvl = len(markers) - 1
				}
				items := blk.Items
				if len(items) == 0 && strings.TrimSpace(blk.Text) != "" {
					items = []string{blk.Text}
				}
				for _, it := range items {
					it = strings.TrimSpace(it)
					if it == "" {
						continue
					}
					blocks = append(blocks, Block{Paragraph: &Paragraph{
						Text:      markers[lvl] + it,
						ParaStyle: &ParaStyle{MarginLeft: lvl * 600, SpaceAfter: 120},
					}})
				}
			case "page_break":
				blocks = append(blocks, Block{PageBreak: true, Paragraph: &Paragraph{Blank: true}})
			default:
				txt := strings.TrimSpace(blk.Text)
				if txt != "" {
					blocks = append(blocks, Block{Paragraph: &Paragraph{
						Text:      markers[0] + txt,
						ParaStyle: &ParaStyle{SpaceAfter: 160},
					}})
				}
			}
		}
	}
	return blocks
}

func composeBriefingBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	blocks = append(blocks, Block{Paragraph: &Paragraph{
		Text:      strings.TrimSpace(spec.Title),
		Heading:   1,
		CharStyle: &CharStyle{SizePt: 20, Bold: true, Color: composeAccentColor},
		ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 250},
	}})
	var metaRows []KeyValue
	if v := strings.TrimSpace(spec.Org); v != "" {
		metaRows = append(metaRows, KeyValue{Key: "기관", Value: v})
	}
	if spec.Briefing != nil && strings.TrimSpace(spec.Briefing.Department) != "" {
		metaRows = append(metaRows, KeyValue{Key: "담당부서", Value: strings.TrimSpace(spec.Briefing.Department)})
	}
	if v := strings.TrimSpace(spec.Date); v != "" {
		metaRows = append(metaRows, KeyValue{Key: "보고일자", Value: v})
	}
	if spec.Briefing != nil && strings.TrimSpace(spec.Briefing.Contact) != "" {
		metaRows = append(metaRows, KeyValue{Key: "연락처", Value: strings.TrimSpace(spec.Briefing.Contact)})
	}
	if len(metaRows) > 0 {
		widths := distributeWidths(bodyW, []int{22, 78})
		tbl := &Table{Rows: len(metaRows), Cols: 2, NoRepeatHeader: true}
		for i, kv := range metaRows {
			tbl.Cells = append(tbl.Cells,
				plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, nil, ""),
				plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, nil, nil, "", nil, ""),
			)
		}
		blocks = append(blocks, Block{Table: tbl})
	}
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, composeCalloutBlock("보고 요지", sum, bodyW))
	}
	if spec.Briefing != nil && len(spec.Briefing.Highlights) > 0 {
		blocks = append(blocks, composeCalloutBlock("핵심 성과", strings.Join(spec.Briefing.Highlights, "\n"), bodyW))
	}
	roman := []string{"Ⅰ", "Ⅱ", "Ⅲ", "Ⅳ", "Ⅴ", "Ⅵ", "Ⅶ", "Ⅷ", "Ⅸ", "Ⅹ"}
	for si, sec := range spec.Sections {
		if sec.PageBreak && si > 0 {
			blocks = append(blocks, Block{PageBreak: true, Paragraph: &Paragraph{Blank: true}})
		}
		if h := strings.TrimSpace(sec.Heading); h != "" {
			tag := fmt.Sprintf("%d", si+1)
			if si < len(roman) {
				tag = roman[si]
			}
			widths := distributeWidths(bodyW, []int{12, 88})
			band := &Table{Rows: 1, Cols: 2, NoRepeatHeader: true}
			band.Cells = append(band.Cells,
				plainOrStyledCell(0, 0, 1, 1, widths[0], tag, &CharStyle{Bold: true, Color: "#FFFFFF"}, &ParaStyle{Align: "center"}, composeAccentColor, nil, ""),
				plainOrStyledCell(0, 1, 1, 1, widths[1], h, &CharStyle{Bold: true, Color: composeAccentColor}, &ParaStyle{Align: "left"}, composeHeaderBg, nil, ""),
			)
			blocks = append(blocks, Block{Table: band})
		}
		if len(sec.Blocks) > 0 {
			blocks = append(blocks, composeSectionsBlocks(PresetSummary, []ComposeSection{{Blocks: sec.Blocks}}, bodyW)...)
		}
	}
	return blocks
}

func composeNoticeBlocks(spec ComposeSpec, bodyW uint32) []Block {
	var blocks []Block
	kindLabel := "공 고"
	if spec.Notice != nil && strings.TrimSpace(spec.Notice.Kind) != "" {
		kindLabel = strings.TrimSpace(spec.Notice.Kind)
	}
	banner := &Table{Rows: 1, Cols: 1, NoRepeatHeader: true}
	banner.Cells = append(banner.Cells,
		plainOrStyledCell(0, 0, 1, 1, bodyW, kindLabel+"  |  "+strings.TrimSpace(spec.Title), &CharStyle{SizePt: 15, Bold: true, Color: "#FFFFFF"}, &ParaStyle{Align: "center"}, composeAccentColor, nil, ""),
	)
	blocks = append(blocks, Block{Table: banner})

	if docNo := strings.TrimSpace(spec.DocNumber); docNo != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      "문서번호: " + docNo,
			CharStyle: &CharStyle{SizePt: 9.5, Color: composeMutedColor},
			ParaStyle: &ParaStyle{Align: "right", SpaceBefore: 120, SpaceAfter: 200},
		}})
	}
	if sum := strings.TrimSpace(spec.Summary); sum != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      sum,
			ParaStyle: &ParaStyle{SpaceAfter: 250},
		}})
	}
	var infoRows []KeyValue
	if spec.Notice != nil {
		if v := strings.TrimSpace(spec.Notice.Target); v != "" {
			infoRows = append(infoRows, KeyValue{Key: "대상", Value: v})
		}
		if v := strings.TrimSpace(spec.Notice.Schedule); v != "" {
			infoRows = append(infoRows, KeyValue{Key: "일시·기간", Value: v})
		}
		if v := strings.TrimSpace(spec.Notice.Location); v != "" {
			infoRows = append(infoRows, KeyValue{Key: "장소", Value: v})
		}
		if v := strings.TrimSpace(spec.Notice.Contact); v != "" {
			infoRows = append(infoRows, KeyValue{Key: "문의", Value: v})
		}
	}
	if len(infoRows) > 0 {
		widths := distributeWidths(bodyW, []int{22, 78})
		tbl := &Table{Rows: len(infoRows), Cols: 2, NoRepeatHeader: true}
		for i, kv := range infoRows {
			tbl.Cells = append(tbl.Cells,
				plainOrStyledCell(i, 0, 1, 1, widths[0], kv.Key, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, composeLabelBg, nil, ""),
				plainOrStyledCell(i, 1, 1, 1, widths[1], kv.Value, nil, nil, "", nil, ""),
			)
		}
		blocks = append(blocks, Block{Table: tbl})
	}
	blocks = append(blocks, composeSectionsBlocks(PresetSummary, spec.Sections, bodyW)...)
	if d := strings.TrimSpace(spec.Date); d != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      d,
			ParaStyle: &ParaStyle{Align: "center", SpaceBefore: 500, SpaceAfter: 250},
		}})
	}
	issuer := strings.TrimSpace(spec.Org)
	if spec.Notice != nil && strings.TrimSpace(spec.Notice.Issuer) != "" {
		issuer = strings.TrimSpace(spec.Notice.Issuer)
	}
	if issuer != "" {
		blocks = append(blocks, Block{Paragraph: &Paragraph{
			Text:      issuer,
			CharStyle: &CharStyle{SizePt: 15, Bold: true},
			ParaStyle: &ParaStyle{Align: "center", SpaceAfter: 200},
		}})
	}
	return blocks
}

func normalizeComposeAlign(align string) string {
	switch strings.ToLower(strings.TrimSpace(align)) {
	case "left", "center", "right":
		return strings.ToLower(strings.TrimSpace(align))
	default:
		return ""
	}
}

func composeTable(spec *ComposeTable, bodyW uint32) *Table {
	rows, cols := composeTableDims(spec)
	weights := spec.ColWeights
	if len(weights) == 0 {
		weights = make([]int, cols)
		for i := range weights {
			weights[i] = 1
		}
	}
	widths := distributeWidths(bodyW, weights)

	headerBg := strings.ToUpper(strings.TrimSpace(spec.HeaderBg))
	if headerBg == "" {
		headerBg = composeHeaderBg
	}
	repeatHeader := true
	if spec.RepeatHeader != nil {
		repeatHeader = *spec.RepeatHeader
	}
	tbl := &Table{
		Rows:           rows,
		Cols:           cols,
		NoRepeatHeader: !repeatHeader,
	}

	rIdx := 0
	if len(spec.Headers) > 0 {
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(spec.Headers) {
				txt = spec.Headers[c]
			}
			tbl.Cells = append(tbl.Cells, plainOrStyledCell(rIdx, c, 1, 1, widths[c], txt, &CharStyle{Bold: true}, &ParaStyle{Align: "center"}, headerBg, nil, ""))
		}
		rIdx++
	}
	for _, row := range spec.Rows {
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(row) {
				txt = row[c]
			}
			var ps *ParaStyle
			if c < len(spec.Aligns) {
				if al := normalizeComposeAlign(spec.Aligns[c]); al != "" {
					ps = &ParaStyle{Align: al}
				}
			}
			tbl.Cells = append(tbl.Cells, plainOrStyledCell(rIdx, c, 1, 1, widths[c], txt, nil, ps, "", nil, ""))
		}
		rIdx++
	}
	for _, cell := range spec.Cells {
		rs, cs := cell.RowSpan, cell.ColSpan
		if rs <= 0 {
			rs = 1
		}
		if cs <= 0 {
			cs = 1
		}
		var charStyle *CharStyle
		if cell.Bold {
			charStyle = &CharStyle{Bold: true}
		}
		var paraStyle *ParaStyle
		if al := normalizeComposeAlign(cell.Align); al != "" {
			paraStyle = &ParaStyle{Align: al}
		} else if cell.Col < len(spec.Aligns) {
			if al := normalizeComposeAlign(spec.Aligns[cell.Col]); al != "" {
				paraStyle = &ParaStyle{Align: al}
			}
		}
		bg := strings.ToUpper(strings.TrimSpace(cell.BgColor))
		tbl.Cells = append(tbl.Cells, plainOrStyledCell(cell.Row, cell.Col, rs, cs, spanWidth(widths, cell.Col, cs), cell.Text, charStyle, paraStyle, bg, nil, cell.VertAlign))
	}
	return tbl
}
