package hwpx

import (
	"encoding/binary"
	"strconv"
	"strings"
	"testing"

	"narak/internal/hwp"
)

func TestPAE_HWPX_HWPPageBinding_Spec(t *testing.T) {
	for _, test := range []struct {
		binding uint32
		want    string
	}{{0, "LEFT_ONLY"}, {1, "LEFT_RIGHT"}, {2, "TOP_BOTTOM"}} {
		t.Run(test.want, func(t *testing.T) {
			data := make([]byte, 40)
			binary.LittleEndian.PutUint32(data[0:4], 84188)
			binary.LittleEndian.PutUint32(data[4:8], 59528)
			binary.LittleEndian.PutUint32(data[32:36], 1700)
			binary.LittleEndian.PutUint32(data[36:40], test.binding<<1|1)
			got := hwpPagePrXML([]*hwp.Record{{Tag: hwp.TagPageDef, Data: data}})
			want := `<hp:pagePr landscape="NARROWLY" width="84188" height="59528" gutterType="` + test.want + `"><hp:margin header="0" footer="0" gutter="1700" left="0" right="0" top="0" bottom="0"/></hp:pagePr>`
			if got != want {
				t.Errorf("pagePr = %s, want %s", got, want)
			}
		})
	}
}

func TestPAE_HWPX_HWPFixedLineSpacing_Spec(t *testing.T) {
	data := make([]byte, 28)
	binary.LittleEndian.PutUint32(data[0:4], 1)
	binary.LittleEndian.PutUint32(data[24:28], 3200)
	shape, ok := hwp.DecodeParaShape(data)
	if !ok {
		t.Fatal("failed to decode paragraph shape")
	}
	reg := newStyleRegistry()
	hwpParaPrID(hwp.DocStyles{ParaShapes: []hwp.ParaShape{shape}}, 0, reg)
	header := string(injectHeaderStyles(headerXML, reg))
	want := `<hh:lineSpacing type="FIXED" value="1600" unit="HWPUNIT"/></hp:case>`
	legacy := `<hh:lineSpacing type="FIXED" value="3200" unit="HWPUNIT"/></hp:default>`
	if !strings.Contains(header, want) || !strings.Contains(header, legacy) {
		t.Errorf("fixed line spacing must convert to 1600 HWPUNIT and retain legacy value 3200")
	}
}

// headerListIDs returns the id attributes of every open element inside the
// first <list ...>...</list> block of hdr, and the block's itemCnt.
func headerListIDs(t *testing.T, hdr, list, open string) ([]int, int) {
	t.Helper()
	start := strings.Index(hdr, "<"+list+" ")
	if start < 0 {
		t.Fatalf("header has no <%s>", list)
	}
	end := strings.Index(hdr[start:], "</"+list+">")
	if end < 0 {
		t.Fatalf("header has no </%s>", list)
	}
	block := hdr[start : start+end]
	cnt := -1
	if i := strings.Index(block, `itemCnt="`); i >= 0 && i < strings.Index(block, ">") {
		v := block[i+len(`itemCnt="`):]
		n, err := strconv.Atoi(v[:strings.Index(v, `"`)])
		if err != nil {
			t.Fatalf("%s itemCnt: %v", list, err)
		}
		cnt = n
	}
	var ids []int
	for rest := block; ; {
		i := strings.Index(rest, open)
		if i < 0 {
			break
		}
		rest = rest[i+len(open):]
		j := strings.Index(rest, `id="`)
		v := rest[j+len(`id="`):]
		n, err := strconv.Atoi(v[:strings.Index(v, `"`)])
		if err != nil {
			t.Fatalf("%s id: %v", open, err)
		}
		ids = append(ids, n)
	}
	return ids, cnt
}

// TestPAE_HWPX_HeaderIDsContiguous_Spec pins that header.xml numbers every
// charPr and paraPr 0..n-1, every borderFill and bullet 1..n (their IDRef 0
// means "none"), with a matching itemCnt.
// Hancom Office resolves IDRefs by list position, so a gap (the old custom
// IDs started at 100) makes it apply the wrong character and paragraph shapes.
func TestPAE_HWPX_HeaderIDsContiguous_Spec(t *testing.T) {
	reg := newStyleRegistry()
	ds := hwp.DocStyles{
		CharShapes: []hwp.CharShape{{SizePt: 10}, {SizePt: 20, Bold: true}},
		ParaShapes: []hwp.ParaShape{
			{Align: "left", LineSpacing: 160, Left: 1000, Indent: -1000, HeadType: 3, HeadID: 1},
			{Align: "center", LineSpacing: 130},
		},
		Bullets: []rune{'-'},
	}
	reg.registerChar(ds.ToCharStyle(0))
	reg.registerChar(ds.ToCharStyle(1))
	hwpParaPrID(ds, 0, reg)
	hwpParaPrID(ds, 1, reg)
	reg.registerBorderFill("solid", "#D9E2F3")
	reg.registerBorderFill("solid", "#FFFFFF")

	hdr := string(injectHeaderStyles(headerXML, reg))
	for _, c := range []struct {
		list, open string
		first      int
	}{
		{"hh:charProperties", "<hh:charPr ", 0},
		{"hh:paraProperties", "<hh:paraPr ", 0},
		{"hh:borderFills", "<hh:borderFill ", 1},
		{"hh:bullets", "<hh:bullet ", 1},
	} {
		ids, cnt := headerListIDs(t, hdr, c.list, c.open)
		if cnt != len(ids) {
			t.Errorf("%s itemCnt=%d, has %d entries", c.list, cnt, len(ids))
		}
		for i, id := range ids {
			if id != c.first+i {
				t.Errorf("%s ids = %v, want %d..%d", c.list, ids, c.first, c.first+len(ids)-1)
				break
			}
		}
	}
}

