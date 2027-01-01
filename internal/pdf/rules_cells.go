package pdf

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 칸 안에 그은 강조선·밑줄과 위아래로 맞붙은 표를 행 경계와 구분한다.

const (
	// minListLines 보다 줄이 적은 칸의 선은 강조선인지 알 수 없어 경계로 둔다.
	minListLines = 6
	// linesPerMark 는 강조선 하나마다 있어야 하는 줄 수다. 줄마다 선이 있으면 행 경계다.
	linesPerMark = 3
	// evenPitch 는 선을 사이에 둔 두 줄의 간격을 칸의 줄 간격과 같다고 볼 배율이다.
	evenPitch = 1.2
	// doubleRule 보다 벌어진 두 가로선은 겹친 선이 아니라 두 표의 테두리일 수 있다.
	doubleRule = 1.5
	// touching 안쪽에서 끝난 세로선은 가로선에 닿은 것으로 본다.
	touching = 1.0
)

// cellSpan 은 표 안에서 한 칸이 놓인 자리를 열 번호와 높이로 나타낸다.
type cellSpan struct {
	left, right int // xs 의 번호
	top, bottom float64
}

// fullWidth 는 at 높이의 가로선이 모든 열을 덮는지 본다.
func (g *grid) fullWidth(at float64) bool {
	for c := 0; c+1 < len(g.xs); c++ {
		if !covers(g.horizontal, at, g.xs[c], g.xs[c+1]) {
			return false
		}
	}
	return true
}

// corner 는 at 높이에서 시작하거나 끝나는 세로선이 있는지 본다. 강조선에는 모서리가 없다.
func (g *grid) corner(at float64) bool {
	for _, v := range g.vertical {
		if math.Abs(v.from-at) <= ruleSnap || math.Abs(v.to-at) <= ruleSnap {
			return true
		}
	}
	return false
}

// dropMarks 는 칸 안의 강조선과 밑줄을 뺀 격자를 돌려준다. 뺀 선이 없으면 false 다.
// 고른 간격으로 줄을 쌓은 칸에서 줄 사이 간격을 벌리지 않고 지나는 선이 강조선이다.
func (g *grid) dropMarks(words []TextRun) (grid, bool) {
	full := make([]bool, len(g.ys))
	for r, y := range g.ys {
		full[r] = r == 0 || r == len(g.ys)-1 || g.fullWidth(y) || g.corner(y)
	}
	known := map[cellSpan][]float64{}
	baselines := func(s cellSpan) []float64 {
		ys, ok := known[s]
		if !ok {
			ys = []float64{}
			in := area{g.xs[s.left], s.bottom, g.xs[s.right], s.top}.inside(words, nil)
			for _, ln := range buildLines(in) {
				ys = append(ys, ln.y)
			}
			known[s] = ys
		}
		return ys
	}
	mark := make([]bool, len(g.horizontal))
	for i, h := range g.horizontal {
		r := nearest(g.ys, h.at)
		mark[i] = !full[r] && g.isMark(h, r, full, baselines)
	}
	// 같은 높이에 경계가 있으면 그 경계의 일부다.
	for changed := true; changed; {
		changed = false
		for i, h := range g.horizontal {
			for k, o := range g.horizontal {
				if mark[i] && !mark[k] && math.Abs(h.at-o.at) <= ruleSnap {
					mark[i], changed = false, true
				}
			}
		}
	}
	keep := make([]ruleLine, 0, len(g.horizontal))
	for i, h := range g.horizontal {
		if !mark[i] {
			keep = append(keep, h)
		}
	}
	if len(keep) == len(g.horizontal) {
		return *g, false
	}
	out := grid{horizontal: keep, vertical: g.vertical}
	if !out.measure() {
		return *g, false
	}
	return out, true
}

