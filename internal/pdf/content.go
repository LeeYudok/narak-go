package pdf

import (
	"bytes"
	"errors"
	"math"
	"strings"
)

// TextRun 은 위치(사용자 좌표)와 함께 추출된 텍스트 조각이다.
type TextRun struct {
	Text string
	X    float64
	Y    float64
	Size float64
	// End 는 마지막 글자의 오른쪽 끝 X 다. 0 이면 폭을 모른다.
	End  float64
	Bold bool
	// spaced 는 이 글 바로 앞에 공백 글자가 있었는지다.
	spaced bool
	// role 은 구조 태그가 이 글에 준 구실이다.
	role structRole
	// turn 은 쪽의 글과 다르게 누운 방향이다(1, 2, 3 은 90, 180, 270도). endY 는 그
	// 마지막 글자가 끝나는 Y 다.
	turn int
	endY float64
	// table 은 괘선 표를 대신하는 런이면 그 마크다운이다.
	table string
}

// cTok 는 콘텐츠 스트림의 연산자/피연산자 토큰이다.
type cTok struct {
	typ int // 0 연산자, 1 숫자, 2 문자열, 3 배열, 4 이름, 5 사전(num 은 그 MCID)
	op  string
	num float64
	str []byte
	arr []object
}

func isNumStart(c byte) bool {
	return c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')
}

// scanContent 는 콘텐츠 스트림 바이트를 앞에서부터 읽어 토큰을 하나씩 emit 에 넘긴다.
// 스트림 전체의 토큰 목록을 만들지 않으므로 선과 도형이 수백만 개인 쪽도
// 메모리가 스트림 크기만큼 늘지 않는다.
func scanContent(data []byte, emit func(cTok)) {
	l := &lexer{b: data}
	for {
		l.skipWS()
		if l.i >= len(data) {
			break
		}
		c := data[l.i]
		switch {
		case c == '(':
			if s, err := l.parseLiteralString(); err == nil {
				emit(cTok{typ: 2, str: []byte(s)})
			}
		case c == '<':
			if l.i+1 < len(data) && data[l.i+1] == '<' {
				props, err := l.parseDict()
				if err != nil {
					return
				}
				if mcid, ok := props["MCID"].asNumber(); ok {
					emit(cTok{typ: 5, num: mcid})
				}
			} else if s, err := l.parseHexString(); err == nil {
				emit(cTok{typ: 2, str: []byte(s)})
			}
		case c == '[':
			arr, _ := l.parseArray()
			emit(cTok{typ: 3, arr: arr})
		case c == '/':
			if n, err := l.parseName(); err == nil {
				emit(cTok{typ: 4, str: []byte(n)})
			}
		case isNumStart(c):
			if f, err := l.parseNumber(); err == nil {
				emit(cTok{typ: 1, num: f})
			}
		default:
			op := l.readToken()
			if op == "" {
				l.i++ // 짝이 없는 구분자 하나 때문에 남은 글을 버리지 않는다.
				continue
			}
			if op == "BI" {
				skipInlineImage(data, &l.i)
			}
			emit(cTok{typ: 0, op: op})
		}
	}
}

// skipInlineImage 는 BI..EI 인라인 이미지 데이터를 건너뛴다.
func skipInlineImage(data []byte, i *int) {
	for j := *i; j+2 < len(data); j++ {
		if (data[j] == 'I' || data[j] == 'i') && (data[j+1] == 'D' || data[j+1] == 'd') && j > 0 && isWS(data[j-1]) {
			k := j + 2
			for k < len(data) && data[k] != '\n' {
				k++
			}
			for ; k+2 < len(data); k++ {
				if (data[k] == 'E' || data[k] == 'e') && (data[k+1] == 'I' || data[k+1] == 'i') && (k == 0 || isWS(data[k-1])) {
					*i = k + 2
					return
				}
			}
			*i = len(data)
			return
		}
	}
	*i = len(data)
}

// textState 는 q/Q 가 저장하고 되돌리는 글자 상태다.
type textState struct {
	font      *fontInfo
	fontSize  float64
	leading   float64
	charSpace float64
	wordSpace float64
	rise      float64
	// stretch 는 Tz 백분율을 100 으로 나눈 값에서 1 을 뺀 것이다.
	stretch float64
}

