package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type objStmRef struct {
	stmNum uint64
	idx    int
}

// Document 는 로드된 PDF 문서다.
type Document struct {
	data   []byte
	root   object
	xref   map[uint64]int64
	objStm map[uint64]objStmRef
	objs   map[uint64]object
	fonts  map[uint64]*fontInfo
	// cachedStreamBytes 는 objs 에 캐시한 스트림의 풀린 바이트 합이다.
	cachedStreamBytes int
	// tags 는 한 번 읽은 구조 태그 트리다.
	tags *structTree
	// pageNumbers 는 쪽 객체 번호마다의 쪽 번호(1부터)다. Pages 가 채운다.
	pageNumbers map[uint64]int
	// dests 는 이름 붙은 목적지마다의 쪽 번호다.
	dests map[string]int
	// encrypted 는 본문이 암호화됐는지다.
	encrypted bool
}

// Open 은 PDF 바이트를 파싱해 Document 를 만든다.
func Open(data []byte) (*Document, error) {
	// Offsets count from the header, which a byte order mark or a mail header
	// may push back.
	if at := bytes.Index(data[:min(len(data), headerSearch)], []byte("%PDF-")); at > 0 {
		data = data[at:]
	}
	d := &Document{
		data:   data,
		xref:   map[uint64]int64{},
		objStm: map[uint64]objStmRef{},
		objs:   map[uint64]object{},
		fonts:  map[uint64]*fontInfo{},

		pageNumbers: map[uint64]int{},
	}
	off, err := d.findStartXref()
	if err != nil {
		return nil, err
	}
	if err := d.loadXref(off); err != nil {
		return nil, err
	}
	if d.encrypted {
		return nil, ErrEncrypted
	}
	return d, nil
}

// headerSearch is how far into the file the header may start.
const headerSearch = 1024

// ErrEncrypted reports a PDF whose text and images are encrypted. Reading it
// as it stands would give garbage.
var ErrEncrypted = errors.New("pdf: encrypted document is not supported")

// findStartXref 는 마지막 "startxref" 위치의 오프셋을 찾는다.
func (d *Document) findStartXref() (int, error) {
	s := string(d.data)
	idx := strings.LastIndex(s, "startxref")
	if idx < 0 {
		return 0, errors.New("pdf: startxref 없음")
	}
	l := &lexer{b: d.data, i: idx + len("startxref")}
	l.skipWS()
	f, err := l.parseNumber()
	if err != nil {
		return 0, err
	}
	return int(f), nil
}

// loadXref 는 오프셋의 클래식 xref 테이블 또는 xref 스트림을 읽고 /Prev 체인을 따라간다.
func (d *Document) loadXref(off int) error {
	seen := map[int]bool{}
	for off > 0 && !seen[off] {
		seen[off] = true
		l := &lexer{b: d.data, i: off}
		l.skipWS()
		if strings.HasPrefix(string(d.data[l.i:]), "xref") {
			trailer, err := d.readXrefClassic(l)
			if err != nil {
				return err
			}
			if d.root.kind == objNull {
				d.root = trailer["Root"]
			}
			d.encrypted = d.encrypted || trailer["Encrypt"].kind != objNull
			off = intOf(trailer["Prev"])
			continue
		}
		obj, err := d.parseIndirect(l)
		if err != nil {
			return err
		}
		str, ok := obj.asStream()
		if !ok {
			return errors.New("pdf: xref 스트림 아님")
		}
		if err := d.parseXrefStream(str); err != nil {
			return err
		}
		if d.root.kind == objNull {
			d.root = str.Dict["Root"]
		}
		d.encrypted = d.encrypted || str.Dict["Encrypt"].kind != objNull
		off = intOf(str.Dict["Prev"])
	}
	return nil
}

// readXrefClassic 은 클래식 xref 테이블을 읽고 trailer 사전을 반환한다.
func (d *Document) readXrefClassic(l *lexer) (Dict, error) {
	l.i += len("xref")
	for {
		l.skipWS()
		if l.i >= len(d.data) {
			return nil, errors.New("pdf: xref 끝에 trailer 없음")
		}
		if tokenIs(l, "trailer") {
			l.readToken() // trailer
			v, err := l.parseValue()
			if err != nil {
				return nil, err
			}
			if tr, ok := v.asDict(); ok {
				return tr, nil
			}
			return nil, errors.New("pdf: trailer 사전 아님")
		}
		start := readIntToken(l)
		count := readIntToken(l)
		for k := 0; k < count; k++ {
			objOff := readIntToken(l)
			readIntToken(l) // gen
			typ := l.readToken()
			if typ == "n" {
				d.xref[uint64(start)+uint64(k)] = int64(objOff)
			}
		}
	}
}

