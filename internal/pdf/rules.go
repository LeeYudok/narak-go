package pdf

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// ruleLine 은 쪽에 그려진 가로선 또는 세로선이다. at 은 선의 고정 좌표(가로선은 Y,
// 세로선은 X)이고 from..to 는 선이 뻗은 범위다.
type ruleLine struct{ at, from, to float64 }

// pageRules 는 표의 괘선이 될 수 있는 선들이다.
type pageRules struct {
	horizontal, vertical []ruleLine
	// fills 는 칠한 면의 테두리다. 배경색으로만 칸을 나눈 표에서 괘선 대신 쓴다.
	fills *pageRules
}

const (
	// maxRules 는 쪽 하나에서 모으는 선 수의 상한이다(그림이 많은 쪽 보호).
	maxRules = 20000
	// thinRule 보다 얇게 칠한 사각형은 면이 아니라 선이다.
	thinRule = 3.0
	// ruleSnap 은 같은 선으로 보거나 서로 닿았다고 볼 거리다.
	ruleSnap = 3.0
	// minRule 보다 짧은 선은 글자 장식이나 그림 조각으로 보고 버린다.
	minRule = 5.0
	// maxGridCells 는 괘선 표의 기본 칸 수 상한이다.
	maxGridCells = 1 << 14
	// maxGridRules 보다 이은 선이 많은 쪽은 표가 아니라 도면이나 그래프다.
	maxGridRules = 3000
)

// path 는 그리기 전까지 모은 경로다. 축에 나란한 선분과 사각형만 담는다.
type path struct {
	start, last [2]float64
	lines       []linePoints
	boxes       [][4]float64
}

type linePoints struct{ a, b [2]float64 }

func (m *contentMachine) point(x, y float64) [2]float64 {
	return [2]float64{x*m.ctm[0] + y*m.ctm[2] + m.ctm[4], x*m.ctm[1] + y*m.ctm[3] + m.ctm[5]}
}

// pathOp 는 경로를 만들고 그리는 연산자를 실행한다.
func (m *contentMachine) pathOp(op string, p []cTok) {
	switch op {
	case "m", "l":
		x, y, ok := takeTwoNums(p)
		if !ok {
			return
		}
		pt := m.point(x, y)
		if op == "m" {
			m.path.start = pt
		} else if len(m.path.lines) < maxRules {
			m.path.lines = append(m.path.lines, linePoints{m.path.last, pt})
		}
		m.path.last = pt
	case "c", "v", "y":
		if x, y, ok := takeTwoNums(p); ok {
			m.path.last = m.point(x, y)
		}
	case "h":
		m.closePath()
	case "re":
		if len(p) < 4 || len(m.path.boxes) >= maxRules {
			return
		}
		x, y, w, h := p[len(p)-4].num, p[len(p)-3].num, p[len(p)-2].num, p[len(p)-1].num
		a, b := m.point(x, y), m.point(x+w, y+h)
		m.path.boxes = append(m.path.boxes, [4]float64{math.Min(a[0], b[0]), math.Min(a[1], b[1]), math.Max(a[0], b[0]), math.Max(a[1], b[1])})
	case "S", "s":
		if op == "s" {
			m.closePath()
		}
		m.paintPath(false)
		m.path = path{}
	case "f", "F", "f*", "B", "B*", "b", "b*":
		m.closePath()
		m.paintPath(true)
		m.path = path{}
	case "n":
		m.path = path{}
	}
}

func (m *contentMachine) closePath() {
	if m.path.last != m.path.start && len(m.path.lines) > 0 {
		m.path.lines = append(m.path.lines, linePoints{m.path.last, m.path.start})
	}
	m.path.last = m.path.start
}

// paintPath 는 그린 경로에서 괘선 후보를 모은다.
func (m *contentMachine) paintPath(filled bool) {
	for _, l := range m.path.lines {
		m.rules.add(math.Min(l.a[0], l.b[0]), math.Min(l.a[1], l.b[1]), math.Max(l.a[0], l.b[0]), math.Max(l.a[1], l.b[1]))
	}
	for _, b := range m.path.boxes {
		if b[2]-b[0] <= thinRule || b[3]-b[1] <= thinRule {
			m.rules.add(b[0], b[1], b[2], b[3])
			continue
		}
		edges := &m.rules
		if filled {
			if m.rules.fills == nil {
				m.rules.fills = &pageRules{}
			}
			edges = m.rules.fills
		}
		edges.add(b[0], b[1], b[2], b[1])
		edges.add(b[0], b[3], b[2], b[3])
		edges.add(b[0], b[1], b[0], b[3])
		edges.add(b[2], b[1], b[2], b[3])
	}
}