// isMark 는 r 번째 경계에 놓인 가로선 h 가 지나는 칸마다 강조선인지 본다.
func (g *grid) isMark(h ruleLine, r int, full []bool, baselines func(cellSpan) []float64) bool {
	top, bottom := r-1, r+1
	for !full[top] {
		top--
	}
	for !full[bottom] {
		bottom++
	}
	wall := func(c int) bool {
		return covers(g.vertical, g.xs[c], g.ys[r-1], g.ys[r]) || covers(g.vertical, g.xs[c], g.ys[r], g.ys[r+1])
	}
	last := len(g.xs) - 1
	seen := false
	for c := 0; c < last; c++ {
		if h.from > g.xs[c+1]-ruleSnap || h.to < g.xs[c]+ruleSnap {
			continue
		}
		s := cellSpan{c, c + 1, g.ys[top], g.ys[bottom]}
		for s.left > 0 && !wall(s.left) {
			s.left--
		}
		for s.right < last && !wall(s.right) {
			s.right++
		}
		marks := make([]float64, 0, bottom-top)
		for i := top + 1; i < bottom; i++ {
			if g.touches(g.ys[i], g.xs[s.left], g.xs[s.right]) {
				marks = append(marks, g.ys[i])
			}
		}
		if !passesEvenly(baselines(s), h.at, marks) {
			return false
		}
		seen = true
	}
	return seen
}

// touches 는 at 높이에 left..right 와 겹치는 가로선이 있는지 본다.
func (g *grid) touches(at, left, right float64) bool {
	for _, h := range g.horizontal {
		if math.Abs(h.at-at) <= ruleSnap && h.from < right-ruleSnap && h.to > left+ruleSnap {
			return true
		}
	}
	return false
}

// passesEvenly 는 위부터 둔 줄들 사이를 선이 간격을 벌리지 않고 지나는지 본다. 맨 위
// 선 위에 한 줄만 있으면 그 줄은 머리글이고 선은 행 경계다.
func passesEvenly(ys []float64, at float64, marks []float64) bool {
	if len(ys) < minListLines || len(marks)*linesPerMark > len(ys) || len(marks) > 0 && ys[1] < marks[0] {
		return false
	}
	gaps := make([]float64, 0, len(ys)-1)
	across := math.Inf(1)
	for i := 1; i < len(ys); i++ {
		gap := ys[i-1] - ys[i]
		gaps = append(gaps, gap)
		if ys[i-1] >= at && ys[i] < at {
			across = gap
		}
	}
	sort.Float64s(gaps)
	return across <= evenPitch*gaps[len(gaps)/2]
}

func nearest(vals []float64, at float64) int {
	best := 0
	for i, v := range vals {
		if math.Abs(v-at) < math.Abs(vals[best]-at) {
			best = i
		}
	}
	return best
}

// spills 는 prev 에 이어 쓴 글자가 칸의 왼쪽 경계 left 를 넘어온 것인지 본다. 붙여 쓴
// 글자와, 띄어 썼어도 경계보다 앞에서 시작한 글자는 앞 칸의 글이다. 경계에 닿아 시작한
// 글자는 그 칸의 글과 겹쳤을 때만 그렇다.
func (r TextRun) spills(prev TextRun, left float64, words []TextRun) bool {
	if prev.End <= prev.X || math.Abs(r.Y-prev.Y) >= 0.01 {
		return false
	}
	gap := r.X - prev.End
	if gap < -maxTracking*r.Size || gap > maxSpill*r.Size {
		return false
	}
	return !r.spaced && gap <= spacedGap*r.Size ||
		r.X < left-spacedGap*r.Size || r.X < left+spacedGap*r.Size && r.covers(words)
}

// covers 는 같은 줄의 다른 글자와 절반 넘게 겹치는지 본다.
func (r TextRun) covers(words []TextRun) bool {
	for _, w := range words {
		shared := math.Min(r.End, w.End) - math.Max(r.X, w.X)
		if w != r && math.Abs(w.Y-r.Y) < r.Size/2 && shared > (w.End-w.X)/2 {
			return true
		}
	}
	return false
}

const (
	maxTracking = 0.2 // 좁힌 자간으로 볼 겹침의 상한(글자 크기 기준)
	maxSpill    = 0.6 // 띄어 쓴 낱말 사이로 볼 여백의 상한(글자 크기 기준)
)

// splitStacked 는 위아래로 맞붙은 표를 나눈다. 두 표의 테두리가 나란히 있거나 아래
// 표가 위 표의 테두리에서 떨어져 있고, 위와 아래에 상대에게 없는 세로 경계가 저마다
// 있을 때만 다른 표로 본다.
func (g grid) splitStacked() []grid {
	var out []grid
	rest := g
	lines := append([]ruleLine(nil), g.horizontal...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].at > lines[j].at })
	for i := 1; i < len(lines); i++ {
		gap := lines[i-1].at - lines[i].at
		if gap <= doubleRule || gap > 2*ruleSnap || !rest.spans(lines[i-1]) || !rest.spans(lines[i]) && !rest.detached(lines[i-1].at) {
			continue
		}
		above, below, ok := rest.cut((lines[i-1].at + lines[i].at) / 2)
		if ok {
			out = append(out, above)
			rest = below
		}
	}
	return append(out, rest)
}

