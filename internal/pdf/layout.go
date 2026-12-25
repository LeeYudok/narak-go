package pdf

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"

	"narak/internal/docir"
)

// A4 세로(pt). PageDef 가 없는 구역의 기본 쪽 크기다.
const (
	a4W = 595.28
	a4H = 841.89
)

type rgb [3]float64

var (
	colorBody    = rgb{0.13, 0.13, 0.13}
	colorHeading = rgb{0.07, 0.09, 0.13}
	colorMuted   = rgb{0.42, 0.44, 0.48}
	colorRule    = rgb{0.72, 0.74, 0.78}
	colorQuote   = rgb{0.80, 0.82, 0.86}
	colorCode    = rgb{0.95, 0.96, 0.97}
	colorHeadRow = rgb{0.94, 0.95, 0.97}
)

type textStyle struct {
	size  float64
	bold  bool
	mono  bool
	color rgb
	align string
}

type pageOut struct {
	w, h    float64
	content bytes.Buffer
	images  []int
}

// renderer 는 IR 을 쪽으로 배치한다. 좌표는 PDF 기본(왼쪽 아래 원점, pt)이다.
type renderer struct {
	pages  []*pageOut
	images []pdfImage
	cur    *pageOut

	w, h, ml, mr, mt, mb float64
	base                 float64
	y                    float64
	top                  bool
	header, footer       string
	pageNum              bool
}

func newRenderer() *renderer { return &renderer{} }

func (r *renderer) contentW() float64 { return r.w - r.ml - r.mr }
func (r *renderer) contentH() float64 { return r.h - r.mt - r.mb }

// section 은 구역 하나를 새 쪽부터 배치한다.
func (r *renderer) section(sec *docir.Section) {
	r.geometry(sec.PageDef)
	r.header, r.footer, r.pageNum = cleanText(sec.Header), cleanText(sec.Footer), sec.PageNum
	r.newPage()
	for _, b := range sec.Blocks {
		switch {
		case b.Paragraph != nil:
			r.paragraph(b.Paragraph)
		case b.Table != nil:
			r.table(b.Table)
		case b.Image != nil:
			r.image(b.Image)
		}
	}
}

// geometry 는 쪽 크기·여백·기본 글자 크기를 정한다. PageDef 는 HWPUNIT(1pt = 100).
func (r *renderer) geometry(pd *docir.PageDef) {
	r.w, r.h = a4W, a4H
	if pd != nil && pd.Width > 0 && pd.Height > 0 {
		r.w, r.h = float64(pd.Width)/100, float64(pd.Height)/100
		if pd.Landscape && r.w < r.h {
			r.w, r.h = r.h, r.w
		}
	}
	m := math.Round(math.Min(r.w, r.h) * 0.09)
	r.ml, r.mr, r.mt, r.mb = m, m, m, m
	if pd != nil && pd.MarginLeft > 0 && pd.MarginRight > 0 && pd.MarginTop > 0 && pd.MarginBottom > 0 {
		r.ml, r.mr = float64(pd.MarginLeft)/100, float64(pd.MarginRight)/100
		r.mt, r.mb = float64(pd.MarginTop)/100, float64(pd.MarginBottom)/100
	}
	if r.contentW() < r.w*0.3 || r.contentH() < r.h*0.3 {
		r.ml, r.mr, r.mt, r.mb = m, m, m, m
	}
	// 세로 A4 는 11pt, 가로 16:9(960pt) 는 16pt 가 되게 한다.
	ratio := 54.0
	if r.w > r.h {
		ratio = 60
	}
	r.base = math.Max(10, math.Min(24, math.Round(r.w/ratio*2)/2))
}