// graphicsState 는 q 가 쌓는 상태다.
type graphicsState struct {
	ctm  [6]float64
	text textState
}

// 악의적으로 겹친 Form XObject 가 끝없이 펼쳐지지 않게 하는 한도다.
const (
	maxFormDepth = 12
	maxPageForms = 5000
)

// contentMachine 은 콘텐츠 연산자를 실행하며 텍스트 런을 수집한다.
type contentMachine struct {
	blank      bool // 마지막으로 그린 글자가 공백이었는지
	d          *Document
	page       Dict
	runs       []TextRun
	text       textState
	fonts      map[string]*fontInfo
	Tm         [6]float64
	lineMatrix [6]float64
	ctm        [6]float64
	stack      []graphicsState
	formDepth  int
	forms      int
	// glyphs 는 보이는 글자 수, unknown 은 그 가운데 풀지 못한 글자 수다.
	glyphs, unknown int
	path            path
	rules           pageRules
	// roles 는 표시 번호(MCID)마다의 구실, marks 는 지금 열려 있는 표시들의 구실이다.
	roles []structRole
	marks []structRole
	// turned 는 글자 진행 방향(0, 90, 180, 270도)별 글자 수다.
	turned [4]int
}

func (m *contentMachine) process(data []byte) {
	var pending []cTok
	scanContent(data, func(tk cTok) {
		if tk.typ == 0 {
			m.eval(tk.op, pending)
			// 보통 피연산자는 몇 개뿐이므로 큰 버퍼는 재사용하지 않는다.
			if cap(pending) > 64 {
				pending = nil
			} else {
				clear(pending)
				pending = pending[:0]
			}
			return
		}
		pending = append(pending, tk)
	})
}

func (m *contentMachine) eval(op string, p []cTok) {
	switch op {
	case "Tj":
		if s, ok := takeLastString(p); ok {
			m.showString(s)
		}
	case "'":
		if s, ok := takeLastString(p); ok {
			m.nextLine()
			m.showString(s)
		}
	case "\"":
		if s, ok := takeLastString(p); ok {
			if x, y, ok := takeTwoNums(p); ok {
				m.text.wordSpace, m.text.charSpace = x, y
			}
			m.nextLine()
			m.showString(s)
		}
	case "TJ":
		if a, ok := takeLastArray(p); ok {
			m.showArray(a)
		}
	case "Td":
		if x, y, ok := takeTwoNums(p); ok {
			m.translateLine(x, y)
		}
	case "TD":
		if x, y, ok := takeTwoNums(p); ok {
			m.text.leading = -y
			m.translateLine(x, y)
		}
	case "Tm":
		if n, ok := takeMatrix(p); ok {
			m.setMatrix(n)
		}
	case "cm":
		if n, ok := takeMatrix(p); ok {
			m.ctm = mulMatrix(n, m.ctm)
		}
	case "q":
		m.stack = append(m.stack, graphicsState{ctm: m.ctm, text: m.text})
	case "Q":
		if n := len(m.stack); n > 0 {
			m.ctm, m.text = m.stack[n-1].ctm, m.stack[n-1].text
			m.stack = m.stack[:n-1]
		}
	case "m", "l", "c", "v", "y", "h", "re", "S", "s", "f", "F", "f*", "B", "B*", "b", "b*", "n":
		m.pathOp(op, p)
	case "Do":
		if len(p) > 0 && p[len(p)-1].typ == 4 {
			m.drawForm(string(p[len(p)-1].str))
		}
	case "Tf":
		if name, size, ok := takeFontOperand(p); ok {
			m.setFont(name, size)
		}
	case "TL":
		if n, ok := takeOneNum(p); ok {
			m.text.leading = n
		}
	case "Tc":
		if n, ok := takeOneNum(p); ok {
			m.text.charSpace = n
		}
	case "Tw":
		if n, ok := takeOneNum(p); ok {
			m.text.wordSpace = n
		}
	case "Tz":
		if n, ok := takeOneNum(p); ok && n > 0 {
			m.text.stretch = n/100 - 1
		}
	case "Ts":
		if n, ok := takeOneNum(p); ok {
			m.text.rise = n
		}
	case "T*":
		m.nextLine()
	case "BT":
		m.Tm = [6]float64{1, 0, 0, 1, 0, 0}
		m.lineMatrix = m.Tm
	case "BMC", "BDC":
		m.marks = append(m.marks, m.markRole(p))
	case "EMC":
		if n := len(m.marks); n > 0 {
			m.marks = m.marks[:n-1]
		}
	}
}