// spans 는 가로선이 표의 왼쪽 끝부터 오른쪽 끝까지 뻗는지 본다.
func (g *grid) spans(h ruleLine) bool {
	return h.from <= g.xs[0]+ruleSnap && h.to >= g.xs[len(g.xs)-1]-ruleSnap
}

// detached 는 바깥 테두리를 뺀 세로선이 모두 at 높이의 가로선과 떨어져 아래에서
// 시작하거나 그 위에서 끝나는지 본다.
func (g *grid) detached(at float64) bool {
	for _, v := range g.vertical {
		outer := math.Abs(v.at-g.xs[0]) <= ruleSnap || math.Abs(v.at-g.xs[len(g.xs)-1]) <= ruleSnap
		if !outer && v.from < at-touching && v.to > at-touching {
			return false
		}
	}
	return true
}

// cut 은 at 높이에서 격자를 둘로 나눈다. 같은 열을 쓰는 한 표면 false 다.
func (g *grid) cut(at float64) (grid, grid, bool) {
	var above, below grid
	for _, h := range g.horizontal {
		if h.at > at {
			above.horizontal = append(above.horizontal, h)
		} else {
			below.horizontal = append(below.horizontal, h)
		}
	}
	for _, v := range g.vertical {
		if v.to-at > ruleSnap {
			above.vertical = append(above.vertical, ruleLine{v.at, math.Max(v.from, at), v.to})
		}
		if at-v.from > ruleSnap {
			below.vertical = append(below.vertical, ruleLine{v.at, v.from, math.Min(v.to, at)})
		}
	}
	if !above.measure() || !below.measure() || !hasOwnColumn(above.xs, below.xs) || !hasOwnColumn(below.xs, above.xs) {
		return grid{}, grid{}, false
	}
	return above, below, true
}

// hasOwnColumn 은 a 의 경계 가운데 b 에 없는 것이 있는지 본다.
func hasOwnColumn(a, b []float64) bool {
	for _, x := range a {
		if math.Abs(b[nearest(b, x)]-x) > ruleSnap {
			return true
		}
	}
	return false
}

// minOpenRows 는 나란히 끝난 가로선이 행을 나눈 선이라고 볼 최소 수다.
const minOpenRows = 3

// openEnds 는 표 왼쪽 끝에서 나란히 시작한 가로선들이 오른쪽 끝에 못 미쳐 같은 자리에서
// 끝날 때 그 자리를 잇는 세로선을 돌려준다. 그 오른쪽은 선이 없어도 다른 칸이다.
func (g *grid) openEnds() []ruleLine {
	left, right := g.xs[0], g.xs[len(g.xs)-1]
	lines := append([]ruleLine(nil), g.horizontal...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].at < lines[j].at })
	var out []ruleLine
	for i := 0; i < len(lines); {
		end := i + 1
		for end < len(lines) && math.Abs(lines[end].to-lines[i].to) <= ruleSnap && lines[end].from <= left+ruleSnap {
			end++
		}
		at := lines[i].to
		known := math.Abs(g.xs[nearest(g.xs, at)]-at) <= ruleSnap
		if end-i >= minOpenRows && lines[i].from <= left+ruleSnap && at < right-ruleSnap && !known {
			bottom := lines[i].at
			if i > 0 {
				bottom = lines[i-1].at // 맨 아래 행은 표의 아래 테두리까지다.
			}
			out = append(out, ruleLine{at, bottom, lines[end-1].at})
		}
		i = end
	}
	return out
}

// minFormRows 는 빈 행까지 그린 서식으로 볼 최소 행 수다. 글자에 친 테두리는 한 행이므로
// 이보다 행이 많으면 글자가 세로선에 붙어 있어도 표다.
const minFormRows = 3