// add 는 상자 모양이 가늘면 가로선이나 세로선으로 더하고, 비스듬한 선은 버린다.
func (r *pageRules) add(x0, y0, x1, y1 float64) {
	if len(r.horizontal)+len(r.vertical) >= maxRules {
		return
	}
	switch w, h := x1-x0, y1-y0; {
	case h <= thinRule && w > h:
		r.horizontal = append(r.horizontal, ruleLine{(y0 + y1) / 2, x0, x1})
	case w <= thinRule && h > w:
		r.vertical = append(r.vertical, ruleLine{(x0 + x1) / 2, y0, y1})
	}
}

// joinSegments 는 같은 줄에 있는 조각난 선을 잇고 짧은 선을 버린다.
func joinSegments(in []ruleLine) []ruleLine {
	sorted := append([]ruleLine(nil), in...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].at < sorted[j].at })
	out := make([]ruleLine, 0, len(sorted))
	keep := func(l ruleLine) {
		if l.to-l.from >= minRule {
			out = append(out, l)
		}
	}
	for i := 0; i < len(sorted); {
		end := i + 1
		for end < len(sorted) && sorted[end].at-sorted[i].at <= ruleSnap/2 {
			end++
		}
		same := sorted[i:end]
		sort.SliceStable(same, func(a, b int) bool { return same[a].from < same[b].from })
		cur := same[0]
		for _, s := range same[1:] {
			if s.from <= cur.to+ruleSnap {
				cur.to = math.Max(cur.to, s.to)
				continue
			}
			keep(cur)
			cur = s
		}
		keep(cur)
		i = end
	}
	return out
}

// grid 는 괘선으로 둘러싸인 표 하나다.
type grid struct {
	xs, ys     []float64 // xs 는 왼쪽부터, ys 는 위부터
	horizontal []ruleLine
	vertical   []ruleLine
	// listed 는 강조선을 뺀 표다. 칸의 줄은 쌓인 행이 아니라 목록이다.
	listed bool
	// partial 은 안에 다른 격자가 있거나 옆에 글이 더 있는 격자다. 홀로 한 행짜리 표가
	// 될 수 없다.
	partial bool
}

// findGrids 는 서로 만나는 가로선과 세로선의 묶음마다 격자를 만든다.
func findGrids(rules pageRules) []grid {
	hs, vs := joinSegments(rules.horizontal), joinSegments(rules.vertical)
	if len(hs)+len(vs) > maxGridRules {
		return []grid{}
	}
	group := make([]int, len(hs)+len(vs))
	for i := range group {
		group[i] = i
	}
	find := func(i int) int {
		for group[i] != i {
			group[i] = group[group[i]]
			i = group[i]
		}
		return i
	}
	for i, h := range hs {
		for j, v := range vs {
			if v.at >= h.from-ruleSnap && v.at <= h.to+ruleSnap && h.at >= v.from-ruleSnap && h.at <= v.to+ruleSnap {
				group[find(len(hs)+j)] = find(i)
			}
		}
	}
	members := map[int]*grid{}
	var order []int
	member := func(i int) *grid {
		root := find(i)
		if members[root] == nil {
			members[root] = &grid{}
			order = append(order, root)
		}
		return members[root]
	}
	for i, h := range hs {
		g := member(i)
		g.horizontal = append(g.horizontal, h)
	}
	for j, v := range vs {
		g := member(len(hs) + j)
		g.vertical = append(g.vertical, v)
	}
	var out []grid
	for _, root := range order {
		if g := members[root]; g.measure() {
			if walls := g.openEnds(); len(walls) > 0 {
				g.vertical = append(g.vertical, walls...)
				g.measure()
			}
			out = append(out, g.splitStacked()...)
		}
	}
	return out
}