// markRole 은 새로 여는 표시의 구실이다. 번호가 없는 표시는 바깥 표시를 따른다.
func (m *contentMachine) markRole(p []cTok) structRole {
	if len(p) > 0 && p[0].typ == 4 && string(p[0].str) == "Artifact" {
		return structRole{plain: true}
	}
	if id, ok := m.markID(p); ok && id >= 0 && id < len(m.roles) {
		return m.roles[id]
	}
	return m.role()
}

// markID 는 BDC 의 MCID 다. 속성은 그 자리의 사전이거나 Properties 자원의 이름이다.
func (m *contentMachine) markID(p []cTok) (int, bool) {
	if len(p) < 2 {
		return 0, false
	}
	last := p[len(p)-1]
	if last.typ == 5 {
		return int(last.num), true
	}
	res, ok := pageResourceRef(m.d, m.page, "Properties")
	if last.typ != 4 || !ok {
		return 0, false
	}
	lists, err := resolveDict(m.d, res)
	if err != nil {
		return 0, false
	}
	props, err := resolveDict(m.d, lists[string(last.str)])
	if err != nil {
		return 0, false
	}
	_, ok = props["MCID"]
	return resolveInt(m.d, props["MCID"]), ok
}

// role 은 지금 찍는 글의 구실이다.
func (m *contentMachine) role() structRole {
	if n := len(m.marks); n > 0 {
		return m.marks[n-1]
	}
	return structRole{}
}

func (m *contentMachine) setFont(name string, size float64) {
	m.text.fontSize = size
	m.text.font = m.loadFont(name)
}

func (m *contentMachine) loadFont(name string) *fontInfo {
	if cached, ok := m.fonts[name]; ok {
		return cached
	}
	if m.fonts == nil {
		m.fonts = map[string]*fontInfo{}
	}
	fi := newFontInfo()
	if fonts, ok := pageResourceRef(m.d, m.page, "Font"); ok {
		if fd, err := resolveDict(m.d, fonts); err == nil {
			fi = m.d.loadFont(fd, name)
		}
	}
	m.fonts[name] = fi
	return fi
}

// loadFont 는 글꼴 자원 사전의 name 을 읽는다. 여러 쪽이 함께 쓰는 글꼴은 한 번만 푼다.
func (d *Document) loadFont(fonts Dict, name string) *fontInfo {
	ref, shared := fonts[name].asRef()
	if fi, ok := d.fonts[ref.Num]; shared && ok {
		return fi
	}
	dict, err := resolveDict(d, fonts[name])
	if err != nil {
		return newFontInfo()
	}
	fi := d.readFont(dict)
	if shared && d.fonts != nil {
		d.fonts[ref.Num] = fi
	}
	return fi
}

// drawForm 은 Form XObject 의 콘텐츠를 실행한다. 그림 XObject 는 건너뛴다.
func (m *contentMachine) drawForm(name string) {
	if m.d == nil || m.formDepth >= maxFormDepth || m.forms >= maxPageForms {
		return
	}
	res, ok := pageResourceRef(m.d, m.page, "XObject")
	if !ok {
		return
	}
	xobjects, err := resolveDict(m.d, res)
	if err != nil {
		return
	}
	ref := xobjects[name]
	if r, ok := ref.asRef(); ok {
		// 그림 XObject 는 풀지 않고 사전만 보고 건너뛴다.
		if dict, ok := m.d.streamDict(r); ok {
			if subtype, _ := resolveName(m.d, dict["Subtype"]); subtype != "Form" {
				return
			}
		}
	}
	obj, err := m.d.resolveRef(ref)
	if err != nil {
		return
	}
	form, ok := obj.asStream()
	if !ok {
		return
	}
	if subtype, _ := resolveName(m.d, form.Dict["Subtype"]); subtype != "Form" {
		return
	}
	saved := *m
	m.formDepth++
	m.forms++
	m.stack = nil
	if matrix := m.d.numbers(form.Dict, "Matrix"); len(matrix) == 6 {
		m.ctm = mulMatrix([6]float64(matrix), m.ctm)
	}
	if _, ok := form.Dict["Resources"]; ok {
		// Resources 가 없는 폼은 쪽의 자원을 쓴다.
		m.page, m.fonts = Dict{"Resources": form.Dict["Resources"]}, nil
	}
	if _, ok := form.Dict["StructParents"]; ok {
		m.roles = m.d.contentRoles(form.Dict)
	}
	m.process(form.Data)
	m.page, m.fonts, m.stack = saved.page, saved.fonts, saved.stack
	m.roles, m.marks = saved.roles, saved.marks
	m.ctm, m.text, m.formDepth = saved.ctm, saved.text, saved.formDepth
	m.Tm, m.lineMatrix = saved.Tm, saved.lineMatrix
}