// isHeadRow 는 글이 있는 행이 하나뿐이고 그 행의 칸이 모두 찼는지 본다. 제목 줄만 적힌
// 빈 서식이다.
func isHeadRow(rows [][]string) bool {
	if len(rows) != 1 || len(rows[0]) < 2 {
		return false
	}
	for _, text := range rows[0] {
		if text == "" {
			return false
		}
	}
	return true
}

// enclosesAny 는 self 번째가 아닌 격자 가운데 안에 놓인 것이 있는지 본다.
func (g *grid) enclosesAny(grids []grid, self int) bool {
	right, bottom := g.xs[len(g.xs)-1], g.ys[len(g.ys)-1]
	for i, o := range grids {
		if i != self && o.xs[0] >= g.xs[0]-ruleSnap && o.xs[len(o.xs)-1] <= right+ruleSnap &&
			o.ys[0] <= g.ys[0]+ruleSnap && o.ys[len(o.ys)-1] >= bottom-ruleSnap {
			return true
		}
	}
	return false
}

// cutsWord 는 세로선 양쪽의 글이 한 낱말처럼 붙어 있는지 본다. 문장 속 글자에 친 테두리다.
func (g *grid) cutsWord(words []TextRun) bool {
	for _, x := range g.xs[1 : len(g.xs)-1] {
		for _, a := range words {
			if end := textRunEnd(a); end > x+a.Size/2 || end < x-a.Size/2 {
				continue
			}
			for _, b := range words {
				gap := b.X - textRunEnd(a)
				if b.X >= x-b.Size/2 && math.Abs(a.Y-b.Y) < 1 && math.Abs(gap) <= headerWordGap*b.Size {
					return true
				}
			}
		}
	}
	return false
}

// hasColumns 는 여러 열로 벌어진 줄이 둘 이상인 칸이 있는지 본다. 칸 안에 다른 표가 있다.
func hasColumns(cells [][]TextRun) bool {
	for _, words := range cells {
		spread := 0
		for _, ln := range buildLines(words) {
			if cells := splitCells(ln); len(cells) >= 2 && !isSpacedWord(cells) {
				spread++
			}
		}
		if spread >= 2 {
			return true
		}
	}
	return false
}

// isSpacedWord 는 칸 폭에 맞춰 벌려 쓴 한글 낱말("신   고")인지 본다. 조각이 모두 한 글자다.
func isSpacedWord(cells lineCells) bool {
	for _, c := range cells {
		if len(c.words) != 1 {
			return false
		}
		r, size := utf8.DecodeRuneInString(c.words[0].text)
		if size != len(c.words[0].text) || !unicode.Is(unicode.Hangul, r) {
			return false
		}
	}
	return true
}

const circledDigits = "①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯⑰⑱⑲⑳"

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// joinLines 는 칸의 줄들을 잇는다. 넘쳐서 바뀐 줄에는 다음 낱말이 들어갈 자리가 없다.
// 자리를 두고 바꾸거나 동그라미 번호로 시작하는 줄이 여럿이면 항목을 나눈 것이므로 그
// 자리에 줄바꿈을 남긴다. 모든 줄이 번호나 줄표로 시작하면 줄마다 항목이다. 강조선이 있던 표(listed)의 긴 칸은 줄마다 항목이다.
func joinLines(lines []textLine, right float64, listed bool) string {
	parts := make([]string, 0, len(lines))
	breaks := make([]bool, 0, len(lines)) // breaks[i] 는 i 번째 줄 앞에서 일부러 바꿨는지다.
	count, end, numbered := 0, right, true
	for _, ln := range lines {
		words := splitLine(ln)
		if len(words) == 0 {
			continue
		}
		fits := end+words[0].end-words[0].x+0.3*ln.size < right
		broken := fits || strings.ContainsRune(circledDigits, firstRune(words[0].text))
		if broken {
			count++
		}
		first := firstRune(words[0].text)
		numbered = numbered && (unicode.IsDigit(first) || first == '-')
		end = words[len(words)-1].end
		parts, breaks = append(parts, joinCells(words)), append(breaks, broken)
	}
	list := len(parts) >= 4 && count >= 2 && count*4 >= len(parts)-1
	every := listed && len(parts) >= minListLines || list && numbered
	var sb strings.Builder
	for i, part := range parts {
		switch {
		case i == 0:
		case every || list && breaks[i]:
			sb.WriteString("<br>")
		default:
			sb.WriteByte(' ')
		}
		sb.WriteString(part)
	}
	return sb.String()
}
