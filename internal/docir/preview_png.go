package docir

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"
)

const pngPreviewScale = 1.5

// RenderPreviewPNGs renders one self-contained pure-Go raster PNG per estimated
// page. Text lines are rendered as proportional ink bars reflecting real line
// wrapping, headings, bold weights, alignment, and colors, while tables,
// cell backgrounds, borders, quote/code boxes, and PNG images are drawn at
// their layout coordinates.
func RenderPreviewPNGs(doc *Document) ([][]byte, LayoutReport) {
	pages, report := layoutDocument(doc)
	out := make([][]byte, 0, len(pages))
	for _, pg := range pages {
		out = append(out, renderPagePNG(pg))
	}
	return out, report
}

func renderPagePNG(pg layoutPage) []byte {
	w := max(int(math.Round(pg.pageW*pngPreviewScale)), 60)
	h := max(int(math.Round(pg.pageH*pngPreviewScale)), 80)
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	border := color.RGBA{R: 203, G: 213, B: 225, A: 255}
	guide := color.RGBA{R: 226, G: 232, B: 240, A: 255}
	fillRect(img, 0, 0, w, h, white)
	strokeRect(img, 0, 0, w, h, 1, border)

	ml := int(math.Round(pg.ml * pngPreviewScale))
	mr := int(math.Round(pg.mr * pngPreviewScale))
	mt := int(math.Round(pg.mt * pngPreviewScale))
	mb := int(math.Round(pg.mb * pngPreviewScale))
	bodyW := max(pg.pageW-pg.ml-pg.mr, 40)
	strokeRect(img, ml, mt, max(w-ml-mr, 40), max(h-mt-mb, 40), 1, guide)

	if pg.header != "" && !pg.headerHidden {
		hy := int(math.Round(max(pg.mt*0.65, 14) * pngPreviewScale))
		drawTextBar(img, ml, max(hy-8, 4), int(math.Round(min(float64(len([]rune(pg.header)))*4.8, bodyW)*pngPreviewScale)), 5, color.RGBA{R: 100, G: 116, B: 139, A: 255})
		fillRect(img, ml, hy+5, max(w-ml-mr, 40), 1, border)
	}

	for _, it := range pg.items {
		y := pg.mt + it.y
		switch {
		case it.block.Paragraph != nil:
			renderParagraphPNG(img, it.block.Paragraph, pg.ml, y, bodyW)
		case it.block.Table != nil:
			renderTablePNG(img, it.block.Table, pg.ml, y, bodyW)
		case it.block.Image != nil && len(it.block.Image.Data) > 0:
			renderImagePNG(img, it.block.Image, pg.ml, y, bodyW)
		}
	}

	if pg.footer != "" && !pg.footerHidden {
		fy := int(math.Round((pg.pageH - pg.mb*0.45) * pngPreviewScale))
		fillRect(img, ml, max(fy-14, 4), max(w-ml-mr, 40), 1, border)
		drawTextBar(img, ml, max(fy-8, 4), int(math.Round(min(float64(len([]rune(pg.footer)))*4.8, bodyW)*pngPreviewScale)), 5, color.RGBA{R: 100, G: 116, B: 139, A: 255})
	}
	if pg.pageNum && !pg.pageNumHidden {
		fy := int(math.Round((pg.pageH - pg.mb*0.45) * pngPreviewScale))
		barW := 38
		drawTextBar(img, (w-barW)/2, max(fy-7, 4), barW, 5, color.RGBA{R: 71, G: 85, B: 105, A: 255})
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func renderParagraphPNG(img *image.RGBA, p *Paragraph, x, y, maxW float64) {
	if p.Blank {
		return
	}
	sz := paraFontSize(p)
	col := color.RGBA{R: 17, G: 24, B: 39, A: 255}
	if p.CharStyle != nil && p.CharStyle.Color != "" {
		col = parseHexColor(p.CharStyle.Color, col)
	} else if p.Kind == ParaQuote {
		col = color.RGBA{R: 85, G: 85, B: 85, A: 255}
	}
	bold := p.Heading > 0 || (p.CharStyle != nil && p.CharStyle.Bold)
	indentX := 0.0
	if p.Kind == ParaList {
		indentX = float64(p.Level+1) * 10
	} else if p.Kind == ParaQuote {
		indentX = 10
	}
	availW := max(maxW-indentX, 20)
	lines := wrapLinesByWidth(p.Text, availW, sz)
	lineStep := sz * 1.45

	px := int(math.Round(x * pngPreviewScale))
	py := int(math.Round(y * pngPreviewScale))
	pw := int(math.Round(maxW * pngPreviewScale))
	ph := int(math.Round((float64(len(lines))*lineStep + 4) * pngPreviewScale))

	if p.Kind == ParaCode {
		fillRect(img, px, py, pw, max(ph, 12), color.RGBA{R: 242, G: 242, B: 242, A: 255})
	} else if p.Kind == ParaQuote {
		fillRect(img, px+3, py+2, 4, max(ph-4, 8), color.RGBA{R: 148, G: 163, B: 184, A: 255})
	}

	barH := max(int(math.Round(sz*0.58*pngPreviewScale)), 4)
	if bold {
		barH += 2
	}
	align := "left"
	if p.ParaStyle != nil && p.ParaStyle.Align != "" {
		align = strings.ToLower(p.ParaStyle.Align)
	}
	for i, line := range lines {
		lineW := 0.0
		for _, ch := range line {
			lineW += approxCharWidth(ch, sz)
		}
		if lineW > availW {
			lineW = availW
		}
		if lineW <= 0 {
			continue
		}
		lw := max(int(math.Round(lineW*pngPreviewScale)), 6)
		lx := int(math.Round((x + indentX) * pngPreviewScale))
		switch align {
		case "center":
			lx = int(math.Round((x + maxW/2) * pngPreviewScale)) - lw/2
		case "right":
			lx = int(math.Round((x+maxW)*pngPreviewScale)) - lw
		}
		ly := int(math.Round((y + 3 + float64(i)*lineStep) * pngPreviewScale))
		drawTextBar(img, lx, ly, lw, barH, col)
	}
}

func renderTablePNG(img *image.RGBA, t *Table, x, y, bodyW float64) {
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
	borderCol := color.RGBA{R: 51, G: 65, B: 85, A: 255}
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
		rx := int(math.Round(cx * pngPreviewScale))
		ry := int(math.Round(cy * pngPreviewScale))
		rw := max(int(math.Round(cw*pngPreviewScale)), 1)
		rh := max(int(math.Round(ch*pngPreviewScale)), 1)
		if c.BgColor != "" {
			fillRect(img, rx, ry, rw, rh, parseHexColor(c.BgColor, color.RGBA{R: 255, G: 255, B: 255, A: 255}))
		}
		switch strings.ToLower(c.Border) {
		case "none":
		case "thick", "double":
			strokeRect(img, rx, ry, rw, rh, 2, borderCol)
		default:
			strokeRect(img, rx, ry, rw, rh, 1, borderCol)
		}
		if len(c.Paragraphs) > 0 {
			py := cy + 4
			for i := range c.Paragraphs {
				p := &c.Paragraphs[i]
				renderParagraphPNG(img, p, cx+4, py, max(cw-8, 12))
				py += estimateParagraphHeight(p, max(cw-8, 12))
			}
		} else if c.Text != "" {
			p := &Paragraph{Text: c.Text}
			renderParagraphPNG(img, p, cx+4, cy+4, max(cw-8, 12))
		}
	}
}

func renderImagePNG(dst *image.RGBA, im *Image, x, y, bodyW float64) {
	w := hwpUnitToPt(im.Width)
	h := hwpUnitToPt(im.Height)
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
	rx := int(math.Round(x * pngPreviewScale))
	ry := int(math.Round(y * pngPreviewScale))
	rw := max(int(math.Round(w*pngPreviewScale)), 4)
	rh := max(int(math.Round(h*pngPreviewScale)), 4)

	if strings.EqualFold(im.Format, "png") {
		src, err := png.Decode(bytes.NewReader(im.Data))
		if err == nil {
			sb := src.Bounds()
			if sb.Dx() > 0 && sb.Dy() > 0 {
				for dy := 0; dy < rh; dy++ {
					sy := sb.Min.Y + (dy*sb.Dy())/rh
					for dx := 0; dx < rw; dx++ {
						sx := sb.Min.X + (dx*sb.Dx())/rw
						px, py := rx+dx, ry+dy
						if image.Pt(px, py).In(dst.Bounds()) {
							dst.Set(px, py, src.At(sx, sy))
						}
					}
				}
				return
			}
		}
	}
	fillRect(dst, rx, ry, rw, rh, color.RGBA{R: 241, G: 245, B: 249, A: 255})
	strokeRect(dst, rx, ry, rw, rh, 1, color.RGBA{R: 148, G: 163, B: 184, A: 255})
}

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	x0, y0 := max(x, b.Min.X), max(y, b.Min.Y)
	x1, y1 := min(x+w, b.Max.X), min(y+h, b.Max.Y)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			img.SetRGBA(px, py, c)
		}
	}
}

