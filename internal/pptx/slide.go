package pptx

import (
	"archive/zip"
	"strconv"
	"strings"

	"narak/internal/docir"
)

type slideCtx struct {
	zr        *zip.Reader
	slidePath string
	rels      map[string]relationship
}

// parseSlideEntry 는 하나의 슬라이드 XML 을 파싱해 Slide 를 반환한다.
// 연결된 노트 슬라이드·차트·SmartArt·그림 관계도 함께 추출한다.
func parseSlideEntry(zr *zip.Reader, slidePath string, number int) (Slide, error) {
	slide := Slide{Number: number}

	data, err := readZipEntry(zr, slidePath)
	if err != nil {
		return slide, err
	}
	root, err := parseTree(data)
	if err != nil {
		return slide, err
	}

	relMap := make(map[string]relationship)
	rels, _ := parseRelationships(zr, relsPathFor(slidePath))
	for _, r := range rels {
		relMap[r.ID] = r
	}
	ctx := &slideCtx{zr: zr, slidePath: slidePath, rels: relMap}

	tree := root.findDeep("cSld")
	if tree == nil {
		tree = root
	}
	shapes := collectShapesWithCtx(tree, ctx, 0, 0)
	sortShapes(shapes)
	slide.Shapes = shapes

	if notesPath := notesPathFromRels(slidePath, rels); notesPath != "" {
		if notesData, err := readZipEntry(zr, notesPath); err == nil {
			slide.Notes = extractNotes(notesData)
		}
	}
	return slide, nil
}

// collectShapes 는 트리 아래에서 sp/pic/graphicFrame 요소들을
// Shape 로 변환해 반환한다.
func collectShapes(root *node) []Shape {
	return collectShapesWithCtx(root, nil, 0, 0)
}

func collectShapesWithCtx(root *node, ctx *slideCtx, offX, offY int64) []Shape {
	var shapes []Shape
	var walk func(n *node, gx, gy int64)
	walk = func(n *node, gx, gy int64) {
		switch n.Name {
		case "grpSp":
			dx, dy := groupOffset(n)
			for _, c := range n.Children {
				walk(c, gx+dx, gy+dy)
			}
			return
		case "sp", "pic", "graphicFrame":
			extracted := extractShapesWithCtx(n, ctx)
			for i := range extracted {
				if gx != 0 {
					if extracted[i].Left < 0 {
						extracted[i].Left = gx
					} else {
						extracted[i].Left += gx
					}
				}
				if gy != 0 {
					if extracted[i].Top < 0 {
						extracted[i].Top = gy
					} else {
						extracted[i].Top += gy
					}
				}
				shapes = append(shapes, extracted[i])
			}
			return
		default:
			for _, c := range n.Children {
				walk(c, gx, gy)
			}
		}
	}
	walk(root, offX, offY)
	return shapes
}

func groupOffset(grp *node) (int64, int64) {
	grpSpPr := grp.findChild("grpSpPr")
	if grpSpPr == nil {
		return 0, 0
	}
	xfrm := grpSpPr.findChild("xfrm")
	if xfrm == nil {
		return 0, 0
	}
	off := xfrm.findChild("off")
	if off == nil {
		return 0, 0
	}
	return atoi64(off.getAttr("x")), atoi64(off.getAttr("y"))
}

// extractShape 는 하나의 요소 노드를 Shape 로 추출한다. 텍스트가 없고
// 표도 없는 빈 요소는 nil 을 반환한다.
func extractShape(n *node) *Shape {
	out := extractShapesWithCtx(n, nil)
	if len(out) == 0 {
		return nil
	}
	s := out[0]
	return &s
}