func (m *contentMachine) showArray(arr []object) {
	for _, t := range arr {
		switch t.kind {
		case objNumber:
			m.advance(-t.num / 1000 * m.text.fontSize * (1 + m.text.stretch))
		case objString:
			m.showString([]byte(t.text))
		}
	}
}

// advance 는 글자 위치를 글자 공간에서 tx 만큼 옮긴다.
func (m *contentMachine) advance(tx float64) {
	m.Tm[4] += tx * m.Tm[0]
	m.Tm[5] += tx * m.Tm[1]
}

// wideGap 은 한 문자열 안의 공백이 이 배수(글자 크기 기준)보다 넓으면 런을 나누는 폭이다.
// 공백을 여러 개 넣어 칸을 맞춘 글에서 칸의 위치를 살린다.
const wideGap = 0.9

func (m *contentMachine) showString(bs []byte) {
	ts := m.text
	stretch := 1 + ts.stretch
	em := 1.0
	if ts.font != nil {
		em = ts.font.em
	}
	mat := mulMatrix(m.Tm, m.ctm)
	size := math.Abs(ts.fontSize*em) * math.Hypot(mat[2], mat[3])
	if size == 0 {
		size = math.Abs(ts.fontSize * em)
	}
	dir := direction(mat)
	var run TextRun
	var text strings.Builder
	blanks := 0
	flush := func() {
		if run.Text = text.String(); strings.TrimSpace(run.Text) != "" {
			m.runs = append(m.runs, run)
		}
		text.Reset()
	}
	for _, g := range ts.font.glyphs(bs) {
		x, y := m.origin(ts.rise)
		m.advance(g.width * ts.fontSize * stretch)
		end, endY := m.origin(ts.rise)
		blank := strings.TrimSpace(g.text) == ""
		if g.unknown {
			m.unknown++
		}
		if !blank || g.unknown {
			m.glyphs++
		}
		if !blank {
			m.turned[dir]++
			if blanks > 0 && text.Len() > 0 && x-run.End > wideGap*size {
				flush()
				blanks = 0
			}
			if text.Len() == 0 {
				run = TextRun{X: x, Y: y, Size: size, Bold: ts.font != nil && ts.font.bold, role: m.role(), turn: dir, spaced: m.blank}
			}
			for ; blanks > 0 && text.Len() > 0; blanks-- {
				text.WriteByte(' ')
			}
			blanks, m.blank = 0, false
			text.WriteString(g.text)
			run.End, run.endY = end, endY
		} else if g.text != "" {
			blanks++
			m.blank = true
		}
		space := ts.charSpace
		if g.wordSpace {
			space += ts.wordSpace
		}
		m.advance(space * stretch)
	}
	flush()
}

// origin 은 지금 글자 위치를 쪽 좌표로 바꾼다.
func (m *contentMachine) origin(rise float64) (float64, float64) {
	x, y := m.Tm[4]+rise*m.Tm[2], m.Tm[5]+rise*m.Tm[3]
	return x*m.ctm[0] + y*m.ctm[2] + m.ctm[4], x*m.ctm[1] + y*m.ctm[3] + m.ctm[5]
}

