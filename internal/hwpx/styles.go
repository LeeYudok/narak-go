package hwpx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"narak/internal/docir"
)

type borderSideSpec struct {
	typ, width, color string
}

type customBorderFillKey struct {
	sides      [4]borderSideSpec
	bgColor    string
	hatchColor string
	hatchStyle string
}

const scriptCount = 7

type charSpec struct {
	style                              docir.CharStyle
	font, ratio, spacing, size, offset [scriptCount]int
}

// paraSpec is one custom paraPr. Margins and non-percent line values retain
// their HWP binary representation.
type paraSpec struct {
	align                                           string // LEFT, RIGHT, CENTER, JUSTIFY, DISTRIBUTE
	lineType                                        string // PERCENT, FIXED, BETWEEN_LINES, AT_LEAST
	lineValue                                       int
	left, right, indent, prev, next                 int
	heading, breakLatin, breakHangul, lineWrap      string
	headID, level, tabID, condense                  int
	widowOrphan, keepWithNext, keepLines, pageBreak bool
}

type paraHeadSpec struct {
	level          int
	start          int
	align          string
	useInstWidth   bool
	autoIndent     bool
	widthAdjust    int
	textOffsetType string
	textOffset     int
	numFormat      string
	format         string
	charPrID       uint32
	checkable      bool
}

type numberingSpec struct {
	start  int
	levels []paraHeadSpec
}

type bulletSpec struct {
	char        string
	checkedChar string
	useImage    bool
	head        paraHeadSpec
}

// styleRegistry collects the custom charPr, paraPr, borderFill, font,
// numbering and bullet entries a section needs. Hancom resolves an IDRef by
// the position of the entry in its list, so every list must stay numbered
// 0..n-1 (1..n for borderFills, numberings and bullets) without gaps: custom
// IDs continue right after the last ID of the base header.
type styleRegistry struct {
	charBase, paraBase, bfBase, fontBase, numberingBase, bulletBase, tabBase int

	charStyles   []charSpec
	charIndex    map[charSpec]int
	paraSpecs    []paraSpec
	paraIndex    map[paraSpec]int
	borderFills  []customBorderFillKey
	bfIndex      map[customBorderFillKey]int
	fonts        []string
	fontIndex    map[string]int
	numberings   []numberingSpec
	numberingIDs map[int]int
	bullets      []bulletSpec
	bulletIndex  map[rune]int
	bulletIDs    map[int]int
	tabs         []docir.TabDef
	tabIDs       map[int]int
	hwpLayout    hwpLayoutStyles
}

// newStyleRegistry returns a registry for the embedded golden header.
func newStyleRegistry() *styleRegistry { return newStyleRegistryFor(headerXML) }

// newStyleRegistryFor returns a registry whose custom IDs continue after the
// entries of header once the role styles are injected into it.
func newStyleRegistryFor(header []byte) *styleRegistry {
	s := string(header)
	return &styleRegistry{
		charBase:      max(maxElemID(s, "<hh:charPr "), charCode) + 1,
		paraBase:      max(maxElemID(s, "<hh:paraPr "), paraCode) + 1,
		bfBase:        max(maxElemID(s, "<hh:borderFill "), borderFillCode) + 1,
		fontBase:      max(maxElemID(s, "<hh:font "), fontCode) + 1,
		numberingBase: max(maxElemID(s, "<hh:numbering "), 0) + 1,
		bulletBase:    max(maxElemID(s, "<hh:bullet "), 0) + 1,
		tabBase:       max(maxElemID(s, "<hh:tabPr "), 0) + 1,
		charIndex:     make(map[charSpec]int),
		paraIndex:     make(map[paraSpec]int),
		bfIndex:       make(map[customBorderFillKey]int),
		fontIndex:     make(map[string]int),
		numberingIDs:  make(map[int]int),
		bulletIndex:   make(map[rune]int),
		bulletIDs:     make(map[int]int),
		tabIDs:        make(map[int]int),
	}
}