func (r *renderer) newPage() {
	p := &pageOut{w: r.w, h: r.h}
	r.pages = append(r.pages, p)
	r.cur = p
	r.y = r.h - r.mt
	r.top = true
	small := textStyle{size: math.Max(7, r.base*0.62), color: colorMuted}
	if r.header != "" {
		r.text(r.ml, r.h-r.mt*0.55, truncate(r.header, r.contentW(), small), small)
	}
	if r.footer != "" {
		r.text(r.ml, r.mb*0.45, truncate(r.footer, r.contentW()*0.8, small), small)
	}
	if r.pageNum {
		n := strconv.Itoa(len(r.pages))
		r.text(r.w-r.mr-textWidth(n, small.size, false), r.mb*0.45, n, small)
	}
}

// ensure 는 높이 h 가 남은 쪽에 안 들어가면 새 쪽을 연다. 쪽 맨 위면 그대로 둔다.
func (r *renderer) ensure(h float64) {
	if r.y-h < r.mb && !r.top {
		r.newPage()
	}
}

func (r *renderer) paraStyle(p *docir.Paragraph) textStyle {
	st := textStyle{size: r.base, color: colorBody}
	switch {
	case p.Heading > 0:
		scale := [7]float64{1, 1.9, 1.55, 1.3, 1.15, 1.05, 1}
		lv := p.Heading
		if lv > 6 {
			lv = 6
		}
		st.size, st.bold, st.color = r.base*scale[lv], true, colorHeading
	case p.Kind == docir.ParaCode:
		st.size, st.mono = r.base*0.85, true
	case p.Kind == docir.ParaQuote:
		st.color = colorMuted
	}
	if cs := p.CharStyle; cs != nil {
		if cs.SizePt > 0 && p.Kind != docir.ParaCode {
			st.size = cs.SizePt * r.base / 11
		}
		if cs.Bold {
			st.bold = true
		}
		if c, ok := parseColor(cs.Color); ok {
			st.color = c
		}
	}
	if ps := p.ParaStyle; ps != nil {
		st.align = ps.Align
	}
	return st
}

func (r *renderer) paragraph(p *docir.Paragraph) {
	st := r.paraStyle(p)
	text := cleanText(p.Text)
	indent, after := 0.0, r.base*0.55
	bullet := false
	switch {
	case p.Heading > 0:
		after = st.size * 0.35
		if !r.top {
			r.y -= st.size * 0.5
		}
	case p.Kind == docir.ParaList:
		indent = float64(p.Level+1) * r.base * 1.3
		text, bullet = listText(text)
		after = r.base * 0.25
	case p.Kind == docir.ParaQuote:
		indent = r.base * 1.2
	case p.Kind == docir.ParaCode:
		indent = r.base * 0.6
	}
	avail := r.contentW() - indent
	lines := wrapText(text, avail, st.size, st.mono, p.Kind == docir.ParaCode)
	lineH := st.size * 1.42
	if p.Heading > 0 {
		// 제목을 쪽 끝에 홀로 두지 않는다: 본문 두 줄이 같이 들어갈 자리를 본다.
		r.ensure(float64(len(lines))*lineH + r.base*1.42*2)
	}
	for i, ln := range lines {
		r.ensure(lineH)
		x := r.ml + indent
		switch st.align {
		case "center":
			x += (avail - textWidth(ln, st.size, st.mono)) / 2
		case "right":
			x += avail - textWidth(ln, st.size, st.mono)
		}
		baseline := r.y - st.size*0.95
		switch {
		case p.Kind == docir.ParaQuote:
			r.rect(r.ml+indent-r.base*0.75, r.y-lineH, r.base*0.2, lineH, colorQuote, false)
		case p.Kind == docir.ParaCode:
			r.rect(r.ml, r.y-lineH, r.contentW(), lineH, colorCode, false)
		}
		if i == 0 && bullet {
			r.dot(x-r.base*0.7, baseline+st.size*0.33, st.size*0.14, st.color)
		}
		r.text(x, baseline, ln, st)
		r.y -= lineH
		r.top = false
	}
	r.y -= after
}

// listText 는 "- " 표식을 떼고 점을 그릴지 알려 준다. "1. " 같은 번호는 글자로 둔다.
func listText(s string) (string, bool) {
	for _, m := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(s, m) {
			return s[len(m):], true
		}
	}
	return s, false
}