func extractShapesWithCtx(n *node, ctx *slideCtx) []Shape {
	shape := Shape{Top: -1, Left: -1}
	switch n.Name {
	case "pic":
		shape.Kind = ShapePicture
		shape.AltText = altTextOf(n)
		shape.MediaPath = mediaPathOf(n, ctx)
		extractPosition(n, &shape)
		if shape.AltText == "" && shape.MediaPath == "" {
			return nil
		}
		if shape.AltText == "" {
			shape.AltText = "image"
		}
		return []Shape{shape}
	case "graphicFrame":
		extractPosition(n, &shape)
		if tbl := n.findDeep("tbl"); tbl != nil {
			rows := extractTableCtx(tbl, ctx)
			if len(rows) > 0 {
				shape.Kind = ShapeTable
				shape.Rows = rows
				return []Shape{shape}
			}
		}
		if ctx != nil && ctx.zr != nil {
			if chartNode := n.findDeep("chart"); chartNode != nil {
				if rID := chartNode.getAttr("id"); rID != "" {
					if rel, ok := ctx.rels[rID]; ok {
						chartPath := resolveRelTarget(ctx.slidePath, rel.Target)
						if chartShapes, ok := extractChart(ctx.zr, chartPath, shape.Top, shape.Left); ok {
							return chartShapes
						}
					}
				}
			}
			if relIDs := n.findDeep("relIds"); relIDs != nil {
				if dmID := relIDs.getAttr("dm"); dmID != "" {
					if rel, ok := ctx.rels[dmID]; ok {
						dataPath := resolveRelTarget(ctx.slidePath, rel.Target)
						if txt, ok := extractSmartArt(ctx.zr, dataPath); ok {
							shape.Kind = ShapeText
							shape.Text = txt
							return []Shape{shape}
						}
					}
				}
			}
		}
		return nil
	default: // sp, cxnSp 등 텍스트 상자
		if isTitlePlaceholder(n) {
			shape.Kind = ShapeTitle
		} else {
			shape.Kind = ShapeText
		}
		extractPosition(n, &shape)
		txBody := n.findChild("txBody")
		if txBody != nil {
			shape.Text = extractTextFromTxBodyCtx(txBody, ctx)
		}
		if strings.TrimSpace(shape.Text) == "" {
			return nil
		}
		return []Shape{shape}
	}
}

// isTitlePlaceholder 는 ph 요소의 type 이 title/ctrTitle 인지 판단한다.
func isTitlePlaceholder(n *node) bool {
	nvSpPr := n.findChild("nvSpPr")
	if nvSpPr == nil {
		return false
	}
	nvPr := nvSpPr.findChild("nvPr")
	if nvPr == nil {
		return false
	}
	ph := nvPr.findChild("ph")
	if ph == nil {
		return false
	}
	t := ph.getAttr("type")
	return t == "title" || t == "ctrTitle"
}

// altTextOf 는 picture 의 대체 텍스트(descr, 없으면 title)를 반환한다.
func altTextOf(n *node) string {
	nvPicPr := n.findChild("nvPicPr")
	if nvPicPr == nil {
		return ""
	}
	cNvPr := nvPicPr.findChild("cNvPr")
	if cNvPr == nil {
		return ""
	}
	if d := strings.TrimSpace(cNvPr.getAttr("descr")); d != "" {
		return d
	}
	return strings.TrimSpace(cNvPr.getAttr("title"))
}

func mediaPathOf(n *node, ctx *slideCtx) string {
	if ctx == nil {
		return ""
	}
	blip := n.findDeep("blip")
	if blip == nil {
		return ""
	}
	rID := blip.getAttr("embed")
	if rID == "" {
		rID = blip.getAttr("link")
	}
	if rID == "" {
		return ""
	}
	rel, ok := ctx.rels[rID]
	if !ok || strings.EqualFold(rel.TargetMode, "External") {
		return ""
	}
	return resolveRelTarget(ctx.slidePath, rel.Target)
}