// maxElemID returns the largest id="N" of the elements starting with open in
// s, or -1 when there is none.
func maxElemID(s, open string) int {
	best := -1
	for {
		i := strings.Index(s, open)
		if i < 0 {
			return best
		}
		s = s[i+len(open):]
		end := strings.IndexByte(s, '>')
		if end < 0 {
			return best
		}
		tag := s[:end]
		if j := strings.Index(tag, `id="`); j >= 0 {
			v := tag[j+4:]
			if k := strings.IndexByte(v, '"'); k >= 0 {
				if n, err := strconv.Atoi(v[:k]); err == nil && n > best {
					best = n
				}
			}
		}
	}
}

func (r *styleRegistry) registerFont(name string) int {
	name = strings.TrimSpace(name)
	if name == "" || name == "함초롬바탕" {
		return 0
	}
	if id, ok := r.fontIndex[name]; ok {
		return id
	}
	id := r.fontBase + len(r.fonts)
	r.fonts = append(r.fonts, name)
	r.fontIndex[name] = id
	return id
}

func (r *styleRegistry) registerBorderFillSpec(k customBorderFillKey) int {
	if id, ok := r.bfIndex[k]; ok {
		return id
	}
	id := r.bfBase + len(r.borderFills)
	r.borderFills = append(r.borderFills, k)
	r.bfIndex[k] = id
	return id
}

// registerBorderFill returns borderFillIDRef: 1 for no border, 2 for the
// default solid border, and a custom ID for a cell with a background.
func (r *styleRegistry) registerBorderFill(border, bgColor string) int {
	b := strings.ToLower(strings.TrimSpace(border))
	bg := strings.ToUpper(strings.TrimSpace(bgColor))
	if bg == "" {
		if b == "none" {
			return 1
		}
		return 2
	}
	side := borderSideSpec{typ: "SOLID", width: "0.12 mm", color: "#000000"}
	if b == "none" {
		side.typ = "NONE"
	}
	return r.registerBorderFillSpec(customBorderFillKey{sides: [4]borderSideSpec{side, side, side, side}, bgColor: bg})
}

// registerCellBorderFill returns borderFillIDRef for c, using per-side Borders
// when present and falling back to registerBorderFill otherwise.
func (r *styleRegistry) registerCellBorderFill(c docir.Cell) int {
	if c.Borders == nil {
		return r.registerBorderFill(c.Border, c.BgColor)
	}
	bg := strings.ToUpper(strings.TrimSpace(c.BgColor))
	sideOf := func(s docir.BorderSide) borderSideSpec {
		typ := strings.ToUpper(strings.TrimSpace(s.Style))
		if typ == "" {
			typ = "NONE"
		}
		w := strings.TrimSpace(s.Width)
		if w == "" {
			if typ == "NONE" {
				w = "0.1 mm"
			} else {
				w = "0.12 mm"
			}
		}
		col := strings.ToUpper(strings.TrimSpace(s.Color))
		if col == "" {
			col = "#000000"
		}
		return borderSideSpec{typ: typ, width: w, color: col}
	}
	return r.registerBorderFillSpec(customBorderFillKey{
		sides: [4]borderSideSpec{
			sideOf(c.Borders.Left),
			sideOf(c.Borders.Right),
			sideOf(c.Borders.Top),
			sideOf(c.Borders.Bottom),
		},
		bgColor: bg,
	})
}

// registerChar returns charPrIDRef: 0 for nil or the default style.
func (r *styleRegistry) registerChar(cs *docir.CharStyle) int {
	if cs == nil {
		return 0
	}
	c := *cs
	if c.Ratio == 100 {
		c.Ratio = 0
	}
	if c == (docir.CharStyle{}) {
		return 0
	}
	spec := defaultCharSpec(c)
	id := r.registerFont(c.Font)
	ratio := c.Ratio
	if ratio <= 0 {
		ratio = 100
	}
	for i := range spec.font {
		spec.font[i] = id
		spec.ratio[i] = ratio
		spec.spacing[i] = c.Spacing
	}
	return r.registerCharSpec(spec)
}

