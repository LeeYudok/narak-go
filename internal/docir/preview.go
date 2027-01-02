package docir

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// LayoutIssue describes a potential layout problem found by offline analysis.
type LayoutIssue struct {
	Severity string // "error" or "warning"
	Code     string
	Message  string
	Section  int
}

// PageEstimate summarizes one estimated rendered page.
type PageEstimate struct {
	Section       int
	Page          int
	Blocks        int
	Tables        int
	Images        int
	HeaderHidden  bool
	FooterHidden  bool
	PageNumHidden bool
}

// LayoutReport holds offline pagination estimates and lint findings.
type LayoutReport struct {
	EstimatedPages    int
	PrintableWidthMM  float64
	PrintableHeightMM float64
	Pages             []PageEstimate
	Issues            []LayoutIssue
}

type layoutPage struct {
	secIdx        int
	pageNo        int
	pageW, pageH  float64 // points
	ml, mr        float64 // points
	mt, mb        float64 // points
	header        string
	footer        string
	pageNum       bool
	headerHidden  bool
	footerHidden  bool
	pageNumHidden bool
	items         []pageItem
}

type pageItem struct {
	y, h  float64
	block Block
}

func hwpUnitToPt(v uint32) float64 {
	return float64(v) / 100.0
}

func hwpUnitToMM(v uint32) float64 {
	return float64(v) * 25.4 / 7200.0
}

func effectivePageDef(pd *PageDef) PageDef {
	out := PageDef{
		Width:        59528,
		Height:       84188,
		MarginLeft:   8504,
		MarginRight:  8504,
		MarginTop:    5668,
		MarginBottom: 4252,
		HeaderMargin: 4252,
		FooterMargin: 4252,
	}
	if pd == nil {
		return out
	}
	if pd.Width > 0 {
		out.Width = pd.Width
	}
	if pd.Height > 0 {
		out.Height = pd.Height
	}
	if pd.MarginLeft > 0 {
		out.MarginLeft = pd.MarginLeft
	}
	if pd.MarginRight > 0 {
		out.MarginRight = pd.MarginRight
	}
	if pd.MarginTop > 0 {
		out.MarginTop = pd.MarginTop
	}
	if pd.MarginBottom > 0 {
		out.MarginBottom = pd.MarginBottom
	}
	if pd.HeaderMargin > 0 {
		out.HeaderMargin = pd.HeaderMargin
	}
	if pd.FooterMargin > 0 {
		out.FooterMargin = pd.FooterMargin
	}
	out.Landscape = pd.Landscape
	if out.Landscape && out.Height > out.Width {
		out.Width, out.Height = out.Height, out.Width
	}
	return out
}

func findPlaceholders(s string) []string {
	var out []string
	rest := s
	for {
		i := strings.Index(rest, "{{")
		if i < 0 {
			break
		}
		rest = rest[i+2:]
		j := strings.Index(rest, "}}")
		if j < 0 {
			break
		}
		name := strings.TrimSpace(rest[:j])
		if name != "" {
			out = append(out, "{{"+name+"}}")
		}
		rest = rest[j+2:]
	}
	return out
}

func textDisplayWidthPt(s string, sizePt float64) float64 {
	w := 0.0
	for _, r := range s {
		if r >= 0x1100 {
			w += sizePt
		} else {
			w += sizePt * 0.52
		}
	}
	return w
}