// extractPosition 은 spPr/xfrm/off 또는 직계 xfrm/off 의 x,y 를 읽어 shape 좌표에 담는다.
func extractPosition(n *node, shape *Shape) {
	var xfrm *node
	if spPr := n.findChild("spPr"); spPr != nil {
		xfrm = spPr.findChild("xfrm")
	}
	if xfrm == nil {
		xfrm = n.findChild("xfrm")
	}
	if xfrm == nil {
		return
	}
	off := xfrm.findChild("off")
	if off == nil {
		return
	}
	shape.Left = atoi64(off.getAttr("x"))
	shape.Top = atoi64(off.getAttr("y"))
}

// extractTextFromTxBody 는 txBody 아래 각 문단(p)의 텍스트를 줄 단위로 이어 붙인다.
func extractTextFromTxBody(txBody *node) string {
	return extractTextFromTxBodyCtx(txBody, nil)
}

func extractTextFromTxBodyCtx(txBody *node, ctx *slideCtx) string {
	var parts []string
	for _, p := range txBody.findAll("p") {
		var line strings.Builder
		lvl := 0
		hasAutoNum := false
		hasBullet := false
		hasBuNone := false

		if pPr := p.findChild("pPr"); pPr != nil {
			if rawLvl := pPr.getAttr("lvl"); rawLvl != "" {
				if v, err := strconv.Atoi(rawLvl); err == nil && v > 0 {
					lvl = v
				}
			}
			if pPr.findChild("buAutoNum") != nil {
				hasAutoNum = true
			}
			if pPr.findChild("buChar") != nil {
				hasBullet = true
			}
			if pPr.findChild("buNone") != nil {
				hasBuNone = true
			}
		}

		for _, c := range p.Children {
			switch c.Name {
			case "r":
				txt := collectRunText(c)
				if txt == "" {
					continue
				}
				if url := runHyperlink(c, ctx); url != "" && strings.TrimSpace(txt) != "" {
					line.WriteString("[" + strings.TrimSpace(txt) + "](" + docir.URLTarget(url) + ")")
				} else {
					line.WriteString(txt)
				}
			case "fld":
				line.WriteString(collectRunText(c))
			case "br":
				line.WriteByte('\n')
			case "tab":
				line.WriteByte(' ')
			}
		}
		txt := strings.TrimSpace(line.String())
		if txt == "" {
			continue
		}
		if hasAutoNum && !hasBuNone {
			txt = strings.Repeat("  ", lvl) + "1. " + txt
		} else if !hasBuNone && (hasBullet || lvl > 0) {
			txt = strings.Repeat("  ", lvl) + "- " + txt
		}
		parts = append(parts, txt)
	}
	return strings.Join(parts, "\n")
}

func collectRunText(n *node) string {
	var b strings.Builder
	for _, t := range n.findAllDeep("t") {
		b.WriteString(t.Text)
	}
	return b.String()
}

func runHyperlink(r *node, ctx *slideCtx) string {
	if ctx == nil {
		return ""
	}
	rPr := r.findChild("rPr")
	if rPr == nil {
		return ""
	}
	hl := rPr.findChild("hlinkClick")
	if hl == nil {
		return ""
	}
	rID := hl.getAttr("id")
	if rID == "" {
		return ""
	}
	rel, ok := ctx.rels[rID]
	if !ok || !strings.EqualFold(rel.TargetMode, "External") {
		return ""
	}
	return strings.TrimSpace(rel.Target)
}

// extractTable 은 tbl 요소 아래의 tr/tc 를 2차원 문자열로 변환한다.
func extractTable(tbl *node) [][]string {
	return extractTableCtx(tbl, nil)
}