func defaultCharSpec(style docir.CharStyle) charSpec {
	spec := charSpec{style: style}
	// Font IDs and ratios in the spec already represent the face names and scaling.
	spec.style.Font = ""
	spec.style.Ratio = 0
	for i := range spec.ratio {
		spec.ratio[i], spec.size[i] = 100, 100
	}
	return spec
}

func (r *styleRegistry) registerCharSpec(spec charSpec) int {
	if id, ok := r.charIndex[spec]; ok {
		return id
	}
	id := r.charBase + len(r.charStyles)
	r.charStyles = append(r.charStyles, spec)
	r.charIndex[spec] = id
	return id
}

// registerPara returns paraPrIDRef: 0 for nil or the default style.
func (r *styleRegistry) registerPara(ps *docir.ParaStyle) int {
	if ps == nil || *ps == (docir.ParaStyle{}) {
		return 0
	}
	align := "JUSTIFY"
	switch strings.ToLower(ps.Align) {
	case "left":
		align = "LEFT"
	case "center":
		align = "CENTER"
	case "right":
		align = "RIGHT"
	case "distribute":
		align = "DISTRIBUTE"
	}
	lineType := "PERCENT"
	lineValue := ps.LineSpacing
	switch strings.ToLower(strings.TrimSpace(ps.LineSpacingType)) {
	case "", "percent":
		if lineValue <= 0 {
			lineValue = 160
		}
	case "fixed":
		lineType = "FIXED"
		lineValue = ps.LineSpacing * 2
	case "between", "between_lines":
		lineType = "BETWEEN_LINES"
		lineValue = ps.LineSpacing * 2
	case "at_least":
		lineType = "AT_LEAST"
		lineValue = ps.LineSpacing * 2
	default:
		if lineValue <= 0 {
			lineValue = 160
		}
	}
	var heading string
	var headID, level int
	switch strings.ToLower(ps.HeadType) {
	case "outline":
		heading = "OUTLINE"
		headID = r.numberingID(ps.HeadID)
		level = ps.HeadLevel
	case "number":
		heading = "NUMBER"
		headID = r.numberingID(ps.HeadID)
		level = ps.HeadLevel
	case "bullet":
		heading = "BULLET"
		headID = r.bulletID(ps.HeadID)
		level = ps.HeadLevel
	}
	tabID := r.tabID(ps.TabID)
	var breakLatin, breakHangul string
	switch strings.ToLower(strings.TrimSpace(ps.BreakLatin)) {
	case "break_word":
		breakLatin = "BREAK_WORD"
	case "hyphenation":
		breakLatin = "HYPHENATION"
	}
	if strings.EqualFold(strings.TrimSpace(ps.BreakNonLatin), "break_word") {
		breakHangul = "BREAK_WORD"
	}
	if align == "JUSTIFY" && lineType == "PERCENT" && lineValue == 160 &&
		ps.MarginLeft == 0 && ps.MarginRight == 0 && ps.Indent == 0 && ps.SpaceBefore == 0 && ps.SpaceAfter == 0 &&
		ps.Condense == 0 && heading == "" && tabID == 0 &&
		breakLatin == "" && breakHangul == "" &&
		!ps.KeepWithNext && !ps.KeepLines && !ps.PageBreakBefore && !ps.WidowOrphan {
		return 0
	}
	return r.registerParaSpec(paraSpec{
		align:        align,
		lineType:     lineType,
		lineValue:    lineValue,
		left:         ps.MarginLeft * 2,
		right:        ps.MarginRight * 2,
		indent:       ps.Indent * 2,
		prev:         ps.SpaceBefore * 2,
		next:         ps.SpaceAfter * 2,
		heading:      heading,
		breakLatin:   breakLatin,
		breakHangul:  breakHangul,
		headID:       headID,
		level:        level,
		tabID:        tabID,
		condense:     ps.Condense,
		widowOrphan:  ps.WidowOrphan,
		keepWithNext: ps.KeepWithNext,
		keepLines:    ps.KeepLines,
		pageBreak:    ps.PageBreakBefore,
	})
}

