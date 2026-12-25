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
}

// cTok 는 콘텐츠 스트림의 연산자/피연산자 토큰이다.
type cTok struct {
	typ int // 0 연산자, 1 숫자, 2 문자열, 3 배열, 4 이름
	op  string
	num float64
	str []byte
	arr []cTok
}

func isNumStart(c byte) bool {
	return c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')
}

// tokenizeContent 는 콘텐츠 스트림 바이트를 토큰 목록으로 만든다.
func tokenizeContent(data []byte) []cTok {
	var toks []cTok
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
				toks = append(toks, cTok{typ: 2, str: []byte(s)})
			}
		case c == '<':
			if l.i+1 < len(data) && data[l.i+1] == '<' {
				if _, err := l.parseDict(); err != nil {
					return toks
				}
			} else if s, err := l.parseHexString(); err == nil {
				toks = append(toks, cTok{typ: 2, str: []byte(s)})
			}
		case c == '[':
			arr, _ := l.parseArray()
			var ca []cTok
			for _, v := range arr {
				switch t := v.(type) {
				case float64:
					ca = append(ca, cTok{typ: 1, num: t})
				case string:
					ca = append(ca, cTok{typ: 2, str: []byte(t)})
				}
			}
			toks = append(toks, cTok{typ: 3, arr: ca})
		case c == '/':
			if n, err := l.parseName(); err == nil {
				toks = append(toks, cTok{typ: 4, str: []byte(n)})
			}
		case isNumStart(c):
			if f, err := l.parseNumber(); err == nil {
				toks = append(toks, cTok{typ: 1, num: f})
			}
		default:
			op := l.readToken()
			if op == "" {
				return toks
			}
			if op == "BI" {
				skipInlineImage(data, &l.i)
			}
			toks = append(toks, cTok{typ: 0, op: op})
		}
	}
	return toks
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

// fontInfo 는 콘텐츠 텍스트 디코딩에 쓰는 폰트 메타데이터다.
type fontInfo struct {
	toUnicode unicodeCMap
	firstChar int
	widths    []float64
}

// contentMachine 은 콘텐츠 연산자를 실행하며 텍스트 런을 수집한다.
type contentMachine struct {
	d          *Document
	page       Dict
	runs       []TextRun
	font       *fontInfo
	fonts      map[string]*fontInfo
	fontSize   float64
	leading    float64
	charSpace  float64
	wordSpace  float64
	Tm         [6]float64
	lineMatrix [6]float64
	ctm        [6]float64
	ctmStack   [][6]float64
}

func (m *contentMachine) process(toks []cTok) {
	var pending []cTok
	for _, tk := range toks {
		if tk.typ == 0 {
			m.eval(tk.op, pending)
			pending = nil
			continue
		}
		pending = append(pending, tk)
	}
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
			m.leading = -y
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
		m.ctmStack = append(m.ctmStack, m.ctm)
	case "Q":
		if n := len(m.ctmStack); n > 0 {
			m.ctm = m.ctmStack[n-1]
			m.ctmStack = m.ctmStack[:n-1]
		}
	case "Tf":
		if name, size, ok := takeFontOperand(p); ok {
			m.setFont(name, size)
		}
	case "TL":
		if n, ok := takeOneNum(p); ok {
			m.leading = n
		}
	case "Tc":
		if n, ok := takeOneNum(p); ok {
			m.charSpace = n
		}
	case "Tw":
		if n, ok := takeOneNum(p); ok {
			m.wordSpace = n
		}
	case "Tz", "Ts", "Th":
		// 무시
	case "T*":
		m.nextLine()
	case "BT":
		m.Tm = [6]float64{1, 0, 0, 1, 0, 0}
		m.lineMatrix = m.Tm
	case "ET":
	}
}

func (m *contentMachine) setFont(name string, size float64) {
	m.fontSize = size
	m.font = m.loadFont(name)
}

func (m *contentMachine) loadFont(name string) *fontInfo {
	if m.fonts != nil {
		if cached, ok := m.fonts[name]; ok {
			return cached
		}
	} else {
		m.fonts = map[string]*fontInfo{}
	}
	fi := &fontInfo{firstChar: 0}
	fonts, ok := pageResourceRef(m.d, m.page, "Font")
	if !ok {
		m.fonts[name] = fi
		return fi
	}
	fd, err := resolveDict(m.d, fonts)
	if err != nil {
		m.fonts[name] = fi
		return fi
	}
	fontVal, ok := fd[name]
	if !ok {
		m.fonts[name] = fi
		return fi
	}
	fontDict, err := resolveDict(m.d, fontVal)
	if err != nil {
		m.fonts[name] = fi
		return fi
	}
	if tu, ok := fontDict["ToUnicode"]; ok {
		if ref, isRef := tu.(Ref); isRef && m.d.cmaps != nil {
			if cm, hit := m.d.cmaps[ref.Num]; hit {
				fi.toUnicode = cm
			} else if data, err := m.d.streamBytes(tu); err == nil {
				cm := parseToUnicode(data)
				m.d.cmaps[ref.Num] = cm
				fi.toUnicode = cm
			}
		} else if data, err := m.d.streamBytes(tu); err == nil {
			fi.toUnicode = parseToUnicode(data)
		}
	}
	if fc, ok := fontDict["FirstChar"].(float64); ok {
		fi.firstChar = int(fc)
	}
	if widths, ok := fontDict["Widths"].([]interface{}); ok {
		for _, w := range widths {
			if f, ok := w.(float64); ok {
				fi.widths = append(fi.widths, f)
			}
		}
	}
	m.fonts[name] = fi
	return fi
}