// direction 은 글자가 나아가는 방향을 90도 단위로 돌려준다(0 오른쪽, 1 위, 2 왼쪽, 3 아래).
func direction(mat [6]float64) int {
	switch a, b := mat[0], mat[1]; {
	case math.Abs(a) >= math.Abs(b) && a >= 0:
		return 0
	case math.Abs(a) >= math.Abs(b):
		return 2
	case b > 0:
		return 1
	}
	return 3
}

func (m *contentMachine) translateLine(tx, ty float64) {
	lm := m.lineMatrix
	lm[4] = tx*lm[0] + ty*lm[2] + lm[4]
	lm[5] = tx*lm[1] + ty*lm[3] + lm[5]
	m.lineMatrix = lm
	m.Tm = lm
}

func mulMatrix(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

// dedupeFakeBoldRuns 는 겹쳐 찍은 글을 원래 슬라이스에서 제거한다.
func dedupeFakeBoldRuns(runs []TextRun) []TextRun {
	if len(runs) <= 1 {
		return runs
	}
	// 한 띠를 최대 허용 오차보다 넓게 잡으면 인접한 띠까지만 보면 된다.
	// 같은 글자가 수천 번 나오는 표에서도 다른 줄 전체를 순회하지 않는다.
	height := 2.0
	for _, r := range runs {
		height = math.Max(height, math.Abs(r.Size))
	}
	type key struct {
		text string
		band float64
	}
	// 같은 글자와 띠에 속한 런을 인덱스로 연결한다. 0은 목록의 끝이다.
	head := make(map[key]int)
	prev := make([]int, 0, len(runs))
	kept := runs[:0]
	for _, r := range runs {
		tol := math.Max(1.0, math.Abs(r.Size)*0.3)
		tolX := tol
		if r.End > r.X {
			// 좁은 글자가 이어지면(ll) 다음 글자까지 거리가 짧다.
			tolX = math.Min(tol, (r.End-r.X)/2)
		}
		band := math.Floor(r.Y / height)
		dup := false
		for offset := -1; offset <= 1 && !dup; offset++ {
			for n := head[key{r.Text, band + float64(offset)}]; n != 0; n = prev[n-1] {
				old := kept[n-1]
				if math.Abs(r.X-old.X) <= tolX && math.Abs(r.Y-old.Y) <= tol {
					dup = true
					break
				}
			}
		}
		if !dup {
			k := key{r.Text, band}
			prev = append(prev, head[k])
			kept = append(kept, r)
			head[k] = len(kept)
		}
	}
	clear(runs[len(kept):])
	return kept
}

func (m *contentMachine) setMatrix(n [6]float64) {
	m.Tm = n
	m.lineMatrix = n
}

func (m *contentMachine) nextLine() {
	m.Tm = m.lineMatrix
	m.translateLine(0, -m.text.leading)
}

// --- 피연산자 추출 헬퍼 ---

func takeLastString(p []cTok) ([]byte, bool) {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i].typ == 2 {
			return p[i].str, true
		}
	}
	return nil, false
}

func takeLastArray(p []cTok) ([]object, bool) {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i].typ == 3 {
			return p[i].arr, true
		}
	}
	return nil, false
}

func takeTwoNums(p []cTok) (float64, float64, bool) {
	var nums []float64
	for _, t := range p {
		if t.typ == 1 {
			nums = append(nums, t.num)
		}
	}
	if len(nums) >= 2 {
		return nums[len(nums)-2], nums[len(nums)-1], true
	}
	return 0, 0, false
}

func takeOneNum(p []cTok) (float64, bool) {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i].typ == 1 {
			return p[i].num, true
		}
	}
	return 0, false
}

func takeMatrix(p []cTok) ([6]float64, bool) {
	var nums []float64
	for _, t := range p {
		if t.typ == 1 {
			nums = append(nums, t.num)
		}
	}
	if len(nums) >= 6 {
		return [6]float64{nums[len(nums)-6], nums[len(nums)-5], nums[len(nums)-4], nums[len(nums)-3], nums[len(nums)-2], nums[len(nums)-1]}, true
	}
	return [6]float64{}, false
}

