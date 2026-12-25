package hwpx

import (
	"fmt"
	"strings"

	"narak/internal/docir"
	"narak/internal/hwp"
)

// Store the destination IDs in source order. An invalid source record keeps
// its position in the mapping and resolves to 0 (the template default).
type hwpLayoutStyles struct {
	tabs, numberings, styles       []int
	tabXML, numberingXML, styleXML string
}

func hwpRef(ids []int, id int) int {
	if id < 0 || id >= len(ids) {
		return 0
	}
	return ids[id]
}

func hwpCharPrID(styles hwp.DocStyles, id uint32, reg *styleRegistry) int {
	basic := styles.ToCharStyle(id)
	if basic == nil {
		return 0
	}
	source := styles.CharShapes[id]
	if !source.HasLanguageMetrics {
		return reg.registerChar(basic)
	}
	spec := defaultCharSpec(*basic)
	for i, faceID := range source.FaceIDs {
		spec.font[i] = reg.registerFont(styles.FaceName(i, faceID))
		spec.ratio[i] = int(source.Ratio[i])
		spec.spacing[i] = int(source.Spacing[i])
		spec.size[i] = int(source.RelSize[i])
		spec.offset[i] = int(source.Offset[i])
	}
	return reg.registerCharSpec(spec)
}

func (reg *styleRegistry) registerHWPLayout(styles hwp.DocStyles) {
	layout := &reg.hwpLayout
	var out strings.Builder
	tabID := maxElemID(string(headerXML), "<hh:tabPr ") + 1
	for _, tab := range styles.Tabs {
		if len(tab.Stops) == 0 && !tab.AutoLeft && !tab.AutoRight {
			layout.tabs = append(layout.tabs, 0)
			continue
		}
		layout.tabs = append(layout.tabs, tabID)
		writeHWPTabPr(&out, tabID, tab)
		tabID++
	}
	layout.tabXML = out.String()
	out.Reset()

	layout.numberings = make([]int, len(styles.Numberings)+1)
	numberingID := 1
	for i, n := range styles.Numberings {
		if len(n.Levels) == 0 {
			continue
		}
		layout.numberings[i+1] = numberingID
		writeHWPNumbering(&out, numberingID, n, styles, reg)
		numberingID++
	}
	layout.numberingXML = out.String()
	out.Reset()

	styleID := max(maxElemID(string(headerXML), "<hh:style "), styleCode) + 1
	layout.styles = make([]int, len(styles.Styles))
	for i, style := range styles.Styles {
		if style.Valid {
			layout.styles[i] = styleID
			styleID++
		}
	}
	for i, style := range styles.Styles {
		id := layout.styles[i]
		if id == 0 {
			continue
		}
		typ := "PARA"
		if style.IsChar {
			typ = "CHAR"
		}
		fmt.Fprintf(&out, `<hh:style id="%d" type="%s" name="%s" engName="%s" paraPrIDRef="%d" charPrIDRef="%d" nextStyleIDRef="%d" langID="%d" lockForm="0"/>`,
			id, typ, docir.EscapeXML(style.Name), docir.EscapeXML(style.EnglishName),
			hwpParaPrID(styles, style.ParaShapeID, reg), hwpCharPrID(styles, uint32(style.CharShapeID), reg),
			hwpRef(layout.styles, int(style.NextStyleID)), style.LanguageID)
	}
	layout.styleXML = out.String()
}

func (s hwpLayoutStyles) inject(header string) string {
	header = strings.Replace(header, "</hh:tabProperties>", s.tabXML+"</hh:tabProperties>", 1)
	if s.numberingXML != "" {
		header = strings.Replace(header, "</hh:tabProperties>",
			`</hh:tabProperties><hh:numberings itemCnt="0">`+s.numberingXML+"</hh:numberings>", 1)
	}
	return strings.Replace(header, "</hh:styles>", s.styleXML+"</hh:styles>", 1)
}

func writeHWPTabPr(b *strings.Builder, id int, tab hwp.TabDef) {
	fmt.Fprintf(b, `<hh:tabPr id="%d" autoTabLeft="%d" autoTabRight="%d">`, id, xmlBit(tab.AutoLeft), xmlBit(tab.AutoRight))
	types := [...]string{"LEFT", "RIGHT", "CENTER", "DECIMAL", "VERTBAR"}
	leaders := [...]string{"NONE", "SOLID", "DASH", "DOT", "DASH_DOT", "DASH_DOT_DOT", "LONG_DASH", "CIRCLE", "DOUBLE_SLIM", "SLIM_THICK", "THICK_SLIM", "SLIM_THICK_SLIM"}
	for _, stop := range tab.Stops {
		typ, leader := "LEFT", "NONE"
		if int(stop.Type) < len(types) {
			typ = types[stop.Type]
		}
		if int(stop.Leader) < len(leaders) {
			leader = leaders[stop.Leader]
		}
		b.WriteString(`<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">`)
		fmt.Fprintf(b, `<hh:tabItem pos="%d" type="%s" leader="%s" unit="HWPUNIT"/>`, stop.Position/2, typ, leader)
		b.WriteString(`</hp:case><hp:default>`)
		fmt.Fprintf(b, `<hh:tabItem pos="%d" type="%s" leader="%s"/>`, stop.Position, typ, leader)
		b.WriteString(`</hp:default></hp:switch>`)
	}
	b.WriteString("</hh:tabPr>")
}

func writeHWPNumbering(b *strings.Builder, id int, n hwp.Numbering, styles hwp.DocStyles, reg *styleRegistry) {
	formats := [...]string{
		"DIGIT", "CIRCLED_DIGIT", "ROMAN_CAPITAL", "ROMAN_SMALL", "LATIN_CAPITAL", "LATIN_SMALL",
		"CIRCLED_LATIN_CAPITAL", "CIRCLED_LATIN_SMALL", "HANGUL_SYLLABLE", "CIRCLED_HANGUL_SYLLABLE",
		"HANGUL_JAMO", "CIRCLED_HANGUL_JAMO", "HANGUL_PHONETIC", "IDEOGRAPH", "CIRCLED_IDEOGRAPH",
		"DECAGON_CIRCLE", "DECAGON_CIRCLE_HANJA",
	}
	aligns := [...]string{"LEFT", "CENTER", "RIGHT", "LEFT"}
	fmt.Fprintf(b, `<hh:numbering id="%d" start="%d">`, id, n.Start)
	for i, head := range n.Levels {
		format, unit := "DIGIT", "PERCENT"
		if code := (head.Attr >> 5) & 31; code < uint32(len(formats)) {
			format = formats[code]
		}
		if head.Attr&16 != 0 {
			unit = "HWPUNIT"
		}
		charID := uint32(0xffffffff)
		if uint64(head.CharShapeID) < uint64(len(styles.CharShapes)) {
			charID = uint32(hwpCharPrID(styles, head.CharShapeID, reg))
		}
		fmt.Fprintf(b, `<hh:paraHead start="%d" level="%d" align="%s" useInstWidth="%d" autoIndent="%d" widthAdjust="%d" textOffsetType="%s" textOffset="%d" numFormat="%s" charPrIDRef="%d" checkable="0">%s</hh:paraHead>`,
			head.Start, i+1, aligns[head.Attr&3], (head.Attr>>2)&1, (head.Attr>>3)&1, head.WidthAdjust,
			unit, head.TextOffset, format, charID, docir.EscapeXML(head.Format))
	}
	b.WriteString("</hh:numbering>")
}

func xmlBit(value bool) int {
	if value {
		return 1
	}
	return 0
}