// measure 는 선의 위치로 열과 행의 경계를 정한다. 표가 될 수 없으면 false 다.
func (g *grid) measure() bool {
	if len(g.horizontal) == 0 || len(g.vertical) == 0 {
		return false
	}
	var xs, ys []float64
	left, right := math.Inf(1), math.Inf(-1)
	bottom, top := math.Inf(1), math.Inf(-1)
	for _, h := range g.horizontal {
		ys = append(ys, h.at)
		left, right = math.Min(left, h.from), math.Max(right, h.to)
	}
	for _, v := range g.vertical {
		xs = append(xs, v.at)
		bottom, top = math.Min(bottom, v.from), math.Max(top, v.to)
	}
	// 바깥 세로선이나 가로선이 없는 표는 선이 끝나는 자리를 경계로 쓴다.
	g.xs = distinct(append(xs, left, right))
	g.ys = distinct(append(ys, bottom, top))
	for i, j := 0, len(g.ys)-1; i < j; i, j = i+1, j-1 {
		g.ys[i], g.ys[j] = g.ys[j], g.ys[i]
	}
	rows, cols := len(g.ys)-1, len(g.xs)-1
	return rows >= 1 && cols >= 1 && rows*cols >= 2 && rows*cols <= maxGridCells
}

// distinct 는 값을 정렬하고 가까운 값을 하나로 모은다.
func distinct(vals []float64) []float64 {
	sort.Float64s(vals)
	out := vals[:0:0]
	for _, v := range vals {
		if len(out) == 0 || v-out[len(out)-1] > ruleSnap {
			out = append(out, v)
		}
	}
	return out
}

// covers 는 at 자리의 선들이 from..to 의 가운데를 지나는지 본다.
func covers(lines []ruleLine, at, from, to float64) bool {
	mid := (from + to) / 2
	for _, l := range lines {
		if math.Abs(l.at-at) <= ruleSnap && l.from <= mid && l.to >= mid {
			return true
		}
	}
	return false
}

// slot 은 pos 가 들어가는 칸 번호다. 밖이면 -1 이다.
func slot(bounds []float64, pos float64) int {
	for i := 0; i+1 < len(bounds); i++ {
		lo, hi := math.Min(bounds[i], bounds[i+1]), math.Max(bounds[i], bounds[i+1])
		if pos >= lo && pos < hi {
			return i
		}
	}
	return -1
}

// table 은 격자 안의 글을 칸에 나눠 담는다. 괘선이 없어 이어진 칸은 병합된 것으로
// 보고 첫 칸에 글을 둔다. 배경색으로 나눈 격자(loose)는 칠하지 않은 행에 세로 경계가
// 없어 글이 놓인 자리로도 칸을 나눈다. 돌려주는 두 번째 값은 표로 볼 수 있는지다.
func (g *grid) table(words []TextRun, loose bool) ([][]string, bool) {
	rows, cols := len(g.ys)-1, len(g.xs)-1
	root := make([]int, rows*cols)
	for r := range rows {
		for c := range cols {
			i := r*cols + c
			root[i] = i
			if c > 0 && !covers(g.vertical, g.xs[c], g.ys[r], g.ys[r+1]) && !(loose && splitsAt(words, g.xs[c], g.ys[r], g.ys[r+1])) {
				root[i] = root[i-1]
			} else if r > 0 && !covers(g.horizontal, g.ys[r], g.xs[c], g.xs[c+1]) {
				root[i] = root[i-cols]
			}
		}
	}
	inside := make([][]TextRun, rows*cols)
	var prev TextRun
	at := -1
	for _, w := range words {
		r, c := slot(g.ys, w.Y+w.Size*0.3), slot(g.xs, (w.X+textRunEnd(w))/2)
		if r < 0 || c < 0 {
			continue
		}
		i := root[r*cols+c]
		if at >= 0 && at != i && w.spills(prev, g.xs[c], words) {
			i = at
		}
		prev, at = w, i
		inside[i] = append(inside[i], w)
	}
	cells := map[int]bool{}
	for _, i := range root {
		cells[i] = true
	}
	var out [][]string
	filled := 0
	for r := range rows {
		row := make([][]textLine, cols)
		rights := make([]float64, cols)
		for c := range cols {
			rights[c] = g.xs[c+1]
			for k := c + 1; k < cols && root[r*cols+k] == r*cols+c; k++ {
				rights[c] = g.xs[k+1]
			}
			if ws := inside[r*cols+c]; len(ws) > 0 {
				row[c] = buildLines(ws)
				filled++
			}
		}
		out = append(out, splitStackedRow(row, rights, g.listed)...)
	}
	out = dropEmpty(out)
	if loose {
		out = mergeSplitColumns(out)
	}
	if !loose && isHeadRow(out) && g.fullWidth(g.ys[0]) && g.fullWidth(g.ys[rows]) && !hasColumns(inside) && (rows >= minFormRows || !g.cutsWord(words)) {
		return out, !g.partial
	}
	if filled < 3 || filled*10 < len(cells)*3 || len(out) < 2 {
		return out, false
	}
	return out, len(out[0]) >= 2 || len(out) >= 3 && len(out) == rows
}

