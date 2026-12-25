package pdf

import (
	"strconv"
	"strings"

	"narak/internal/docir"
)

// /NarakIR 스트림 형식(줄 단위, 버전 1):
//
//	narak-ir 1
//	title "<따옴표 문자열>"
//	section
//	name "<..>"
//	header "<..>"
//	footer "<..>"
//	pagenum 0|1
//	pagedef -|w,h,ml,mr,mt,mb,hm,fm,landscape
//	md <바이트 수>
//	<마크다운 바이트>
const irMagic = "narak-ir 1"

// encodeIR 은 구역마다 머리 정보와 마크다운을 적는다.
func encodeIR(doc *docir.Document) []byte {
	var b strings.Builder
	b.WriteString(irMagic + "\n")
	b.WriteString("title " + strconv.Quote(doc.Title) + "\n")
	for _, sec := range doc.Sections {
		md := docir.ToMarkdown(&docir.Document{Sections: []docir.Section{sec}})
		b.WriteString("section\n")
		b.WriteString("name " + strconv.Quote(sec.Name) + "\n")
		b.WriteString("header " + strconv.Quote(sec.Header) + "\n")
		b.WriteString("footer " + strconv.Quote(sec.Footer) + "\n")
		pn := "0"
		if sec.PageNum {
			pn = "1"
		}
		b.WriteString("pagenum " + pn + "\n")
		b.WriteString("pagedef " + pageDefString(sec.PageDef) + "\n")
		b.WriteString("md " + strconv.Itoa(len(md)) + "\n")
		b.WriteString(md)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func pageDefString(p *docir.PageDef) string {
	if p == nil {
		return "-"
	}
	land := uint32(0)
	if p.Landscape {
		land = 1
	}
	vals := []uint32{p.Width, p.Height, p.MarginLeft, p.MarginRight, p.MarginTop, p.MarginBottom, p.HeaderMargin, p.FooterMargin, land}
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.FormatUint(uint64(v), 10)
	}
	return strings.Join(parts, ",")
}

func parsePageDef(s string) (*docir.PageDef, bool) {
	parts := strings.Split(s, ",")
	if len(parts) != 9 {
		return &docir.PageDef{}, false
	}
	vals := make([]uint32, 9)
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return &docir.PageDef{}, false
		}
		vals[i] = uint32(v)
	}
	return &docir.PageDef{
		Width: vals[0], Height: vals[1], MarginLeft: vals[2], MarginRight: vals[3],
		MarginTop: vals[4], MarginBottom: vals[5], HeaderMargin: vals[6], FooterMargin: vals[7],
		Landscape: vals[8] == 1,
	}, true
}

// irReader 는 /NarakIR 본문을 줄 단위로 읽는다.
type irReader struct {
	s string
	i int
}

func (r *irReader) line() (string, bool) {
	if r.i >= len(r.s) {
		return "", false
	}
	j := strings.IndexByte(r.s[r.i:], '\n')
	if j < 0 {
		return "", false
	}
	l := r.s[r.i : r.i+j]
	r.i += j + 1
	return l, true
}

// field 는 "key 값" 줄을 읽어 값을 돌려준다.
func (r *irReader) field(key string) (string, bool) {
	l, ok := r.line()
	if !ok || !strings.HasPrefix(l, key+" ") {
		return "", false
	}
	return l[len(key)+1:], true
}

func (r *irReader) quoted(key string) (string, bool) {
	v, ok := r.field(key)
	if !ok {
		return "", false
	}
	s, err := strconv.Unquote(v)
	if err != nil {
		return "", false
	}
	return s, true
}

// decodeIR 은 encodeIR 결과를 IR 로 되돌린다. 형식이 맞지 않으면 ok=false.
func decodeIR(src []byte) (*docir.Document, bool) {
	r := &irReader{s: string(src)}
	if l, ok := r.line(); !ok || l != irMagic {
		return &docir.Document{}, false
	}
	title, ok := r.quoted("title")
	if !ok {
		return &docir.Document{}, false
	}
	doc := &docir.Document{Title: title}
	for {
		l, ok := r.line()
		if !ok {
			break
		}
		if l != "section" {
			return &docir.Document{}, false
		}
		sec, ok := r.section()
		if !ok {
			return &docir.Document{}, false
		}
		doc.Sections = append(doc.Sections, sec)
	}
	return doc, true
}

func (r *irReader) section() (docir.Section, bool) {
	var sec docir.Section
	var ok bool
	if sec.Name, ok = r.quoted("name"); !ok {
		return sec, false
	}
	if sec.Header, ok = r.quoted("header"); !ok {
		return sec, false
	}
	if sec.Footer, ok = r.quoted("footer"); !ok {
		return sec, false
	}
	pn, ok := r.field("pagenum")
	if !ok {
		return sec, false
	}
	sec.PageNum = pn == "1"
	pd, ok := r.field("pagedef")
	if !ok {
		return sec, false
	}
	if pd != "-" {
		if sec.PageDef, ok = parsePageDef(pd); !ok {
			return sec, false
		}
	}
	n, ok := r.field("md")
	if !ok {
		return sec, false
	}
	size, err := strconv.Atoi(n)
	if err != nil || size < 0 || r.i+size+1 > len(r.s) {
		return sec, false
	}
	md := r.s[r.i : r.i+size]
	r.i += size + 1
	if parsed := docir.FromMarkdown(md); len(parsed.Sections) > 0 {
		sec.Blocks = parsed.Sections[0].Blocks
	}
	return sec, true
}

// narakIR 은 카탈로그의 /NarakIR 스트림을 읽는다. narak 이 만든 PDF 가 아니면 ok=false.
func (d *Document) narakIR() ([]byte, bool) {
	catalog, err := resolveDict(d, d.root)
	if err != nil {
		return nil, false
	}
	ref, ok := catalog["NarakIR"]
	if !ok {
		return nil, false
	}
	data, err := d.streamBytes(ref)
	if err != nil {
		return nil, false
	}
	return data, true
}