func (r *renderer) table(t *docir.Table) {
	if t.Rows == 0 || t.Cols == 0 {
		return
	}
	st := textStyle{size: r.base * 0.82, color: colorBody}
	pad := st.size * 0.45
	lineH := st.size * 1.35
	total := r.contentW()
	units := docir.AutoColumnWidths(t, int(total*10))
	colX := make([]float64, t.Cols+1)
	for i := 0; i < t.Cols; i++ {
		w := total / float64(t.Cols)
		if i < len(units) {
			w = float64(units[i]) / 10
		}
		colX[i+1] = colX[i] + w
	}
	type placed struct {
		c     docir.Cell
		lines []string
	}
	cells := make([]placed, 0, len(t.Cells))
	rowH := make([]float64, t.Rows)
	for i := range rowH {
		rowH[i] = lineH + 2*pad
	}
	for _, c := range t.Cells {
		if c.Row < 0 || c.Row >= t.Rows || c.Col < 0 || c.Col >= t.Cols {
			continue
		}
		rs, cs := max(c.RowSpan, 1), max(c.ColSpan, 1)
		if c.Row+rs > t.Rows {
			rs = t.Rows - c.Row
		}
		if c.Col+cs > t.Cols {
			cs = t.Cols - c.Col
		}
		c.RowSpan, c.ColSpan = rs, cs
		w := colX[c.Col+cs] - colX[c.Col] - 2*pad
		lines := wrapText(cleanText(cellText(c)), w, st.size, false, false)
		cells = append(cells, placed{c: c, lines: lines})
		if rs == 1 {
			rowH[c.Row] = math.Max(rowH[c.Row], float64(len(lines))*lineH+2*pad)
		}
	}
	for _, p := range cells {
		if p.c.RowSpan < 2 {
			continue
		}
		need := float64(len(p.lines))*lineH + 2*pad
		var have float64
		for i := p.c.Row; i < p.c.Row+p.c.RowSpan; i++ {
			have += rowH[i]
		}
		if need > have {
			rowH[p.c.Row+p.c.RowSpan-1] += need - have
		}
	}
	// 병합 칸이 걸친 행들은 한 묶음으로, 묶음 사이에서만 쪽을 나눈다.
	var bounds []int
	for start := 0; start < t.Rows; {
		end := start + 1
		for changed := true; changed; {
			changed = false
			for _, p := range cells {
				if p.c.Row >= start && p.c.Row < end && p.c.Row+p.c.RowSpan > end {
					end, changed = p.c.Row+p.c.RowSpan, true
				}
			}
		}
		bounds = append(bounds, start)
		start = end
	}
	bounds = append(bounds, t.Rows)
	height := func(from, to int) float64 {
		var h float64
		for i := from; i < to; i++ {
			h += rowH[i]
		}
		return h
	}
	for g := 0; g+1 < len(bounds); g++ {
		start, end := bounds[g], bounds[g+1]
		groupH := height(start, end)
		need := groupH
		if g == 0 && g+2 < len(bounds) {
			need = height(start, bounds[g+2]) // 머리 행을 다음 행과 같은 쪽에 둔다
		}
		r.ensure(need)
		rowTop := make([]float64, end-start+1)
		rowTop[0] = r.y
		for i := start; i < end; i++ {
			rowTop[i-start+1] = rowTop[i-start] - rowH[i]
		}
		for _, p := range cells {
			if p.c.Row < start || p.c.Row >= end {
				continue
			}
			x0, x1 := r.ml+colX[p.c.Col], r.ml+colX[p.c.Col+p.c.ColSpan]
			y0, y1 := rowTop[p.c.Row-start], rowTop[p.c.Row-start+p.c.RowSpan]
			fill, hasFill := parseColor(p.c.BgColor)
			if !hasFill && p.c.Row == 0 && t.Rows > 1 {
				fill, hasFill = colorHeadRow, true
			}
			if hasFill {
				r.rect(x0, y1, x1-x0, y0-y1, fill, false)
			}
			if p.c.Border != "none" {
				r.rect(x0, y1, x1-x0, y0-y1, colorRule, true)
			}
			cst := st
			if p.c.Row == 0 && t.Rows > 1 {
				cst.bold = true
			}
			for li, ln := range p.lines {
				r.text(x0+pad, y0-pad-st.size*0.95-float64(li)*lineH, ln, cst)
			}
		}
		r.y = rowTop[end-start]
		r.top = false
	}
	r.y -= r.base * 0.7
}