func (r *styleRegistry) registerTabs(defs []docir.TabDef) {
	for i, td := range defs {
		id := r.tabBase + len(r.tabs)
		r.tabs = append(r.tabs, td)
		srcID := td.ID
		if srcID <= 0 {
			srcID = i + 1
		}
		r.tabIDs[srcID] = id
	}
}

func (r *styleRegistry) tabID(id int) int {
	if id <= 0 {
		return 0
	}
	if mapped, ok := r.tabIDs[id]; ok {
		return mapped
	}
	return 0
}

// registerParaSpec returns the paraPrIDRef of spec.
func (r *styleRegistry) registerParaSpec(spec paraSpec) int {
	if id, ok := r.paraIndex[spec]; ok {
		return id
	}
	id := r.paraBase + len(r.paraSpecs)
	r.paraSpecs = append(r.paraSpecs, spec)
	r.paraIndex[spec] = id
	return id
}

func defaultBulletParaHeadSpec() paraHeadSpec {
	return paraHeadSpec{
		level:          0,
		start:          0,
		align:          "LEFT",
		autoIndent:     true,
		textOffsetType: "PERCENT",
		textOffset:     50,
		numFormat:      "DIGIT",
		charPrID:       0xffffffff,
	}
}

func (r *styleRegistry) buildParaHeadSpec(lvl docir.NumberingLevel) paraHeadSpec {
	align := strings.ToUpper(strings.TrimSpace(lvl.Align))
	if align == "" {
		align = "LEFT"
	}
	offsetType := strings.ToUpper(strings.TrimSpace(lvl.TextOffsetType))
	if offsetType == "" {
		offsetType = "PERCENT"
	}
	numFmt := strings.ToUpper(strings.TrimSpace(lvl.NumFormat))
	if numFmt == "" {
		numFmt = "DIGIT"
	}
	charPrID := uint32(0xffffffff)
	if lvl.CharStyle != nil {
		if cid := r.registerChar(lvl.CharStyle); cid != 0 {
			charPrID = uint32(cid)
		}
	}
	return paraHeadSpec{
		level:          lvl.Level,
		start:          lvl.Start,
		align:          align,
		useInstWidth:   lvl.UseInstWidth,
		autoIndent:     lvl.AutoIndent,
		widthAdjust:    lvl.WidthAdjust,
		textOffsetType: offsetType,
		textOffset:     lvl.TextOffset,
		numFormat:      numFmt,
		format:         lvl.Format,
		charPrID:       charPrID,
		checkable:      lvl.Checkable,
	}
}

func (r *styleRegistry) registerNumberings(defs []docir.NumberingDef) {
	for i, n := range defs {
		id := r.numberingBase + len(r.numberings)
		levels := make([]paraHeadSpec, len(n.Levels))
		for li, lvl := range n.Levels {
			levels[li] = r.buildParaHeadSpec(lvl)
		}
		r.numberings = append(r.numberings, numberingSpec{
			start:  n.Start,
			levels: levels,
		})
		srcID := n.ID
		if srcID <= 0 {
			srcID = i + 1
		}
		r.numberingIDs[srcID] = id
	}
}

func (r *styleRegistry) registerBullets(defs []docir.BulletDef) {
	for i, b := range defs {
		id := r.bulletBase + len(r.bullets)
		head := defaultBulletParaHeadSpec()
		if b.Head != nil {
			head = r.buildParaHeadSpec(*b.Head)
		}
		r.bullets = append(r.bullets, bulletSpec{
			char:        b.Char,
			checkedChar: b.CheckedChar,
			useImage:    b.UseImage,
			head:        head,
		})
		srcID := b.ID
		if srcID <= 0 {
			srcID = i + 1
		}
		r.bulletIDs[srcID] = id
	}
}

func (r *styleRegistry) numberingID(id int) int {
	if id <= 0 {
		return 0
	}
	if mapped, ok := r.numberingIDs[id]; ok {
		return mapped
	}
	return 0
}