// splitStackedRow 는 가로선 없이 여러 행을 쌓아 둔 칸들을 행으로 나눈다. 셋 이상의 칸(수량만 있는 칸은 둘)이
// 같은 높이에 같은 수(셋 이상)의 줄을 띄엄띄엄 두었을 때만 나누고, 줄이 더 많은 칸은
// 줄마다 바로 위 행에 붙인다.
func splitStackedRow(row [][]textLine, rights []float64, listed bool) [][]string {
	anchor := []textLine{}
	if !listed {
		anchor = stackAnchor(row)
	}
	out := make([][]string, max(1, len(anchor)))
	for i := range out {
		out[i] = make([]string, len(row))
	}
	for c, lines := range row {
		if len(anchor) == 0 {
			out[0][c] = joinLines(lines, rights[c], listed)
			continue
		}
		for _, ln := range lines {
			i := 0
			for i+1 < len(anchor) && ln.y <= anchor[i+1].y+anchor[i+1].size/2 {
				i++
			}
			out[i][c] = strings.TrimSpace(out[i][c] + " " + joinCells(splitLine(ln)))
		}
	}
	return out
}

// stackAnchor 는 쌓인 행의 자리를 알려 주는 칸의 줄들이다. 쌓인 행이 아니면 비어 있다.
func stackAnchor(row [][]textLine) []textLine {
	for _, lines := range row {
		if len(lines) < 3 {
			continue
		}
		for i := 1; i < len(lines); i++ {
			if lines[i-1].y-lines[i].y < 1.35*lines[i].size {
				return []textLine{}
			}
		}
		same := 0
		for _, other := range row {
			if len(other) != len(lines) {
				continue
			}
			match := true
			for i := range other {
				match = match && math.Abs(other[i].y-lines[i].y) <= lines[i].size/2
			}
			if match {
				same++
			}
		}
		if same >= 3 || same == 2 && isAmountColumn(lines) {
			return lines
		}
		return []textLine{}
	}
	return []textLine{}
}

// isAmountColumn 은 줄마다 수량 하나만 있는 칸인지 본다.
func isAmountColumn(lines []textLine) bool {
	for _, ln := range lines {
		if words := splitLine(ln); len(words) != 1 || !isAmount(words[0].text) {
			return false
		}
	}
	return true
}