func (m *contentMachine) showArray(arr []cTok) {
	for _, t := range arr {
		if t.typ == 1 {
			m.Tm[4] += -t.num / 1000 * m.fontSize
		} else if t.typ == 2 {
			m.showString(t.str)
		}
	}
}

func (m *contentMachine) showString(bs []byte) {
	text := m.decode(bs)
	sz := m.fontSize
	var w float64
	if m.font != nil && len(m.font.widths) > 0 {
		for i := 0; i < len(bs); i++ {
			w += m.font.width(int32(bs[i]), sz)
		}
	} else {
		w = float64(len(bs)) * sz * 0.5
	}
	if strings.TrimSpace(text) != "" {
		ux := m.Tm[4]*m.ctm[0] + m.Tm[5]*m.ctm[2] + m.ctm[4]
		uy := m.Tm[4]*m.ctm[1] + m.Tm[5]*m.ctm[3] + m.ctm[5]
		effSz := math.Abs(sz) * math.Hypot(m.ctm[2], m.ctm[3])
		if effSz == 0 {
			effSz = math.Abs(sz)
		}
		m.runs = append(m.runs, TextRun{Text: text, X: ux, Y: uy, Size: effSz})
	}
	spaces := float64(bytes.Count(bs, []byte{' '}))
	m.Tm[4] += w + m.charSpace + m.wordSpace*spaces
}

func (m *contentMachine) decode(bs []byte) string {
	if m.font != nil {
		return m.font.toUnicode.decode(bs)
	}
	return unicodeCMap{}.decode(bs)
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

func dedupeFakeBoldRuns(runs []TextRun) []TextRun {
	if len(runs) <= 1 {
		return runs
	}
	kept := make([]TextRun, 0, len(runs))
	for _, r := range runs {
		tol := math.Max(1.0, math.Abs(r.Size)*0.3)
		dup := false
		for i := len(kept) - 1; i >= 0; i-- {
			k := kept[i]
			if k.Text == r.Text && math.Abs(r.X-k.X) <= tol && math.Abs(r.Y-k.Y) <= tol {
				dup = true
				break
			}
		}
		if !dup {
			kept = append(kept, r)
		}
	}
	return kept
}

func (m *contentMachine) setMatrix(n [6]float64) {
	m.Tm = n
	m.lineMatrix = n
}

func (m *contentMachine) nextLine() {
	m.Tm = m.lineMatrix
	m.translateLine(0, -m.leading)
}

// fontInfo.width 는 코드 1000단위 폭을 사용자 폭으로 바꾼다.
func (fi *fontInfo) width(code int32, size float64) float64 {
	if fi != nil && len(fi.widths) > 0 {
		idx := int(code) - fi.firstChar
		if idx >= 0 && idx < len(fi.widths) {
			return fi.widths[idx] / 1000 * size
		}
	}
	return size * 0.5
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

func takeLastArray(p []cTok) ([]cTok, bool) {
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
func pageResourceRef(d *Document, page Dict, key string) (interface{}, bool) {
	for p := page; p != nil; {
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
	return nil, false
}

// streamBytes 는 값(참조 포함)을 스트림으로 해석해 디코딩된 데이터를 반환한다.
func (d *Document) streamBytes(v interface{}) ([]byte, error) {
	o, err := d.resolveRef(v)
	if err != nil {
		return nil, err
	}
	if s, ok := o.(*Stream); ok {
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
	if err := d.collectPages(kids, &pages); err != nil {
		return nil, err
	}
	return pages, nil
}

func (d *Document) collectPages(node Dict, out *[]Dict) error {
	typ, _ := resolveName(d, node["Type"])
	kids, _ := node["Kids"].([]interface{})
	if typ == "Pages" || (typ == "" && kids != nil) {
		for _, k := range kids {
			child, err := resolveDict(d, k)
			if err != nil {
				return err
			}
			if err := d.collectPages(child, out); err != nil {
				return err
			}
		}
		return nil
	}
	*out = append(*out, node)
	return nil
}

// pageRuns 는 페이지의 콘텐츠 스트림(들)을 실행해 텍스트 런을 반환한다.
func (d *Document) pageRuns(page Dict) ([]TextRun, error) {
	var runs []TextRun
	contents, ok := page["Contents"]
	if !ok {
		return runs, nil
	}
	m := &contentMachine{
		d:    d,
		page: page,
		ctm:  [6]float64{1, 0, 0, 1, 0, 0},
	}
	if arr, ok := contents.([]interface{}); ok {
		for _, c := range arr {
			if data, err := d.streamBytes(c); err == nil {
				m.process(tokenizeContent(data))
			}
		}
	} else if data, err := d.streamBytes(contents); err == nil {
		m.process(tokenizeContent(data))
	}
	return dedupeFakeBoldRuns(m.runs), nil
}