// parseXrefStream 은 cross-reference 스트림의 항목을 xref 맵에 채운다.
func (d *Document) parseXrefStream(str *Stream) error {
	wval, ok := str.Dict["W"].asArray()
	if !ok || len(wval) != 3 {
		return errors.New("pdf: xref 스트림 /W 잘못됨")
	}
	w := []int{intOf(wval[0]), intOf(wval[1]), intOf(wval[2])}
	entrySize := w[0] + w[1] + w[2]
	if entrySize <= 0 {
		return errors.New("pdf: xref 스트림 항목 크기 0")
	}
	var ranges [][2]int64
	if idx, ok := str.Dict["Index"].asArray(); ok && len(idx) >= 2 {
		for j := 0; j+1 < len(idx); j += 2 {
			ranges = append(ranges, [2]int64{int64(intOf(idx[j])), int64(intOf(idx[j+1]))})
		}
	} else {
		ranges = append(ranges, [2]int64{0, int64(intOf(str.Dict["Size"]))})
	}
	data := str.Data
	pos := 0
	for _, rg := range ranges {
		first, count := rg[0], rg[1]
		for i := int64(0); i < count && pos+entrySize <= len(data); i++ {
			typ := int64(1)
			if w[0] > 0 {
				typ = 0
				for k := 0; k < w[0]; k++ {
					typ = typ<<8 | int64(data[pos+k])
				}
			}
			f2 := int64(0)
			for k := 0; k < w[1]; k++ {
				f2 = f2<<8 | int64(data[pos+w[0]+k])
			}
			f3 := int64(0)
			for k := 0; k < w[2]; k++ {
				f3 = f3<<8 | int64(data[pos+w[0]+w[1]+k])
			}
			pos += entrySize
			objNum := uint64(first + i)
			switch typ {
			case 1:
				if _, exists := d.xref[objNum]; !exists {
					d.xref[objNum] = f2
				}
			case 2:
				if _, exists := d.objStm[objNum]; !exists {
					d.objStm[objNum] = objStmRef{stmNum: uint64(f2), idx: int(f3)}
				}
			}
		}
	}
	return nil
}

// parseIndirectHeader 는 간접 객체 머리(num gen obj)를 읽는다.
func parseIndirectHeader(l *lexer) error {
	l.skipWS()
	if _, err := l.parseNumber(); err != nil {
		return fmt.Errorf("pdf: 객체 번호 오류: %w", err)
	}
	if _, err := l.parseNumber(); err != nil {
		return fmt.Errorf("pdf: 객체 세대 오류: %w", err)
	}
	if tok := l.readToken(); tok != "obj" {
		return fmt.Errorf("pdf: 'obj' 기대, %q 받음", tok)
	}
	return nil
}

// streamDict 는 r 이 가리키는 스트림 객체의 사전만 읽는다. 스트림 데이터는
// 풀지 않으므로, 그림처럼 글 추출에 쓰지 않을 큰 스트림의 종류를 값싸게 본다.
// 스트림이 아니거나 읽지 못하면 false 다.
func (d *Document) streamDict(r Ref) (Dict, bool) {
	if o, ok := d.objs[r.Num]; ok {
		s, ok := o.asStream()
		if !ok {
			return nil, false
		}
		return s.Dict, true
	}
	off, ok := d.xref[r.Num]
	if !ok || off < 0 || off >= int64(len(d.data)) {
		return nil, false
	}
	l := &lexer{b: d.data, i: int(off)}
	if err := parseIndirectHeader(l); err != nil {
		return nil, false
	}
	val, err := l.parseValue()
	if err != nil {
		return nil, false
	}
	dict, ok := val.asDict()
	if !ok {
		return nil, false
	}
	l.skipWS()
	return dict, tokenIs(l, "stream")
}

// maxCachedStreamBytes 는 objs 에 캐시하는 풀린 스트림 바이트의 상한이다.
// 넘는 스트림은 캐시하지 않고 쓸 때마다 다시 풀어, 쪽이 많은 문서도 메모리가
// 모든 쪽의 콘텐츠만큼 늘지 않는다.
const maxCachedStreamBytes = 32 << 20

// parseIndirect 는 간접 객체 헤더(num gen obj)와 값, 선택적 stream 을 읽는다.
func (d *Document) parseIndirect(l *lexer) (object, error) {
	if err := parseIndirectHeader(l); err != nil {
		return object{}, err
	}
	val, err := l.parseValue()
	if err != nil {
		return object{}, err
	}
	if dict, ok := val.asDict(); ok {
		l.skipWS()
		if tokenIs(l, "stream") {
			l.readToken()
			return d.readStream(l, dict)
		}
	}
	return val, nil
}