// isAmount 는 낱말이 수량인지 본다. "2,454", "(3.1%)", "126K" 등이다.
func isAmount(word string) bool {
	digits, letters := 0, 0
	for _, r := range word {
		switch {
		case unicode.IsDigit(r):
			digits++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return digits > 0 && letters <= 1
}

// splitsAt 은 bottom..top 높이의 줄이 x 의 양쪽에 글을 두고 x 언저리를 비웠는지 본다.
func splitsAt(words []TextRun, x, top, bottom float64) bool {
	left, right := false, false
	for _, w := range words {
		if y := w.Y + w.Size*0.3; y > top || y <= bottom {
			continue
		}
		switch end := textRunEnd(w); {
		case end <= x:
			left = true
		case w.X >= x:
			right = true
		default:
			return false
		}
	}
	return left && right
}

// dropEmpty 는 글이 하나도 없는 행과 열을 뺀다. 겹선과 여백 칸이 만든 것이다.
func dropEmpty(rows [][]string) [][]string {
	if len(rows) == 0 {
		return rows
	}
	used := make([]bool, len(rows[0]))
	var full [][]string
	for _, row := range rows {
		blank := true
		for c, text := range row {
			if text != "" {
				used[c], blank = true, false
			}
		}
		if !blank {
			full = append(full, row)
		}
	}
	out := make([][]string, len(full))
	for r, row := range full {
		for c, text := range row {
			if used[c] {
				out[r] = append(out[r], text)
			}
		}
	}
	return out
}

// area 는 쪽 안의 네모난 자리다.
type area struct{ left, bottom, right, top float64 }

func (a area) holds(r TextRun) bool {
	x, y := (r.X+textRunEnd(r))/2, r.Y+r.Size*0.3
	return r.table == "" && x > a.left && x < a.right && y > a.bottom && y < a.top
}

// inside 는 후보를 검사할 때 영역 밖의 글을 복사하지 않는다.
func (a area) inside(runs, buf []TextRun) []TextRun {
	in := buf[:0]
	for _, r := range runs {
		if a.holds(r) {
			in = append(in, r)
		}
	}
	return in
}

// hasNeighbor 는 자리의 왼쪽이나 오른쪽에 같은 높이의 글이 있는지 본다.
func (a area) hasNeighbor(runs []TextRun) bool {
	for _, r := range runs {
		if y := r.Y + r.Size*0.3; y > a.bottom && y < a.top && r.table == "" && !a.holds(r) {
			return true
		}
	}
	return false
}

// outside 는 표로 확정한 뒤에만 나머지 글을 모은다.
func (a area) outside(runs []TextRun) []TextRun {
	out := make([]TextRun, 0, len(runs))
	for _, r := range runs {
		if !a.holds(r) {
			out = append(out, r)
		}
	}
	return out
}

// withinAny 는 자리가 areas 가운데 하나의 안에 있는지 본다.
func (a area) withinAny(areas []area) bool {
	for _, b := range areas {
		if a.left >= b.left-ruleSnap && a.right <= b.right+ruleSnap && a.bottom >= b.bottom && a.top <= b.top {
			return true
		}
	}
	return false
}

// hasTable 은 자리 안에 이미 찾은 표가 있는지 본다.
func (a area) hasTable(runs []TextRun) bool {
	for _, r := range runs {
		if r.table != "" && r.X >= a.left-ruleSnap && r.End <= a.right+ruleSnap && r.Y > a.bottom && r.Y < a.top {
			return true
		}
	}
	return false
}

// tableRun 은 자리 a 의 표를 대신하는 런이다.
func (a area) tableRun(rows [][]string) TextRun {
	var sb strings.Builder
	writeTable(&sb, rows)
	return TextRun{X: a.left, End: a.right, Y: a.top - 10, Size: 10, table: sb.String()}
}

// placeTables 는 괘선으로 알 수 있는 표의 글을 표 하나를 뜻하는 런으로 바꾼다.
// 선으로 그린 표를 먼저 찾고, 남은 글에서 배경색으로 나눈 표와 가로선만 있는 표를 찾는다.
func placeTables(runs []TextRun, rules pageRules) []TextRun {
	runs = placeGrids(runs, rules, 1)
	if rules.fills != nil {
		runs = placeGrids(runs, pageRules{
			horizontal: append(append([]ruleLine(nil), rules.horizontal...), rules.fills.horizontal...),
			vertical:   append(append([]ruleLine(nil), rules.vertical...), rules.fills.vertical...),
		}, maxOpenRows)
	}
	return placeBanded(runs, joinSegments(rules.horizontal))
}

// maxOpenRows 는 한 줄 걸러 칠한 표에서 배경색 밖으로 이어 볼 행 수의 상한이다.
const maxOpenRows = 200

// placeGrids 는 격자마다 표를 만든다. 격자 위아래로 열이 맞는 줄은 open 개까지 더한다.
func placeGrids(runs []TextRun, rules pageRules, open int) []TextRun {
	grids := findGrids(rules)
	for i, g := range grids {
		place := area{g.xs[0], g.ys[len(g.ys)-1], g.xs[len(g.xs)-1], g.ys[0]}
		g.partial = g.enclosesAny(grids, i) || place.hasNeighbor(runs)
		in := place.inside(runs, nil)
		if len(in) == 0 {
			continue
		}
		if open == 1 {
			g, g.listed = g.dropMarks(in)
		}
		cells, ok := g.table(in, open > 1)
		if !ok || isChart(in) {
			continue
		}
		rest := place.outside(runs)
		// 빈 열을 뺀 표는 격자의 열과 맞지 않아 넓히지 않는다.
		for n := 0; n < open && len(cells[0]) == len(g.xs)-1; n++ {
			row, left, y := g.openRow(rest, area{place.left, place.top, place.right, place.top + openRowHeight})
			if len(row) == 0 {
				break
			}
			cells, rest, place.top = append([][]string{row}, cells...), left, y
		}
		for n := 0; n < open && open > 1 && len(cells[0]) == len(g.xs)-1; n++ {
			row, left, y := g.openRow(rest, area{place.left, place.bottom - openRowHeight, place.right, place.bottom})
			if len(row) == 0 {
				break
			}
			cells, rest, place.bottom = append(cells, row), left, y
		}
		runs = append(rest, place.tableRun(cells))
	}
	return runs
}

// isChart 는 격자 안의 글이 눈금선을 그은 그래프의 글인지 본다.
func isChart(runs []TextRun) bool {
	return chartInLines(runs, buildLines(runs))
}

func chartInLines(runs []TextRun, lines []textLine) bool {
	for _, r := range runs {
		if r.turn != 0 {
			upright, _ := splitTurned(runs)
			lines = buildLines(upright)
			break
		}
	}
	rows := make([]lineCells, len(lines))
	for i, ln := range lines {
		rows[i] = splitCells(ln)
	}
	return hasChart(rows)
}

const openRowHeight = 24.0

// openRow 는 strip 안에서 표에 가장 가까운 줄이 열마다 하나씩 놓였으면 그 칸과,
// 줄을 뺀 나머지 런, 줄의 바깥쪽 높이를 돌려준다. 아니면 칸이 비어 있다.
func (g *grid) openRow(runs []TextRun, strip area) ([]string, []TextRun, float64) {
	in := strip.inside(runs, nil)
	lines := buildLines(in)
	cols := len(g.xs) - 1
	if len(lines) == 0 || cols < 3 {
		return []string{}, runs, 0
	}
	above := strip.bottom >= g.ys[0]-ruleSnap
	ln := lines[0]
	if above {
		ln = lines[len(lines)-1]
	}
	row := make([]string, cols)
	for _, c := range splitCells(ln) {
		k := slot(g.xs, (c.x0+c.x1)/2)
		if k < 0 || row[k] != "" || c.x0 < g.xs[k]-ruleSnap || c.x1 > g.xs[k+1]+ruleSnap {
			return []string{}, runs, 0
		}
		row[k] = c.text()
	}
	for _, text := range row[1:] {
		if text == "" {
			return []string{}, runs, 0
		}
	}
	edge := ln.y - 0.3*ln.size
	if above {
		edge = ln.y + ln.size
	}
	if above {
		strip.top = edge
	} else {
		strip.bottom = edge
	}
	rest := strip.outside(runs)
	return row, rest, edge
}

const minBandWidth = 60.0

// placeBanded 는 폭이 같은 가로선 사이에 열이 맞는 줄이 놓인 표(세로선 없는 표)를 찾는다.
func placeBanded(runs []TextRun, lines []ruleLine) []TextRun {
	if len(lines) > maxGridRules {
		return runs
	}
	used := make([]bool, len(lines))
	var in []TextRun
	var charts []area // 그래프의 눈금선이 놓인 자리
	for i, bottom := range lines {
		if used[i] || bottom.to-bottom.from < minBandWidth {
			continue
		}
		same := []int{i}
		for j := i + 1; j < len(lines); j++ {
			if !used[j] && math.Abs(lines[j].from-bottom.from) <= 2*ruleSnap && math.Abs(lines[j].to-bottom.to) <= 2*ruleSnap {
				same = append(same, j)
			}
		}
		if len(same) < 2 {
			continue
		}
		// 가장 넓은 후보에 글이 없으면 더 좁은 후보에도 없다.
		span := area{bottom.from - ruleSnap, bottom.at, bottom.to + ruleSnap, lines[same[len(same)-1]].at}
		in = span.inside(runs, in)
		if len(in) == 0 {
			continue
		}
		same = same[:stackedTable(runs, lines, same)]
		// 같은 폭의 표가 위아래로 있을 수 있어 넓은 묶음부터 좁혀 본다. 좁힐 때 열이 더
		// 나오면 서로 다른 표가 묶였던 것이다.
		var best [][]string
		var place area
		last := 0
		for end := len(same) - 1; end >= 1; end-- {
			try := area{bottom.from - ruleSnap, bottom.at, bottom.to + ruleSnap, lines[same[end]].at}
			// 위쪽 경계를 내리면서 앞서 모은 글 중 새 경계 안의 글만 남긴다.
			in = try.inside(in, in)
			if len(in) == 0 {
				break
			}
			text := buildLines(in)
			if chartInLines(in, text) {
				charts = append(charts, try)
				break
			}
			if try.withinAny(charts) {
				continue
			}
			cells := bandedCells(text)
			if len(cells) == 0 || try.hasTable(runs) || try.cutsText(in, runs) {
				continue
			}
			if len(best) == 0 || len(cells[0]) > len(best[0]) && isDense(cells) {
				best, place, last = cells, try, end
			}
		}
		if len(best) == 0 {
			continue
		}
		for _, k := range same[:last+1] {
			used[k] = true
		}
		rest := place.outside(runs)
		runs = append(rest, place.tableRun(best))
	}
	return runs
}

// stackedTable 은 아래부터 차례로 둔 가로선 가운데 맨 아래 표에 속한 선의 수다. 값이 있는
// 줄 아래에 값이 없는 줄이 선 사이에 놓이면 그 줄은 아래 표의 머리글이다.
func stackedTable(runs []TextRun, lines []ruleLine, same []int) int {
	var in []TextRun
	below := false // 아래에 값이 있는 구역이 있다.
	for k := 1; k < len(same); k++ {
		low, high := lines[same[k-1]], lines[same[k]]
		in = area{low.from - ruleSnap, low.at, low.to + ruleSnap, high.at}.inside(runs, in)
		cells, values := 0, 0
		for _, ln := range buildLines(in) {
			row := splitCellsAt(ln, narrowGap)
			cells = max(cells, len(row))
			for _, c := range row {
				if text := c.text(); isValue(text) || text[0] >= '0' && text[0] <= '9' {
					values++
				}
			}
		}
		if below && cells >= 3 && values == 0 && k+1 < len(same) {
			return k + 1
		}
		below = below || values > 0
	}
	return len(same)
}

// isDense 는 열마다 칸이 태반 차 있는지 본다.
func isDense(rows [][]string) bool {
	for k := range rows[0] {
		filled := 0
		for _, row := range rows {
			if row[k] != "" {
				filled++
			}
		}
		if filled < 3 || filled*2 <= len(rows) {
			return false
		}
	}
	return true
}

// cutsText 는 자리의 안과 밖에 이어진 글이 있는지 본다. 표 사이에 낀 문장이다.
func (place area) cutsText(in, runs []TextRun) bool {
	for _, a := range runs {
		if place.holds(a) {
			continue
		}
		for _, b := range in {
			if math.Abs(a.Y-b.Y) > 1 {
				continue
			}
			left, right := a, b
			if b.X < a.X {
				left, right = b, a
			}
			if gap := right.X - textRunEnd(left); math.Abs(gap) <= headerWordGap*b.Size {
				return true
			}
		}
	}
	return false
}

// bandedCells 는 줄 대부분이 같은 열로 나뉘면 칸을, 아니면 빈 목록을 돌려준다.
func bandedCells(lines []textLine) [][]string {
	rows := make([]lineCells, 0, len(lines))
	several := 0
	for _, ln := range lines {
		row := splitCellsAt(ln, narrowGap)
		if len(row) == 0 {
			return [][]string{}
		}
		if len(row) >= 2 {
			several++
		}
		rows = append(rows, row)
	}
	// 첫 줄만 칸이 여럿이면 나머지 열이 빈 기록 양식이다.
	form := several == 1 && len(rows) >= 3 && len(rows[0]) >= 2
	if !form && (several < 2 || several*2 < len(rows)) {
		return [][]string{}
	}
	fit := fitTable(rows)
	if len(fit.cols) < 2 || isProseTable(rows, fit.cols) || fit.crossed {
		return [][]string{}
	}
	return alignCells(rows, fit)
}

// endTable 은 바로 앞에 쓴 것이 표이면 빈 줄을 넣는다. 빈 줄이 없으면 마크다운은 다음
// 표를 앞 표의 행으로 읽는다.
func endTable(sb *strings.Builder) {
	if strings.HasSuffix(sb.String(), "|\n") {
		sb.WriteByte('\n')
	}
}

func writeTable(sb *strings.Builder, rows [][]string) {
	endTable(sb)
	for i, row := range rows {
		for _, text := range row {
			sb.WriteByte('|')
			sb.WriteString(strings.ReplaceAll(text, "|", `\|`))
		}
		sb.WriteString("|\n")
		if i == 0 {
			sb.WriteString("|" + strings.Repeat("---|", len(row)) + "\n")
		}
	}
}