func extractTableCtx(tbl *node, ctx *slideCtx) [][]string {
	trs := tbl.findAll("tr")
	if len(trs) == 0 {
		return nil
	}
	type rawCell struct {
		text    string
		colSpan int
		rowSpan int
		hMerge  bool
		vMerge  bool
	}
	rawRows := make([][]rawCell, len(trs))
	maxCols := 0
	for ri, tr := range trs {
		tcs := tr.findAll("tc")
		if len(tcs) > maxCols {
			maxCols = len(tcs)
		}
		row := make([]rawCell, len(tcs))
		for ci, tc := range tcs {
			txt := ""
			if txBody := tc.findChild("txBody"); txBody != nil {
				txt = strings.TrimSpace(extractTextFromTxBodyCtx(txBody, ctx))
			}
			cs := 1
			if v, err := strconv.Atoi(tc.getAttr("gridSpan")); err == nil && v > 1 {
				cs = v
			}
			rs := 1
			if v, err := strconv.Atoi(tc.getAttr("rowSpan")); err == nil && v > 1 {
				rs = v
			}
			hm := tc.getAttr("hMerge") == "1" || strings.EqualFold(tc.getAttr("hMerge"), "true")
			vm := tc.getAttr("vMerge") == "1" || strings.EqualFold(tc.getAttr("vMerge"), "true")
			row[ci] = rawCell{text: txt, colSpan: cs, rowSpan: rs, hMerge: hm, vMerge: vm}
		}
		rawRows[ri] = row
	}
	if maxCols == 0 {
		return nil
	}

	grid := make([][]string, len(rawRows))
	filled := make([][]bool, len(rawRows))
	for r := range grid {
		grid[r] = make([]string, maxCols)
		filled[r] = make([]bool, maxCols)
	}

	for r, row := range rawRows {
		for c, cell := range row {
			if c >= maxCols {
				break
			}
			if cell.hMerge || cell.vMerge {
				if !filled[r][c] {
					if cell.hMerge && c > 0 {
						grid[r][c] = grid[r][c-1]
						filled[r][c] = true
					} else if cell.vMerge && r > 0 {
						grid[r][c] = grid[r-1][c]
						filled[r][c] = true
					}
				}
				continue
			}
			for dr := 0; dr < cell.rowSpan && r+dr < len(rawRows); dr++ {
				for dc := 0; dc < cell.colSpan && c+dc < maxCols; dc++ {
					grid[r+dr][c+dc] = cell.text
					filled[r+dr][c+dc] = true
				}
			}
		}
	}
	return grid
}

func extractChart(zr *zip.Reader, chartPath string, top, left int64) ([]Shape, bool) {
	data, err := readZipEntry(zr, chartPath)
	if err != nil {
		return nil, false
	}
	root, err := parseTree(data)
	if err != nil || root == nil {
		return nil, false
	}

	var out []Shape
	if chartNode := root.findDeep("chart"); chartNode != nil {
		if titleNode := chartNode.findChild("title"); titleNode != nil {
			title := strings.TrimSpace(collectRunText(titleNode))
			if title != "" {
				out = append(out, Shape{Kind: ShapeText, Top: top, Left: left, Text: "### " + title})
			}
		}
	}

	sers := root.findAllDeep("ser")
	if len(sers) == 0 {
		return out, len(out) > 0
	}

	var categories []string
	type seriesData struct {
		name string
		vals []string
	}
	var allSeries []seriesData

	for idx, ser := range sers {
		name := "Series " + itoa(idx+1)
		if tx := ser.findChild("tx"); tx != nil {
			if v := tx.findDeep("v"); v != nil && strings.TrimSpace(v.Text) != "" {
				name = strings.TrimSpace(v.Text)
			}
		}
		if len(categories) == 0 {
			if cat := ser.findChild("cat"); cat != nil {
				categories = extractChartPoints(cat)
			}
		}
		var vals []string
		if val := ser.findChild("val"); val != nil {
			vals = extractChartPoints(val)
		}
		allSeries = append(allSeries, seriesData{name: name, vals: vals})
	}

	rowCount := len(categories)
	for _, s := range allSeries {
		if len(s.vals) > rowCount {
			rowCount = len(s.vals)
		}
	}
	if rowCount == 0 {
		return out, len(out) > 0
	}

	header := make([]string, 0, len(allSeries)+1)
	header = append(header, "Category")
	for _, s := range allSeries {
		header = append(header, s.name)
	}
	rows := make([][]string, 0, rowCount+1)
	rows = append(rows, header)
	for i := 0; i < rowCount; i++ {
		row := make([]string, 0, len(allSeries)+1)
		cat := itoa(i + 1)
		if i < len(categories) && categories[i] != "" {
			cat = categories[i]
		}
		row = append(row, cat)
		for _, s := range allSeries {
			v := ""
			if i < len(s.vals) {
				v = s.vals[i]
			}
			row = append(row, v)
		}
		rows = append(rows, row)
	}
	out = append(out, Shape{Kind: ShapeTable, Top: top, Left: left, Rows: rows})
	return out, true
}