func (r *styleRegistry) bulletID(id int) int {
	if id <= 0 {
		return 0
	}
	if mapped, ok := r.bulletIDs[id]; ok {
		return mapped
	}
	return 0
}

// registerBullet returns the 1-based hh:bullet ID of the bullet character ch.
func (r *styleRegistry) registerBullet(ch rune) int {
	if id, ok := r.bulletIndex[ch]; ok {
		return id
	}
	id := r.bulletBase + len(r.bullets)
	r.bullets = append(r.bullets, bulletSpec{
		char: string(ch),
		head: defaultBulletParaHeadSpec(),
	})
	r.bulletIndex[ch] = id
	return id
}

// injectHeaderStyles appends the role styles and the registered custom
// entries into the header without disturbing its existing definitions, then
// sets every list's itemCnt to match.
func injectHeaderStyles(base []byte, reg *styleRegistry) []byte {
	s := injectRoleStyles(string(base))
	if len(reg.fonts) > 0 {
		var fExtra strings.Builder
		for i, fn := range reg.fonts {
			fmt.Fprintf(&fExtra, `<hh:font id="%d" face="%s" type="TTF" isEmbedded="0"/>`, reg.fontBase+i, docir.EscapeXML(fn))
		}
		s = strings.ReplaceAll(s, `</hh:fontface>`, fExtra.String()+`</hh:fontface>`)
	}
	if len(reg.borderFills) > 0 {
		var extra strings.Builder
		for i, bf := range reg.borderFills {
			fillXML := ""
			if bf.hatchStyle != "" {
				bg := bf.bgColor
				if bg == "" {
					bg = "none"
				}
				fillXML = fmt.Sprintf(`<hc:fillBrush><hc:winBrush faceColor="%s" hatchColor="%s" hatchStyle="%s" alpha="0"/></hc:fillBrush>`, bg, bf.hatchColor, bf.hatchStyle)
			} else if bf.bgColor != "" {
				fillXML = fmt.Sprintf(`<hc:fillBrush><hc:winBrush faceColor="%s" hatchColor="#000000" alpha="0"/></hc:fillBrush>`, bf.bgColor)
			}
			fmt.Fprintf(&extra, `<hh:borderFill id="%d" threeD="0" shadow="0" centerLine="NONE" breakCellSeparateLine="0"><hh:slash type="NONE" Crooked="0" isCounter="0"/><hh:backSlash type="NONE" Crooked="0" isCounter="0"/><hh:leftBorder type="%s" width="%s" color="%s"/><hh:rightBorder type="%s" width="%s" color="%s"/><hh:topBorder type="%s" width="%s" color="%s"/><hh:bottomBorder type="%s" width="%s" color="%s"/>%s</hh:borderFill>`,
				reg.bfBase+i,
				bf.sides[0].typ, bf.sides[0].width, bf.sides[0].color,
				bf.sides[1].typ, bf.sides[1].width, bf.sides[1].color,
				bf.sides[2].typ, bf.sides[2].width, bf.sides[2].color,
				bf.sides[3].typ, bf.sides[3].width, bf.sides[3].color,
				fillXML)
		}
		s = strings.Replace(s, "</hh:borderFills>", extra.String()+"</hh:borderFills>", 1)
	}
	if len(reg.charStyles) > 0 {
		var extra strings.Builder
		for i, spec := range reg.charStyles {
			cs := spec.style
			height := 1000
			if cs.SizePt > 0 {
				height = int(cs.SizePt*100 + 0.5)
			}
			color := "#000000"
			if cs.Color != "" {
				color = cs.Color
			}
			shade := "none"
			if cs.Shade != "" {
				shade = cs.Shade
			}
			fmt.Fprintf(&extra, `<hh:charPr id="%d" height="%d" textColor="%s" shadeColor="%s" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="1">`, reg.charBase+i, height, color, shade)
			writeScriptValues(&extra, "fontRef", spec.font)
			writeScriptValues(&extra, "ratio", spec.ratio)
			writeScriptValues(&extra, "spacing", spec.spacing)
			writeScriptValues(&extra, "relSz", spec.size)
			writeScriptValues(&extra, "offset", spec.offset)
			if cs.Italic {
				extra.WriteString(`<hh:italic/>`)
			}
			if cs.Bold {
				extra.WriteString(`<hh:bold/>`)
			}
			if cs.Underline {
				fmt.Fprintf(&extra, `<hh:underline type="BOTTOM" shape="SOLID" color="%s"/>`, color)
			} else {
				extra.WriteString(`<hh:underline type="NONE" shape="SOLID" color="#000000"/>`)
			}
			extra.WriteString(`<hh:strikeout shape="NONE" color="#000000"/><hh:outline type="NONE"/><hh:shadow type="NONE" color="#C0C0C0" offsetX="10" offsetY="10"/></hh:charPr>`)
		}
		s = strings.Replace(s, "</hh:charProperties>", extra.String()+"</hh:charProperties>", 1)
	}
	if len(reg.tabs) > 0 {
		var extra strings.Builder
		for i, td := range reg.tabs {
			writeDocIRTabPr(&extra, reg.tabBase+i, td)
		}
		s = strings.Replace(s, "</hh:tabProperties>", extra.String()+"</hh:tabProperties>", 1)
	}
	if len(reg.numberings) > 0 {
		var extra strings.Builder
		for i, n := range reg.numberings {
			fmt.Fprintf(&extra, `<hh:numbering id="%d" start="%d">`, reg.numberingBase+i, n.start)
			for _, lvl := range n.levels {
				writeParaHeadXML(&extra, lvl, true)
			}
			extra.WriteString(`</hh:numbering>`)
		}
		if strings.Contains(s, "</hh:numberings>") {
			s = strings.Replace(s, "</hh:numberings>", extra.String()+"</hh:numberings>", 1)
		} else {
			s = strings.Replace(s, "</hh:tabProperties>", `</hh:tabProperties><hh:numberings itemCnt="0">`+extra.String()+"</hh:numberings>", 1)
		}
	}
	if len(reg.bullets) > 0 {
		var extra strings.Builder
		for i, b := range reg.bullets {
			fmt.Fprintf(&extra, `<hh:bullet id="%d" char="%s"`, reg.bulletBase+i, docir.EscapeXML(b.char))
			if b.checkedChar != "" {
				fmt.Fprintf(&extra, ` checkedChar="%s"`, docir.EscapeXML(b.checkedChar))
			}
			fmt.Fprintf(&extra, ` useImage="%d">`, xmlBit(b.useImage))
			writeParaHeadXML(&extra, b.head, b.head.start != 0)
			extra.WriteString(`</hh:bullet>`)
		}
		if strings.Contains(s, "</hh:bullets>") {
			s = strings.Replace(s, "</hh:bullets>", extra.String()+"</hh:bullets>", 1)
		} else {
			s = strings.Replace(s, "<hh:paraProperties ", `<hh:bullets itemCnt="0">`+extra.String()+"</hh:bullets><hh:paraProperties ", 1)
		}
	}
	if len(reg.paraSpecs) > 0 {
		var extra strings.Builder
		for i, ps := range reg.paraSpecs {
			writeParaSpecXML(&extra, reg.paraBase+i, ps)
		}
		s = strings.Replace(s, "</hh:paraProperties>", extra.String()+"</hh:paraProperties>", 1)
	}
	s = reg.hwpLayout.inject(s)
	return []byte(fixItemCounts(s))
}