// readStream 은 dict 의 /Length 만큼 원시 데이터를 읽고 필터를 적용한다.
func (d *Document) readStream(l *lexer, dict Dict) (object, error) {
	for l.i < len(d.data) && (d.data[l.i] == '\r' || d.data[l.i] == '\n') {
		l.i++
	}
	length := resolveInt(d, dict["Length"])
	if length < 0 || length > len(d.data)-l.i {
		return object{}, errors.New("pdf: 스트림 길이가 파일을 벗어남")
	}
	raw := d.data[l.i : l.i+length]
	dec, codec, err := applyFilters(d, dict, raw)
	if err != nil {
		return object{}, err
	}
	return streamObject(&Stream{Dict: dict, Data: dec, Codec: codec}), nil
}

// loadObject 는 객체 번호로 캐시된 값을 반환한다.
func (d *Document) loadObject(num uint64) (object, error) {
	if o, ok := d.objs[num]; ok {
		return o, nil
	}
	off, ok := d.xref[num]
	if !ok {
		if ref, ok2 := d.objStm[num]; ok2 {
			if err := d.loadObjStm(ref.stmNum); err != nil {
				return object{}, err
			}
			if o, ok3 := d.objs[num]; ok3 {
				return o, nil
			}
		}
		return object{}, fmt.Errorf("pdf: 객체 %d 가 xref 에 없음", num)
	}
	o, err := d.parseObjectAt(int(off))
	if err != nil {
		return object{}, err
	}
	if s, ok := o.asStream(); ok {
		if d.cachedStreamBytes+len(s.Data) > maxCachedStreamBytes {
			return o, nil
		}
		d.cachedStreamBytes += len(s.Data)
	}
	d.objs[num] = o
	return o, nil
}

func (d *Document) loadObjStm(stmNum uint64) error {
	raw, err := d.loadObject(stmNum)
	if err != nil {
		return err
	}
	stm, ok := raw.asStream()
	if !ok {
		return fmt.Errorf("pdf: 객체 스트림 %d 가 스트림이 아님", stmNum)
	}
	n := intOf(stm.Dict["N"])
	first := intOf(stm.Dict["First"])
	if n <= 0 || first < 0 || first > len(stm.Data) {
		return fmt.Errorf("pdf: 객체 스트림 %d 헤더 잘못됨", stmNum)
	}
	hl := &lexer{b: stm.Data[:first], i: 0}
	type entry struct {
		num uint64
		off int
	}
	entries := make([]entry, 0, n)
	for i := 0; i < n; i++ {
		numVal, err := hl.parseNumber()
		if err != nil {
			return fmt.Errorf("pdf: 객체 스트림 %d 번호 파싱 실패: %w", stmNum, err)
		}
		offVal, err := hl.parseNumber()
		if err != nil {
			return fmt.Errorf("pdf: 객체 스트림 %d 오프셋 파싱 실패: %w", stmNum, err)
		}
		entries = append(entries, entry{num: uint64(numVal), off: int(offVal)})
	}
	for _, e := range entries {
		abs := first + e.off
		if abs < 0 || abs >= len(stm.Data) {
			continue
		}
		if _, exists := d.objs[e.num]; exists {
			continue
		}
		val, err := (&lexer{b: stm.Data, i: abs}).parseValue()
		if err != nil {
			return fmt.Errorf("pdf: 객체 스트림 %d 내 객체 %d 파싱 실패: %w", stmNum, e.num, err)
		}
		d.objs[e.num] = val
	}
	return nil
}

func (d *Document) parseObjectAt(off int) (object, error) {
	return d.parseIndirect(&lexer{b: d.data, i: off})
}

// resolveRef 는 참조를 실제 객체로, 그 외 값은 그대로 반환한다.
func (d *Document) resolveRef(v object) (object, error) {
	if r, ok := v.asRef(); ok {
		return d.loadObject(r.Num)
	}
	return v, nil
}

// resolveInt 는 숫자 또는 참조인 값을 int 로 바꾼다.
func resolveInt(d *Document, v object) int {
	o, err := d.resolveRef(v)
	if err != nil {
		return 0
	}
	if f, ok := o.asNumber(); ok {
		return int(f)
	}
	return 0
}

// resolveName 는 값이 (참조를 거쳐) Name 인지 확인해 반환한다.
func resolveName(d *Document, v object) (string, bool) {
	o, err := d.resolveRef(v)
	if err != nil {
		return "", false
	}
	if n, ok := o.asName(); ok {
		return string(n), true
	}
	return "", false
}

func readIntToken(l *lexer) int {
	t := l.readToken()
	n, _ := strconv.Atoi(t)
	return n
}

func tokenIs(l *lexer, kw string) bool {
	save := l.i
	t := l.readToken()
	l.i = save
	return t == kw
}