func extractChartPoints(parent *node) []string {
	pts := parent.findAllDeep("pt")
	if len(pts) == 0 {
		return nil
	}
	maxIdx := -1
	type indexedVal struct {
		idx int
		val string
	}
	var items []indexedVal
	for i, pt := range pts {
		idx := i
		if raw := pt.getAttr("idx"); raw != "" {
			if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
				idx = v
			}
		}
		v := pt.findChild("v")
		val := ""
		if v != nil {
			val = strings.TrimSpace(v.Text)
		}
		items = append(items, indexedVal{idx: idx, val: val})
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	if maxIdx < 0 {
		return nil
	}
	out := make([]string, maxIdx+1)
	for _, it := range items {
		out[it.idx] = it.val
	}
	return out
}

func extractSmartArt(zr *zip.Reader, dataPath string) (string, bool) {
	data, err := readZipEntry(zr, dataPath)
	if err != nil {
		return "", false
	}
	root, err := parseTree(data)
	if err != nil || root == nil {
		return "", false
	}
	var lines []string
	for _, pt := range root.findAllDeep("pt") {
		typ := pt.getAttr("type")
		if typ == "doc" || typ == "pres" || typ == "parTrans" || typ == "sibTrans" {
			continue
		}
		tNode := pt.findChild("t")
		if tNode == nil {
			continue
		}
		txt := strings.TrimSpace(extractTextFromTxBody(tNode))
		if txt == "" {
			continue
		}
		txt = strings.ReplaceAll(txt, "\n", " ")
		lines = append(lines, "- "+txt)
	}
	if len(lines) == 0 {
		return "", false
	}
	return strings.Join(lines, "\n"), true
}

func notesPathFromRels(slidePath string, rels []relationship) string {
	for _, r := range rels {
		if strings.Contains(r.Type, "notesSlide") {
			return resolveRelTarget(slidePath, r.Target)
		}
	}
	return ""
}

// relsPathFor 는 슬라이드 파일의 .rels 경로를 돌려준다.
func relsPathFor(slidePath string) string {
	idx := strings.LastIndexByte(slidePath, '/')
	if idx < 0 {
		return "_rels/" + slidePath + ".rels"
	}
	dir := slidePath[:idx]
	base := slidePath[idx+1:]
	return dir + "/_rels/" + base + ".rels"
}

// extractNotes 는 노트 슬라이드 XML 에서 txBody 텍스트를 추출한다.
func extractNotes(data []byte) string {
	root, err := parseTree(data)
	if err != nil {
		return ""
	}
	var parts []string
	seen := map[string]bool{}
	for _, txBody := range root.findAllDeep("txBody") {
		text := strings.TrimSpace(extractTextFromTxBody(txBody))
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n")
}

// sortShapes 는 요소를 y(위) -> x(왼쪽) 순으로 정렬한다.
func sortShapes(shapes []Shape) {
	for i := 1; i < len(shapes); i++ {
		for j := i; j > 0 && lessShape(shapes[j], shapes[j-1]); j-- {
			shapes[j], shapes[j-1] = shapes[j-1], shapes[j]
		}
	}
}

func lessShape(a, b Shape) bool {
	if a.Top != b.Top {
		return a.Top < b.Top
	}
	return a.Left < b.Left
}

func atoi64(s string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return -1
	}
	return v
}