func writeDocIRTabPr(b *strings.Builder, id int, td docir.TabDef) {
	if len(td.Stops) == 0 {
		fmt.Fprintf(b, `<hh:tabPr id="%d" autoTabLeft="%d" autoTabRight="%d"/>`, id, xmlBit(td.AutoLeft), xmlBit(td.AutoRight))
		return
	}
	fmt.Fprintf(b, `<hh:tabPr id="%d" autoTabLeft="%d" autoTabRight="%d">`, id, xmlBit(td.AutoLeft), xmlBit(td.AutoRight))
	for _, stop := range td.Stops {
		typ := strings.ToUpper(strings.TrimSpace(stop.Type))
		if typ == "" {
			typ = "LEFT"
		}
		leader := strings.ToUpper(strings.TrimSpace(stop.Leader))
		if leader == "" {
			leader = "NONE"
		}
		b.WriteString(`<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">`)
		fmt.Fprintf(b, `<hh:tabItem pos="%d" type="%s" leader="%s" unit="HWPUNIT"/>`, stop.Pos, typ, leader)
		b.WriteString(`</hp:case><hp:default>`)
		fmt.Fprintf(b, `<hh:tabItem pos="%d" type="%s" leader="%s"/>`, stop.Pos*2, typ, leader)
		b.WriteString(`</hp:default></hp:switch>`)
	}
	b.WriteString(`</hh:tabPr>`)
}