func wrapLinesByWidth(text string, maxWidthPt, sizePt float64) []string {
	if maxWidthPt <= sizePt {
		maxWidthPt = sizePt * 4
	}
	var lines []string
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if rawLine == "" {
			lines = append(lines, "")
			continue
		}
		var cur strings.Builder
		curW := 0.0
		for _, r := range rawLine {
			rw := sizePt * 0.52
			if r >= 0x1100 {
				rw = sizePt
			}
			if curW+rw > maxWidthPt && cur.Len() > 0 {
				lines = append(lines, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += rw
		}
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
		}
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func paraFontSize(p *Paragraph) float64 {
	if p.CharStyle != nil && p.CharStyle.SizePt > 0 {
		return p.CharStyle.SizePt
	}
	switch p.Heading {
	case 1:
		return 16
	case 2:
		return 14
	case 3:
		return 12
	case 4, 5, 6:
		return 11
	}
	if p.Kind == ParaCode {
		return 9.5
	}
	return 10
}

func estimateParagraphHeight(p *Paragraph, bodyW float64) float64 {
	sz := paraFontSize(p)
	lineRatio := 1.55
	if p.ParaStyle != nil && p.ParaStyle.LineSpacing > 0 && p.ParaStyle.LineSpacingType == "" {
		lineRatio = float64(p.ParaStyle.LineSpacing) / 100.0
	}
	if p.Blank {
		return sz * lineRatio
	}
	lines := wrapLinesByWidth(p.Text, bodyW, sz)
	before, after := 0.0, 2.0
	if p.ParaStyle != nil {
		before = float64(p.ParaStyle.SpaceBefore) / 100.0
		after = float64(p.ParaStyle.SpaceAfter) / 100.0
	}
	return before + float64(len(lines))*sz*lineRatio + after
}

func tableColumnWidthsPt(t *Table, bodyW float64) []float64 {
	cols := t.Cols
	if cols <= 0 {
		return nil
	}
	colW := make([]float64, cols)
	hasExplicit := false
	for _, c := range t.Cells {
		if c.Row == 0 && c.Width > 0 && c.Col >= 0 && c.Col < cols {
			cs := c.ColSpan
			if cs < 1 {
				cs = 1
			}
			per := hwpUnitToPt(c.Width) / float64(cs)
			for k := c.Col; k < c.Col+cs && k < cols; k++ {
				colW[k] = per
			}
			hasExplicit = true
		}
	}
	if !hasExplicit {
		w := bodyW / float64(cols)
		for i := range colW {
			colW[i] = w
		}
	}
	return colW
}

func estimateRowHeightsPt(t *Table, colW []float64) []float64 {
	if t.Rows <= 0 {
		return nil
	}
	rowH := make([]float64, t.Rows)
	for r := range rowH {
		rowH[r] = 20
	}
	for _, c := range t.Cells {
		if c.Row < 0 || c.Row >= t.Rows {
			continue
		}
		rs := c.RowSpan
		if rs < 1 {
			rs = 1
		}
		if rs > 1 {
			continue
		}
		w := 40.0
		if c.Col >= 0 && c.Col < len(colW) {
			cs := c.ColSpan
			if cs < 1 {
				cs = 1
			}
			w = 0
			for k := c.Col; k < c.Col+cs && k < len(colW); k++ {
				w += colW[k]
			}
		}
		h := 20.0
		if c.Height > 0 {
			h = hwpUnitToPt(c.Height)
		}
		contentH := 8.0
		if len(c.Paragraphs) > 0 {
			for i := range c.Paragraphs {
				contentH += estimateParagraphHeight(&c.Paragraphs[i], max(w-8, 12))
			}
		} else {
			lines := wrapLinesByWidth(c.Text, max(w-8, 12), 10)
			contentH += float64(len(lines)) * 14.5
		}
		if contentH > h {
			h = contentH
		}
		if h > rowH[c.Row] {
			rowH[c.Row] = h
		}
	}
	return rowH
}

func estimateBlockHeight(blk Block, bodyW float64) float64 {
	switch {
	case blk.Paragraph != nil:
		return estimateParagraphHeight(blk.Paragraph, bodyW)
	case blk.Table != nil:
		colW := tableColumnWidthsPt(blk.Table, bodyW)
		rowH := estimateRowHeightsPt(blk.Table, colW)
		total := 6.0
		for _, h := range rowH {
			total += h
		}
		return total
	case blk.Image != nil:
		w := hwpUnitToPt(blk.Image.Width)
		h := hwpUnitToPt(blk.Image.Height)
		if w <= 0 {
			w = min(bodyW, 240)
		}
		if h <= 0 {
			h = 120
		}
		if w > bodyW && w > 0 {
			h = h * (bodyW / w)
		}
		return h + 8
	default:
		return 0
	}
}

func layoutDocument(doc *Document) ([]layoutPage, LayoutReport) {
	var pages []layoutPage
	var report LayoutReport
	if doc == nil {
		return pages, report
	}

	globalPage := 0
	for si, sec := range doc.Sections {
		pd := effectivePageDef(sec.PageDef)
		pageW, pageH := hwpUnitToPt(pd.Width), hwpUnitToPt(pd.Height)
		ml, mr := hwpUnitToPt(pd.MarginLeft), hwpUnitToPt(pd.MarginRight)
		mt, mb := hwpUnitToPt(pd.MarginTop), hwpUnitToPt(pd.MarginBottom)
		bodyW := max(pageW-ml-mr, 40)
		bodyH := max(pageH-mt-mb, 40)
		if si == 0 {
			report.PrintableWidthMM = math.Round(hwpUnitToMM(pd.Width-pd.MarginLeft-pd.MarginRight)*10) / 10
			report.PrintableHeightMM = math.Round(hwpUnitToMM(pd.Height-pd.MarginTop-pd.MarginBottom)*10) / 10
		}

		header := sec.Header
		if header == "" && len(sec.Headers) > 0 && len(sec.Headers[0].Paragraphs) > 0 {
			header = sec.Headers[0].Paragraphs[0].Text
		}
		footer := sec.Footer
		if footer == "" && len(sec.Footers) > 0 && len(sec.Footers[0].Paragraphs) > 0 {
			footer = sec.Footers[0].Paragraphs[0].Text
		}

		if len(sec.Blocks) == 0 {
			report.Issues = append(report.Issues, LayoutIssue{
				Severity: "warning",
				Code:     "empty_section",
				Message:  fmt.Sprintf("section %d has no content blocks", si),
				Section:  si,
			})
			globalPage++
			pages = append(pages, layoutPage{
				secIdx: si, pageNo: globalPage, pageW: pageW, pageH: pageH,
				ml: ml, mr: mr, mt: mt, mb: mb,
				header: header, footer: footer, pageNum: sec.PageNum || sec.PageNumDef != nil,
			})
			continue
		}

		// Lint checks across section blocks.
		seenPlaceholder := make(map[string]bool)
		for _, blk := range sec.Blocks {
			if blk.Paragraph != nil {
				for _, ph := range findPlaceholders(blk.Paragraph.Text) {
					if !seenPlaceholder[ph] {
						seenPlaceholder[ph] = true
						report.Issues = append(report.Issues, LayoutIssue{
							Severity: "warning",
							Code:     "unreplaced_placeholder",
							Message:  fmt.Sprintf("unreplaced placeholder %s", ph),
							Section:  si,
						})
					}
				}
			}
			if blk.Table != nil {
				var row0W uint32
				for _, c := range blk.Table.Cells {
					if c.Row == 0 && c.Width > 0 {
						row0W += c.Width
					}
					for _, ph := range findPlaceholders(c.Text) {
						if !seenPlaceholder[ph] {
							seenPlaceholder[ph] = true
							report.Issues = append(report.Issues, LayoutIssue{
								Severity: "warning",
								Code:     "unreplaced_placeholder",
								Message:  fmt.Sprintf("unreplaced placeholder %s", ph),
								Section:  si,
							})
						}
					}
				}
				if row0W > pd.Width-pd.MarginLeft-pd.MarginRight+50 {
					report.Issues = append(report.Issues, LayoutIssue{
						Severity: "error",
						Code:     "table_width_overflow",
						Message:  fmt.Sprintf("table width %.1fmm exceeds printable width %.1fmm", hwpUnitToMM(row0W), hwpUnitToMM(pd.Width-pd.MarginLeft-pd.MarginRight)),
						Section:  si,
					})
				}
				if hasOverlappingCells(blk.Table) {
					report.Issues = append(report.Issues, LayoutIssue{
						Severity: "error",
						Code:     "cell_span_overlap",
						Message:  "table contains overlapping or out-of-bounds cell spans",
						Section:  si,
					})
				}
			}
			if blk.Image != nil && len(blk.Image.Data) == 0 {
				report.Issues = append(report.Issues, LayoutIssue{
					Severity: "error",
					Code:     "empty_image",
					Message:  "image block has no binary data",
					Section:  si,
				})
			}
		}

		newPage := func() layoutPage {
			globalPage++
			return layoutPage{
				secIdx: si, pageNo: globalPage, pageW: pageW, pageH: pageH,
				ml: ml, mr: mr, mt: mt, mb: mb,
				header: header, footer: footer, pageNum: sec.PageNum || sec.PageNumDef != nil,
			}
		}
		cur := newPage()
		curY := 0.0
		for bi, blk := range sec.Blocks {
			forceBreak := blk.PageBreak || (blk.Paragraph != nil && blk.Paragraph.ParaStyle != nil && blk.Paragraph.ParaStyle.PageBreakBefore)
			if bi > 0 && forceBreak && len(cur.items) > 0 {
				pages = append(pages, cur)
				cur = newPage()
				curY = 0
			}
			h := estimateBlockHeight(blk, bodyW)
			if curY > 0 && curY+h > bodyH {
				pages = append(pages, cur)
				cur = newPage()
				curY = 0
			}
			if blk.PageHiding != nil {
				cur.headerHidden = cur.headerHidden || blk.PageHiding.HideHeader
				cur.footerHidden = cur.footerHidden || blk.PageHiding.HideFooter
				cur.pageNumHidden = cur.pageNumHidden || blk.PageHiding.HidePageNum
			}
			cur.items = append(cur.items, pageItem{y: curY, h: h, block: blk})
			curY += h
		}
		pages = append(pages, cur)
	}

	report.EstimatedPages = len(pages)
	for _, pg := range pages {
		est := PageEstimate{
			Section:       pg.secIdx,
			Page:          pg.pageNo,
			Blocks:        len(pg.items),
			HeaderHidden:  pg.headerHidden,
			FooterHidden:  pg.footerHidden,
			PageNumHidden: pg.pageNumHidden,
		}
		for _, it := range pg.items {
			if it.block.Table != nil {
				est.Tables++
			}
			if it.block.Image != nil {
				est.Images++
			}
		}
		report.Pages = append(report.Pages, est)
	}
	return pages, report
}

func hasOverlappingCells(t *Table) bool {
	if t.Rows <= 0 || t.Cols <= 0 {
		return false
	}
	occ := make([][]bool, t.Rows)
	for r := range occ {
		occ[r] = make([]bool, t.Cols)
	}
	for _, c := range t.Cells {
		rs, cs := c.RowSpan, c.ColSpan
		if rs < 1 {
			rs = 1
		}
		if cs < 1 {
			cs = 1
		}
		if c.Row < 0 || c.Col < 0 || c.Row+rs > t.Rows || c.Col+cs > t.Cols {
			return true
		}
		for rr := c.Row; rr < c.Row+rs; rr++ {
			for cc := c.Col; cc < c.Col+cs; cc++ {
				if occ[rr][cc] {
					return true
				}
				occ[rr][cc] = true
			}
		}
	}
	return false
}

// AnalyzeLayout returns offline pagination estimates and layout lint findings.
func AnalyzeLayout(doc *Document) LayoutReport {
	_, report := layoutDocument(doc)
	return report
}

// RenderPreviewSVGs renders one self-contained SVG page per estimated page.
// The output is an offline structural estimate, not a Hancom Office rendering.
func RenderPreviewSVGs(doc *Document) ([]string, LayoutReport) {
	pages, report := layoutDocument(doc)
	svgs := make([]string, 0, len(pages))
	for _, pg := range pages {
		svgs = append(svgs, renderPageSVG(pg, report.EstimatedPages))
	}
	return svgs, report
}

func renderPageSVG(pg layoutPage, totalPages int) string {
	var b strings.Builder
	bodyW := max(pg.pageW-pg.ml-pg.mr, 40)
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.1f %.1f" width="%.1f" height="%.1f" font-family="sans-serif">`+"\n",
		pg.pageW, pg.pageH, pg.pageW, pg.pageH)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="#FFFFFF" stroke="#CBD5E1" stroke-width="1"/>`+"\n", pg.pageW, pg.pageH)
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="none" stroke="#E2E8F0" stroke-width="0.5" stroke-dasharray="3,3"/>`+"\n",
		pg.ml, pg.mt, bodyW, max(pg.pageH-pg.mt-pg.mb, 40))

	if pg.header != "" && !pg.headerHidden {
		hy := max(pg.mt*0.65, 14)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="8" fill="#64748B">%s</text>`+"\n",
			pg.ml, hy, EscapeXML(pg.header))
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#CBD5E1" stroke-width="0.5"/>`+"\n",
			pg.ml, hy+4, pg.pageW-pg.mr, hy+4)
	}

	for _, it := range pg.items {
		y := pg.mt + it.y
		switch {
		case it.block.Paragraph != nil:
			renderParagraphSVG(&b, it.block.Paragraph, pg.ml, y, bodyW)
		case it.block.Table != nil:
			renderTableSVG(&b, it.block.Table, pg.ml, y, bodyW)
		case it.block.Image != nil && len(it.block.Image.Data) > 0:
			renderImageSVG(&b, it.block.Image, pg.ml, y, bodyW)
		}
	}

	if pg.footer != "" && !pg.footerHidden {
		fy := pg.pageH - pg.mb*0.45
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#CBD5E1" stroke-width="0.5"/>`+"\n",
			pg.ml, fy-11, pg.pageW-pg.mr, fy-11)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="8" fill="#64748B">%s</text>`+"\n",
			pg.ml, fy, EscapeXML(pg.footer))
	}
	if pg.pageNum && !pg.pageNumHidden {
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="8.5" fill="#475569" text-anchor="middle">- %d / %d -</text>`+"\n",
			pg.pageW/2, pg.pageH-pg.mb*0.45, pg.pageNo, totalPages)
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="6.5" fill="#94A3B8" text-anchor="end">narak preview (not Hancom renderer)</text>`+"\n",
		pg.pageW-pg.mr, pg.pageH-6)
	b.WriteString("</svg>\n")
	return b.String()
}

func renderParagraphSVG(b *strings.Builder, p *Paragraph, x, y, maxW float64) {
	if p.Blank {
		return
	}
	sz := paraFontSize(p)
	fill := "#111827"
	if p.CharStyle != nil && p.CharStyle.Color != "" {
		fill = p.CharStyle.Color
	} else if p.Kind == ParaQuote {
		fill = "#555555"
	}
	weight := "normal"
	if p.Heading > 0 || (p.CharStyle != nil && p.CharStyle.Bold) {
		weight = "bold"
	}
	style := "normal"
	if p.CharStyle != nil && p.CharStyle.Italic {
		style = "italic"
	}
	anchor := "start"
	tx := x
	if p.ParaStyle != nil {
		switch p.ParaStyle.Align {
		case "center":
			anchor = "middle"
			tx = x + maxW/2
		case "right":
			anchor = "end"
			tx = x + maxW
		}
	}
	indentX := 0.0
	if p.Kind == ParaList {
		indentX = float64(p.Level+1) * 10
	} else if p.Kind == ParaQuote {
		indentX = 10
	}
	lines := wrapLinesByWidth(p.Text, max(maxW-indentX, 20), sz)
	lineStep := sz * 1.45
	if p.Kind == ParaCode {
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#F2F2F2"/>`+"\n",
			x, y, maxW, float64(len(lines))*lineStep+6)
	} else if p.Kind == ParaQuote {
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="2.5" height="%.1f" rx="1" fill="#94A3B8"/>`+"\n",
			x+2, y+1, max(float64(len(lines))*lineStep-2, sz))
	}
	if len(p.Runs) > 0 {
		wrappedRuns := wrapRunsByWidth(p.Runs, max(maxW-indentX, 20), sz)
		for i, rline := range wrappedRuns {
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="%.1f" text-anchor="%s">`, tx+indentX, y+sz+2+float64(i)*lineStep, sz, anchor)
			for _, r := range rline {
				rw, rs, rf, dec := weight, style, fill, ""
				if r.CharStyle != nil {
					if r.CharStyle.Bold {
						rw = "bold"
					}
					if r.CharStyle.Italic {
						rs = "italic"
					}
					if r.CharStyle.Color != "" {
						rf = r.CharStyle.Color
					}
					if r.CharStyle.Underline {
						dec = ` text-decoration="underline"`
					}
				}
				fmt.Fprintf(b, `<tspan font-weight="%s" font-style="%s" fill="%s"%s>%s</tspan>`, rw, rs, EscapeXML(rf), dec, EscapeXML(r.Text))
			}
			b.WriteString("</text>\n")
		}
		return
	}
	for i, line := range lines {
		dec := ""
		if p.CharStyle != nil && p.CharStyle.Underline {
			dec = ` text-decoration="underline"`
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="%.1f" font-weight="%s" font-style="%s" fill="%s" text-anchor="%s"%s>%s</text>`+"\n",
			tx+indentX, y+sz+2+float64(i)*lineStep, sz, weight, style, EscapeXML(fill), anchor, dec, EscapeXML(line))
	}
}

func wrapRunsByWidth(runs []TextRun, maxW, fontSize float64) [][]TextRun {
	if len(runs) == 0 {
		return nil
	}
	var lines [][]TextRun
	var cur []TextRun
	curW := 0.0
	flush := func() {
		lines = append(lines, cur)
		cur = nil
		curW = 0
	}
	appendPiece := func(text string, cs *CharStyle) {
		if text == "" {
			return
		}
		if len(cur) > 0 && cur[len(cur)-1].CharStyle == cs {
			cur[len(cur)-1].Text += text
			return
		}
		cur = append(cur, TextRun{Text: text, CharStyle: cs})
	}
	for _, r := range runs {
		for _, ch := range r.Text {
			if ch == '\r' {
				continue
			}
			if ch == '\n' {
				flush()
				continue
			}
			cw := approxCharWidth(ch, fontSize)
			if curW+cw > maxW && len(cur) > 0 {
				flush()
			}
			appendPiece(string(ch), r.CharStyle)
			curW += cw
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}

func approxCharWidth(ch rune, fontSize float64) float64 {
	if ch == ' ' || ch == '\t' {
		return fontSize * 0.30
	}
	if ch < 0x80 {
		return fontSize * 0.56
	}
	return fontSize * 0.96
}

func renderTableSVG(b *strings.Builder, t *Table, x, y, bodyW float64) {
	colW := tableColumnWidthsPt(t, bodyW)
	rowH := estimateRowHeightsPt(t, colW)
	if len(colW) == 0 || len(rowH) == 0 {
		return
	}
	colX := make([]float64, len(colW))
	for i := 1; i < len(colX); i++ {
		colX[i] = colX[i-1] + colW[i-1]
	}
	rowY := make([]float64, len(rowH))
	for i := 1; i < len(rowY); i++ {
		rowY[i] = rowY[i-1] + rowH[i-1]
	}

	cells := append([]Cell(nil), t.Cells...)
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Row != cells[j].Row {
			return cells[i].Row < cells[j].Row
		}
		return cells[i].Col < cells[j].Col
	})
	for _, c := range cells {
		if c.Row < 0 || c.Row >= len(rowH) || c.Col < 0 || c.Col >= len(colW) {
			continue
		}
		rs, cs := c.RowSpan, c.ColSpan
		if rs < 1 {
			rs = 1
		}
		if cs < 1 {
			cs = 1
		}
		cx := x + colX[c.Col]
		cy := y + rowY[c.Row]
		cw := 0.0
		for k := c.Col; k < c.Col+cs && k < len(colW); k++ {
			cw += colW[k]
		}
		ch := 0.0
		for k := c.Row; k < c.Row+rs && k < len(rowH); k++ {
			ch += rowH[k]
		}
		fill := "none"
		if c.BgColor != "" {
			fill = c.BgColor
		}
		stroke := "#334155"
		strokeW := "0.6"
		switch strings.ToLower(c.Border) {
		case "none":
			stroke = "none"
		case "thick", "double":
			strokeW = "1.2"
		}
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="%s" stroke-width="%s"/>`+"\n",
			cx, cy, cw, ch, EscapeXML(fill), stroke, strokeW)

		if len(c.Paragraphs) > 0 {
			contentH := 0.0
			for i := range c.Paragraphs {
				contentH += estimateParagraphHeight(&c.Paragraphs[i], max(cw-8, 12))
			}
			py := cy + 4
			switch strings.ToLower(c.VertAlign) {
			case "middle", "center":
				if ch > contentH {
					py = cy + (ch-contentH)/2
				}
			case "bottom":
				if ch > contentH+4 {
					py = cy + ch - contentH - 4
				}
			}
			for i := range c.Paragraphs {
				p := &c.Paragraphs[i]
				renderParagraphSVG(b, p, cx+4, py, max(cw-8, 12))
				py += estimateParagraphHeight(p, max(cw-8, 12))
			}
		} else if c.Text != "" {
			lines := wrapLinesByWidth(c.Text, max(cw-8, 12), 9.5)
			contentH := float64(len(lines)) * 13
			py := cy + 13
			switch strings.ToLower(c.VertAlign) {
			case "middle", "center":
				if ch > contentH {
					py = cy + (ch-contentH)/2 + 9.5
				}
			case "bottom":
				if ch > contentH+4 {
					py = cy + ch - contentH - 4 + 9.5
				}
			}
			anchor := "start"
			tx := cx + 4
			cFill := "#111827"
			cWeight := "normal"
			for i, line := range lines {
				fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="9.5" font-weight="%s" fill="%s" text-anchor="%s">%s</text>`+"\n",
					tx, py+float64(i)*13, cWeight, cFill, anchor, EscapeXML(line))
			}
		}
	}
}

func renderImageSVG(b *strings.Builder, img *Image, x, y, bodyW float64) {
	w := hwpUnitToPt(img.Width)
	h := hwpUnitToPt(img.Height)
	if w <= 0 {
		w = min(bodyW, 240)
	}
	if h <= 0 {
		h = 120
	}
	if w > bodyW && w > 0 {
		h = h * (bodyW / w)
		w = bodyW
	}
	mime := "image/png"
	switch strings.ToLower(img.Format) {
	case "jpg", "jpeg":
		mime = "image/jpeg"
	case "gif":
		mime = "image/gif"
	case "bmp":
		mime = "image/bmp"
	}
	fmt.Fprintf(b, `<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:%s;base64,%s"/>`+"\n",
		x, y, w, h, mime, encodeBase64(img.Data))
}

// RenderPreviewHTML wraps SVG pages and layout lint findings in an offline HTML gallery.
func RenderPreviewHTML(title string, svgs []string, report LayoutReport) string {
	var b strings.Builder
	if strings.TrimSpace(title) == "" {
		title = "narak preview"
	}
	b.WriteString("<!doctype html>\n<html lang=\"ko\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", EscapeXML(title))
	b.WriteString("<style>body{font-family:sans-serif;background:#f1f5f9;margin:24px;color:#0f172a}.meta{background:#fff;padding:12px 16px;border-radius:8px;margin-bottom:16px}.page{background:#fff;display:inline-block;margin:0 16px 24px 0;box-shadow:0 2px 8px rgba(0,0,0,.12)}.warn{color:#b45309}.err{color:#b91c1c}</style>\n</head>\n<body>\n")
	fmt.Fprintf(&b, "<h1>%s</h1>\n", EscapeXML(title))
	fmt.Fprintf(&b, `<div class="meta">추정 쪽수: %d | 인쇄 영역: %.1fmm × %.1fmm | 한컴 실기 검토: not_verified (오프라인 SVG 추정치)</div>`+"\n",
		report.EstimatedPages, report.PrintableWidthMM, report.PrintableHeightMM)
	if len(report.Issues) > 0 {
		b.WriteString(`<div class="meta"><ul>` + "\n")
		for _, iss := range report.Issues {
			cls := "warn"
			if iss.Severity == "error" {
				cls = "err"
			}
			fmt.Fprintf(&b, `<li class="%s">[%s] %s: %s</li>`+"\n", cls, EscapeXML(iss.Severity), EscapeXML(iss.Code), EscapeXML(iss.Message))
		}
		b.WriteString("</ul></div>\n")
	}
	for i, svg := range svgs {
		fmt.Fprintf(&b, `<div class="page" data-page="%d">%s</div>`+"\n", i+1, svg)
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

const base64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

func encodeBase64(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	var out strings.Builder
	out.Grow(((len(src) + 2) / 3) * 4)
	for i := 0; i < len(src); i += 3 {
		v := uint32(src[i]) << 16
		rem := len(src) - i
		if rem > 1 {
			v |= uint32(src[i+1]) << 8
		}
		if rem > 2 {
			v |= uint32(src[i+2])
		}
		out.WriteByte(base64Alphabet[(v>>18)&0x3f])
		out.WriteByte(base64Alphabet[(v>>12)&0x3f])
		if rem > 1 {
			out.WriteByte(base64Alphabet[(v>>6)&0x3f])
		} else {
			out.WriteByte('=')
		}
		if rem > 2 {
			out.WriteByte(base64Alphabet[v&0x3f])
		} else {
			out.WriteByte('=')
		}
	}
	return out.String()
}

var _ = utf8.RuneCountInString