func cellText(c docir.Cell) string {
	if c.Text != "" || len(c.Paragraphs) == 0 {
		return c.Text
	}
	parts := make([]string, 0, len(c.Paragraphs))
	for _, p := range c.Paragraphs {
		parts = append(parts, p.Text)
	}
	return strings.Join(parts, "\n")
}

func (r *renderer) image(img *docir.Image) {
	pi, ok := decodeImage(img)
	if !ok {
		return
	}
	w, h := float64(pi.w)*0.75, float64(pi.h)*0.75
	if img.Width > 0 && img.Height > 0 {
		w, h = float64(img.Width)/100, float64(img.Height)/100
	}
	scale := math.Min(1, math.Min(r.contentW()/w, r.contentH()/h))
	w, h = w*scale, h*scale
	r.ensure(h)
	idx := len(r.images)
	r.images = append(r.images, pi)
	r.cur.images = append(r.cur.images, idx)
	fmt.Fprintf(&r.cur.content, "q %s 0 0 %s %s %s cm /Im%d Do Q\n", num(w), num(h), num(r.ml), num(r.y-h), idx+1)
	r.y -= h + r.base*0.6
	r.top = false
}

// text 는 한 줄을 그린다. ASCII 는 라틴 글꼴, 나머지는 한글 CID 글꼴로 나눠 쓴다.
func (r *renderer) text(x, baseline float64, s string, st textStyle) {
	if s == "" {
		return
	}
	c := &r.cur.content
	fmt.Fprintf(c, "BT\n%s rg\n", st.color.ops())
	if st.bold {
		fmt.Fprintf(c, "2 Tr %s w %s RG\n", num(st.size*0.03), st.color.ops())
	}
	fmt.Fprintf(c, "%s %s Td\n", num(x), num(baseline))
	latin := fontSans
	if st.mono {
		latin = fontMono
	}
	for _, seg := range segments(s) {
		if seg.latin {
			fmt.Fprintf(c, "/%s %s Tf\n(%s) Tj\n", latin, num(st.size), latinString(seg.text))
		} else {
			fmt.Fprintf(c, "/%s %s Tf\n<%s> Tj\n", fontKR, num(st.size), utf16Hex(seg.text))
		}
	}
	c.WriteString("ET\n")
}

func (r *renderer) rect(x, y, w, h float64, c rgb, stroke bool) {
	if stroke {
		fmt.Fprintf(&r.cur.content, "%s RG 0.5 w %s %s %s %s re S\n", c.ops(), num(x), num(y), num(w), num(h))
		return
	}
	fmt.Fprintf(&r.cur.content, "%s rg %s %s %s %s re f\n", c.ops(), num(x), num(y), num(w), num(h))
}

// dot 은 목록 점(채운 원)을 베지에 곡선 넷으로 그린다.
func (r *renderer) dot(cx, cy, rad float64, c rgb) {
	k := rad * 0.5523
	b := &r.cur.content
	fmt.Fprintf(b, "%s rg %s %s m\n", c.ops(), num(cx+rad), num(cy))
	fmt.Fprintf(b, "%s %s %s %s %s %s c\n", num(cx+rad), num(cy+k), num(cx+k), num(cy+rad), num(cx), num(cy+rad))
	fmt.Fprintf(b, "%s %s %s %s %s %s c\n", num(cx-k), num(cy+rad), num(cx-rad), num(cy+k), num(cx-rad), num(cy))
	fmt.Fprintf(b, "%s %s %s %s %s %s c\n", num(cx-rad), num(cy-k), num(cx-k), num(cy-rad), num(cx), num(cy-rad))
	fmt.Fprintf(b, "%s %s %s %s %s %s c f\n", num(cx+k), num(cy-rad), num(cx+rad), num(cy-k), num(cx+rad), num(cy))
}