func writeParaHeadXML(b *strings.Builder, h paraHeadSpec, withStart bool) {
	b.WriteString(`<hh:paraHead`)
	if withStart {
		fmt.Fprintf(b, ` start="%d"`, h.start)
	}
	fmt.Fprintf(b, ` level="%d" align="%s" useInstWidth="%d" autoIndent="%d" widthAdjust="%d" textOffsetType="%s" textOffset="%d" numFormat="%s" charPrIDRef="%d" checkable="%d"`,
		h.level, h.align, xmlBit(h.useInstWidth), xmlBit(h.autoIndent), h.widthAdjust,
		h.textOffsetType, h.textOffset, h.numFormat, h.charPrID, xmlBit(h.checkable))
	if h.format == "" {
		b.WriteString(`/>`)
	} else {
		fmt.Fprintf(b, `>%s</hh:paraHead>`, docir.EscapeXML(h.format))
	}
}

func writeScriptValues(b *strings.Builder, tag string, values [scriptCount]int) {
	fmt.Fprintf(b, `<hh:%s hangul="%d" latin="%d" hanja="%d" japanese="%d" other="%d" symbol="%d" user="%d"/>`,
		tag, values[0], values[1], values[2], values[3], values[4], values[5], values[6])
}

// writeParaSpecXML writes one custom paraPr. Like Hancom, it writes the
// margins in explicit units for HwpUnitChar readers and as stored values
// for legacy readers.
func writeParaSpecXML(b *strings.Builder, id int, ps paraSpec) {
	heading := `<hh:heading type="NONE" idRef="0" level="0"/>`
	if ps.heading != "" {
		source := fmt.Sprintf(`<hh:heading type="%s" idRef="%d" level="%d"/>`, ps.heading, ps.headID, ps.level)
		if ps.level >= 7 {
			source = `<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/paragraph">` + source + `</hp:case><hp:default>` + heading + `</hp:default></hp:switch>`
		}
		heading = source
	}
	if ps.breakLatin == "" {
		ps.breakLatin = "KEEP_WORD"
	}
	if ps.breakHangul == "" {
		ps.breakHangul = "KEEP_WORD"
	}
	if ps.lineWrap == "" {
		ps.lineWrap = "BREAK"
	}
	fmt.Fprintf(b, `<hh:paraPr id="%d" tabPrIDRef="%d" condense="%d" fontLineHeight="0" snapToGrid="1" suppressLineNumbers="0" checked="0"><hh:align horizontal="%s" vertical="BASELINE"/>%s<hh:breakSetting breakLatinWord="%s" breakNonLatinWord="%s" widowOrphan="%d" keepWithNext="%d" keepLines="%d" pageBreakBefore="%d" lineWrap="%s"/><hh:autoSpacing eAsianEng="0" eAsianNum="0"/>`,
		id, ps.tabID, ps.condense, ps.align, heading, ps.breakLatin, ps.breakHangul, xmlBit(ps.widowOrphan), xmlBit(ps.keepWithNext), xmlBit(ps.keepLines), xmlBit(ps.pageBreak), ps.lineWrap)
	if ps.left == 0 && ps.right == 0 && ps.indent == 0 && ps.prev == 0 && ps.next == 0 && ps.lineType == "PERCENT" {
		writeParaSpecMargin(b, ps, false)
	} else {
		b.WriteString(`<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">`)
		writeParaSpecMargin(b, ps, true)
		b.WriteString(`</hp:case><hp:default>`)
		writeParaSpecMargin(b, ps, false)
		b.WriteString(`</hp:default></hp:switch>`)
	}
	b.WriteString(`<hh:border borderFillIDRef="1" offsetLeft="0" offsetRight="0" offsetTop="0" offsetBottom="0" connect="0" ignoreMargin="0"/></hh:paraPr>`)
}