func takeFontOperand(p []cTok) (string, float64, bool) {
	var name string
	var size float64
	foundSize := false
	for _, t := range p {
		switch t.typ {
		case 4:
			name = string(t.str)
		case 1:
			size = t.num
			foundSize = true
		}
	}
	return name, size, foundSize && name != ""
}

// pageResourceRef 는 페이지(또는 부모 체인)의 Resources에서 자원 참조를 찾는다.
func pageResourceRef(d *Document, page Dict, key string) (object, bool) {
	p := page
	for range maxPageTreeDepth {
		if res, ok := p["Resources"]; ok {
			if rd, err := resolveDict(d, res); err == nil {
				if v, ok := rd[key]; ok {
					return v, true
				}
			}
		}
		parent, ok := p["Parent"]
		if !ok {
			break
		}
		nd, err := resolveDict(d, parent)
		if err != nil {
			break
		}
		p = nd
	}
	return object{}, false
}

// array 는 값(참조 포함)을 배열로 해석한다.
func (d *Document) array(v object) (arr []object, ok bool) {
	o, err := d.resolveRef(v)
	if err != nil {
		return arr, false
	}
	arr, ok = o.asArray()
	return arr, ok
}

// streamBytes 는 값(참조 포함)을 스트림으로 해석해 디코딩된 데이터를 반환한다.
func (d *Document) streamBytes(v object) ([]byte, error) {
	o, err := d.resolveRef(v)
	if err != nil {
		return nil, err
	}
	if s, ok := o.asStream(); ok {
		return s.Data, nil
	}
	return nil, errors.New("pdf: 스트림 아님")
}

// Pages 는 문서의 페이지 사전 목록을 반환한다.
func (d *Document) Pages() ([]Dict, error) {
	catalog, err := resolveDict(d, d.root)
	if err != nil {
		return nil, err
	}
	kids, err := resolveDict(d, catalog["Pages"])
	if err != nil {
		return nil, err
	}
	var pages []Dict
	if err := d.collectPages(kids, &pages, map[uint64]bool{}); err != nil {
		return nil, err
	}
	return pages, nil
}

// collectPages 는 쪽 트리를 차례로 모은다. seen 은 이미 지난 노드라 순환하면 건너뛴다.
func (d *Document) collectPages(node Dict, out *[]Dict, seen map[uint64]bool) error {
	typ, _ := resolveName(d, node["Type"])
	kids, _ := d.array(node["Kids"])
	if typ == "Pages" || (typ == "" && kids != nil) {
		for _, k := range kids {
			if ref, ok := k.asRef(); ok {
				if seen[ref.Num] {
					continue
				}
				seen[ref.Num] = true
			}
			child, err := resolveDict(d, k)
			if err != nil {
				return err
			}
			before := len(*out)
			if err := d.collectPages(child, out, seen); err != nil {
				return err
			}
			if ref, ok := k.asRef(); ok && d.pageNumbers != nil && len(*out) == before+1 {
				if _, isNode := d.pageNumbers[ref.Num]; !isNode {
					d.pageNumbers[ref.Num] = before + 1
				}
			}
		}
		return nil
	}
	*out = append(*out, node)
	return nil
}

// pageText 는 한 쪽에서 읽은 글이다.
type pageText struct {
	runs  []TextRun
	rules pageRules
	// glyphs 는 보이는 글자 수, unknown 은 그 가운데 글꼴 정보로 풀지 못한 수다.
	glyphs, unknown int
	hints           pageHints
	// skipped 는 읽지 못해 글이 빠진 콘텐츠 스트림마다의 이유다.
	skipped []string
}

// quarterTurns 는 글자가 0, 90, 180, 270도로 누운 쪽을 바로 세우는 행렬이다.
var quarterTurns = [4][6]float64{{1, 0, 0, 1, 0, 0}, {0, -1, 1, 0, 0, 0}, {-1, 0, 0, -1, 0, 0}, {0, 1, -1, 0, 0, 0}}