func strokeRect(img *image.RGBA, x, y, w, h, thick int, c color.RGBA) {
	fillRect(img, x, y, w, thick, c)
	fillRect(img, x, y+h-thick, w, thick, c)
	fillRect(img, x, y, thick, h, c)
	fillRect(img, x+w-thick, y, thick, h, c)
}

func drawTextBar(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	fillRect(img, x, y, max(w, 4), max(h, 3), c)
}

func parseHexColor(s string, fallback color.RGBA) color.RGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return fallback
	}
	hexVal := func(b byte) (byte, bool) {
		switch {
		case b >= '0' && b <= '9':
			return b - '0', true
		case b >= 'a' && b <= 'f':
			return b - 'a' + 10, true
		case b >= 'A' && b <= 'F':
			return b - 'A' + 10, true
		default:
			return 0, false
		}
	}
	pair := func(hi, lo byte) (byte, bool) {
		h, ok1 := hexVal(hi)
		l, ok2 := hexVal(lo)
		return (h << 4) | l, ok1 && ok2
	}
	r, okR := pair(s[0], s[1])
	g, okG := pair(s[2], s[3])
	b, okB := pair(s[4], s[5])
	if !okR || !okG || !okB {
		return fallback
	}
	return color.RGBA{R: r, G: g, B: b, A: 255}
}