type segment struct {
	text  string
	latin bool
}

// segments 는 한 줄을 라틴 글자 덩어리와 그 밖의 글자 덩어리로 나눈다.
func segments(s string) []segment {
	var out []segment
	var cur strings.Builder
	curLatin := false
	for i, ch := range s {
		l := isLatin(ch)
		if i > 0 && l != curLatin && cur.Len() > 0 {
			out = append(out, segment{text: cur.String(), latin: curLatin})
			cur.Reset()
		}
		curLatin = l
		cur.WriteRune(ch)
	}
	if cur.Len() > 0 {
		out = append(out, segment{text: cur.String(), latin: curLatin})
	}
	return out
}

// wrapText 는 글을 폭 width 에 맞춰 줄로 나눈다. 낱말(공백 사이) 단위로 넘기고,
// 한 줄보다 긴 낱말은 글자 단위로 자른다. keepLead 면 줄 앞 공백(코드 들여쓰기)을 둔다.
func wrapText(text string, width, size float64, mono, keepLead bool) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		out = append(out, wrapLine(para, width, size, mono, keepLead)...)
	}
	return out
}

func wrapLine(s string, width, size float64, mono, keepLead bool) []string {
	if s == "" {
		return []string{""}
	}
	var lines []string
	var cur strings.Builder
	curW := 0.0
	emit := func() {
		line := strings.TrimRight(cur.String(), " ")
		if !keepLead {
			line = strings.TrimLeft(line, " ")
		}
		lines = append(lines, line)
		cur.Reset()
		curW = 0
	}
	for _, tok := range spaceTokens(s) {
		tw := textWidth(tok, size, mono)
		if tok[0] == ' ' {
			if cur.Len() == 0 && !(keepLead && len(lines) == 0) {
				continue
			}
			cur.WriteString(tok)
			curW += tw
			continue
		}
		if curW+tw <= width {
			cur.WriteString(tok)
			curW += tw
			continue
		}
		if strings.TrimSpace(cur.String()) != "" {
			emit()
		} else {
			cur.Reset()
			curW = 0
		}
		if tw <= width {
			cur.WriteString(tok)
			curW = tw
			continue
		}
		for _, ch := range tok {
			cw := runeWidth(ch, mono) * size / 1000
			if curW+cw > width && cur.Len() > 0 {
				emit()
			}
			cur.WriteRune(ch)
			curW += cw
		}
	}
	if cur.Len() > 0 || len(lines) == 0 {
		emit()
	}
	return lines
}

// spaceTokens 는 s 를 공백 덩어리와 공백 아닌 덩어리로 번갈아 자른다.
func spaceTokens(s string) []string {
	var out []string
	start := 0
	for i := 1; i <= len(s); i++ {
		if i == len(s) || (s[i] == ' ') != (s[i-1] == ' ') {
			out = append(out, s[start:i])
			start = i
		}
	}
	return out
}

// truncate 는 폭을 넘는 머리말·꼬리말을 줄임표로 자른다.
func truncate(s string, width float64, st textStyle) string {
	if textWidth(s, st.size, st.mono) <= width {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 && textWidth(string(rs)+"...", st.size, st.mono) > width {
		rs = rs[:len(rs)-1]
	}
	return string(rs) + "..."
}

// parseColor 는 "#RRGGBB" 를 읽는다.
func parseColor(s string) (rgb, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return rgb{}, false
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return rgb{}, false
	}
	return rgb{float64(b[0]) / 255, float64(b[1]) / 255, float64(b[2]) / 255}, true
}

func (c rgb) ops() string { return num(c[0]) + " " + num(c[1]) + " " + num(c[2]) }

// num 은 소수 둘째 자리까지 끝 0 을 뺀 결정적 숫자 표기다.
func num(v float64) string {
	if math.Abs(v) < 0.005 {
		return "0"
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