// pageRuns 는 페이지의 콘텐츠 스트림(들)을 실행해 텍스트 런을 반환한다.
// 글자 대부분이 돌아가 있으면 바로 읽히는 방향으로 좌표를 돌린다.
func (d *Document) pageRuns(page Dict) pageText {
	content, skipped := d.pageContent(page)
	roles := d.contentRoles(page)
	m := &contentMachine{d: d, page: page, ctm: quarterTurns[0], roles: roles}
	m.process(content)
	turn := quarterTurns[0]
	for dir, n := range m.turned {
		if dir > 0 && n > m.glyphs/2 {
			turn = quarterTurns[dir]
			m = &contentMachine{d: d, page: page, ctm: turn, roles: roles}
			m.process(content)
			break
		}
	}
	m.runs = d.visibleRuns(page, m.runs, turn)
	return pageText{runs: dedupeFakeBoldRuns(m.runs), rules: m.rules, glyphs: m.glyphs, unknown: m.unknown, skipped: skipped}
}

// maxPageTreeDepth 는 상위 쪽 노드를 거슬러 올라가는 한도다(순환 보호).
const maxPageTreeDepth = 32

// inheritedNumbers 는 쪽에 없으면 상위 노드에서 물려받는 숫자 배열이다.
func (d *Document) inheritedNumbers(page Dict, key string) []float64 {
	for range maxPageTreeDepth {
		if _, ok := page[key]; ok {
			return d.numbers(page, key)
		}
		parent, err := resolveDict(d, page["Parent"])
		if err != nil {
			break
		}
		page = parent
	}
	return []float64{}
}

// visibleRuns 는 쪽의 보이는 자리(CropBox, 없으면 MediaBox) 밖에 있는 글을 뺀다.
// 펼친 책을 반으로 나눈 PDF 는 옆 쪽의 글이 이 자리 밖에 그대로 남아 있다.
func (d *Document) visibleRuns(page Dict, runs []TextRun, turn [6]float64) []TextRun {
	for _, key := range []string{"CropBox", "MediaBox"} {
		box := d.inheritedNumbers(page, key)
		if len(box) != 4 || box[0] == box[2] || box[1] == box[3] {
			continue
		}
		a := mulMatrix([6]float64{1, 0, 0, 1, box[0], box[1]}, turn)
		b := mulMatrix([6]float64{1, 0, 0, 1, box[2], box[3]}, turn)
		left, right := math.Min(a[4], b[4]), math.Max(a[4], b[4])
		bottom, top := math.Min(a[5], b[5]), math.Max(a[5], b[5])
		visible := make([]TextRun, 0, len(runs))
		for _, r := range runs {
			if x := (r.X + textRunEnd(r)) / 2; x >= left && x <= right && r.Y+r.Size >= bottom && r.Y <= top {
				visible = append(visible, r)
			}
		}
		return visible
	}
	return runs
}

// pageContent 는 쪽의 콘텐츠 스트림을 이어 붙인다. 연산자와 피연산자가 스트림
// 경계에 걸쳐 있을 수 있어 하나로 읽는다. 읽지 못한 스트림은 건너뛰고 이유를
// 함께 돌려준다. Contents 가 없는 빈 쪽은 정상이다.
func (d *Document) pageContent(page Dict) ([]byte, []string) {
	skipped := []string{}
	if page["Contents"].kind == objNull {
		return []byte{}, skipped
	}
	parts, ok := d.array(page["Contents"])
	if !ok {
		data, err := d.streamBytes(page["Contents"])
		if err != nil {
			return []byte{}, append(skipped, err.Error())
		}
		if ref, ok := page["Contents"].asRef(); ok {
			d.releasePageContent(ref)
		}
		return data, skipped
	}
	var buf bytes.Buffer
	for _, c := range parts {
		data, err := d.streamBytes(c)
		if err != nil {
			skipped = append(skipped, err.Error())
			continue
		}
		buf.Write(data)
		if ref, ok := c.asRef(); ok {
			d.releasePageContent(ref)
		}
		buf.WriteByte('\n')
	}
	return buf.Bytes(), skipped
}

// Content streams can be read again from xref after the page is processed.
func (d *Document) releasePageContent(ref Ref) {
	_, ok := d.xref[ref.Num]
	if !ok {
		return
	}

	obj, ok := d.objs[ref.Num]
	if !ok {
		return
	}
	stream, ok := obj.asStream()
	if !ok {
		return
	}
	d.cachedStreamBytes -= len(stream.Data)
	delete(d.objs, ref.Num)
}