func writeParaSpecMargin(b *strings.Builder, ps paraSpec, explicitUnits bool) {
	b.WriteString(`<hh:margin>`)
	for _, field := range [...]struct {
		name  string
		value int
	}{{"intent", ps.indent}, {"left", ps.left}, {"right", ps.right}, {"prev", ps.prev}, {"next", ps.next}} {
		value, unit := field.value, "HWPUNIT"
		if explicitUnits {
			// The low bit marks character-relative spacing in HWP.
			if value&1 != 0 {
				unit = "CHAR"
			}
			value >>= 1
		}
		fmt.Fprintf(b, `<hc:%s value="%d" unit="%s"/>`, field.name, value, unit)
	}
	lv := ps.lineValue
	if explicitUnits && ps.lineType != "PERCENT" {
		lv /= 2
	}
	fmt.Fprintf(b, `</hh:margin><hh:lineSpacing type="%s" value="%d" unit="HWPUNIT"/>`, ps.lineType, lv)
}

// parseHeaderStyles extracts the custom charPr and paraPr entries (IDs after
// the role styles) from Contents/header.xml for lossless round-trip decoding.
func parseHeaderStyles(data []byte) (map[string]*docir.CharStyle, map[string]*docir.ParaStyle) {
	chars := make(map[string]*docir.CharStyle)
	paras := make(map[string]*docir.ParaStyle)
	dec := xml.NewDecoder(bytes.NewReader(data))

	var curCharID string
	var curChar *docir.CharStyle
	var curParaID string
	var curPara *docir.ParaStyle

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "charPr":
				idStr := xmlAttr(t, "id")
				if id, err := strconv.Atoi(idStr); err == nil && id > charCode {
					cs := &docir.CharStyle{}
					if h, err := strconv.Atoi(xmlAttr(t, "height")); err == nil && h > 0 {
						cs.SizePt = float64(h) / 100.0
					}
					if c := xmlAttr(t, "textColor"); c != "" && !strings.EqualFold(c, "#000000") {
						cs.Color = strings.ToUpper(c)
					} else if c != "" {
						cs.Color = "#000000"
					}
					curCharID = idStr
					curChar = cs
				}
			case "bold":
				if curChar != nil {
					curChar.Bold = true
				}
			case "italic":
				if curChar != nil {
					curChar.Italic = true
				}
			case "underline":
				if curChar != nil && !strings.EqualFold(xmlAttr(t, "type"), "NONE") {
					curChar.Underline = true
				}
			case "paraPr":
				idStr := xmlAttr(t, "id")
				if id, err := strconv.Atoi(idStr); err == nil && id > paraCode {
					curParaID = idStr
					curPara = &docir.ParaStyle{}
				}
			case "align":
				if curPara != nil {
					curPara.Align = strings.ToLower(xmlAttr(t, "horizontal"))
				}
			case "lineSpacing":
				if curPara != nil {
					if v, err := strconv.Atoi(xmlAttr(t, "value")); err == nil && v > 0 {
						curPara.LineSpacing = v
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "charPr" && curChar != nil {
				chars[curCharID] = curChar
				curChar = nil
				curCharID = ""
			} else if t.Name.Local == "paraPr" && curPara != nil {
				paras[curParaID] = curPara
				curPara = nil
				curParaID = ""
			}
		}
	}
	return chars, paras
}

func xmlAttr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}