// TestPAE_HWPX_HWPRunsAndParaShape_Spec pins how ConvertFromHWP writes one
// paragraph: spaces at a character-shape boundary survive, CHAR_SHAPE 0 is a
// real shape, raw PARA_CHAR_SHAPE positions skip control characters, and the
// PARA_SHAPE margins, indent and bullet reach paraPr.
func TestPAE_HWPX_HWPRunsAndParaShape_Spec(t *testing.T) {
	ds := hwp.DocStyles{
		CharShapes: []hwp.CharShape{{SizePt: 15, Bold: true}, {SizePt: 11}},
		ParaShapes: []hwp.ParaShape{{Align: "left", LineSpacing: 160, Left: 1000, Indent: -1000, Prev: 601, HeadType: 3, HeadID: 1}},
		Bullets:    []rune{'-'},
	}
	// "가 나다" with a field-end control after the space: the control is 8 raw
	// units and absent from Text, so the raw run start 10 is Text offset 2 ("나").
	p := &hwp.Paragraph{
		Text:       "가 나다",
		Controls:   []hwp.Control{{Code: hwp.CtrlFieldEnd, Pos: 2}},
		CharShapes: []hwp.CharShapeRun{{Pos: 0, ShapeID: 0}, {Pos: 10, ShapeID: 1}},
	}
	reg := newStyleRegistry()
	var b strings.Builder
	var bins []binItem
	next := 1
	writeHWPParasXML(&b, []*hwp.Paragraph{p}, ds, nil, false, reg, &bins, &next, "", nil)
	out := b.String()

	c0 := reg.registerChar(ds.ToCharStyle(0))
	c1 := reg.registerChar(ds.ToCharStyle(1))
	if c0 == 0 || c0 == c1 {
		t.Fatalf("char IDs %d/%d: CHAR_SHAPE 0 must get its own charPr", c0, c1)
	}
	for _, want := range []string{
		`<hp:run charPrIDRef="` + strconv.Itoa(c0) + `"><hp:t>가 </hp:t></hp:run>`,
		`<hp:run charPrIDRef="` + strconv.Itoa(c1) + `"><hp:t>나다</hp:t></hp:run>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}

	hdr := string(injectHeaderStyles(headerXML, reg))
	pid := hwpParaPrID(ds, 0, reg)
	if !strings.Contains(out, `paraPrIDRef="`+strconv.Itoa(pid)+`"`) {
		t.Errorf("paragraph does not use paraPr %d:\n%s", pid, out)
	}
	i := strings.Index(hdr, `<hh:paraPr id="`+strconv.Itoa(pid)+`"`)
	if i < 0 {
		t.Fatalf("header has no paraPr %d", pid)
	}
	para := hdr[i : i+strings.Index(hdr[i:], "</hh:paraPr>")]
	for _, want := range []string{
		`horizontal="LEFT"`,
		`<hh:heading type="BULLET" idRef="` + strconv.Itoa(reg.bulletBase) + `" level="0"/>`,
		`<hc:intent value="-500" unit="HWPUNIT"/><hc:left value="500" unit="HWPUNIT"/>`,
		`<hc:prev value="300" unit="CHAR"/>`,
		`<hp:default><hh:margin><hc:intent value="-1000" unit="HWPUNIT"/><hc:left value="1000" unit="HWPUNIT"/>`,
		`<hc:prev value="601" unit="HWPUNIT"/>`,
	} {
		if !strings.Contains(para, want) {
			t.Errorf("paraPr %d missing %s:\n%s", pid, want, para)
		}
	}
	if !strings.Contains(hdr, `<hh:bullet id="`+strconv.Itoa(reg.bulletBase)+`" char="-"`) {
		t.Errorf("header has no bullet '-'")
	}
}

func TestPAE_HWPX_HWPBreaksAndTableProperties_Spec(t *testing.T) {
	paras := []*hwp.Paragraph{
		{Header: hwp.ParaHeader{BreakType: 4}, Tables: []*hwp.Table{{Attrs: 1, CellSpacing: 200}}},
		{Header: hwp.ParaHeader{BreakType: 8}, Tables: []*hwp.Table{{Attrs: 2 | 4 | 8}}},
	}
	var bins []binItem
	out := buildHWPToHWPXSection(paras, buildPagePrXML(nil), hwp.DocStyles{}, nil, false, newStyleRegistry(), &bins, hwpSectionTextLayout{}, nil)
	for _, want := range []string{
		`pageBreak="1" columnBreak="0"`,
		`pageBreak="0" columnBreak="1"`,
		`pageBreak="TABLE" repeatHeader="0" rowCnt="1" colCnt="1" cellSpacing="200"`,
		`pageBreak="CELL" repeatHeader="1" rowCnt="1" colCnt="1" cellSpacing="0" borderFillIDRef="2" noAdjust="1"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
}
