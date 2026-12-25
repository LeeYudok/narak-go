package hwpx

import (
	"fmt"
	"strconv"
	"strings"

	"narak/internal/docir"
)

// Role styles map the paragraph roles of the IR (headings, list items,
// quotes, code blocks) onto named HWPX styles. Their IDs are fixed so that
// the writer output is deterministic and the reader can map them back. The
// golden template defines ID 0 of each kind, the role styles follow, and
// styleRegistry numbers custom entries right after them.

// Style IDs (hh:style).
const (
	styleBody     = 0
	styleHeading1 = 1 // styleHeading1 + n - 1 for heading level n (1..6)
	styleList     = 7
	styleQuote    = 8
	styleCode     = 9
)

// paraPr IDs.
const (
	paraBody     = 0
	paraHeading1 = 1
	paraHeading2 = 2
	paraHeading3 = 3 // heading levels 3..6
	paraList0    = 4 // paraList0 + level for list levels 0..MaxListLevel
	paraQuote    = 8
	paraCode     = 9
)

// charPr IDs.
const (
	charBody     = 0
	charHeading1 = 1
	charHeading2 = 2
	charHeading3 = 3
	charHeading4 = 4 // heading levels 4..6
	charQuote    = 5
	charCode     = 6
)

// Font IDs within each fontface, and the borderFill used as the code block
// background.
const (
	fontCode       = 1
	codeFontFace   = "굴림체"
	borderFillCode = 3
	codeFillColor  = "#F2F2F2"
	quoteTextColor = "#555555"
)

// roleIDs are the style, paraPr and charPr IDs one paragraph is written with.
type roleIDs struct {
	style, paraPr, charPr int
}

// paragraphRole returns the role IDs for p.
func paragraphRole(p *docir.Paragraph) roleIDs {
	switch p.Kind {
	case docir.ParaList:
		lvl := min(max(p.Level, 0), docir.MaxListLevel)
		return roleIDs{styleList, paraList0 + lvl, charBody}
	case docir.ParaQuote:
		return roleIDs{styleQuote, paraQuote, charQuote}
	case docir.ParaCode:
		return roleIDs{styleCode, paraCode, charCode}
	}
	switch {
	case p.Heading == 1:
		return roleIDs{styleHeading1, paraHeading1, charHeading1}
	case p.Heading == 2:
		return roleIDs{styleHeading1 + 1, paraHeading2, charHeading2}
	case p.Heading == 3:
		return roleIDs{styleHeading1 + 2, paraHeading3, charHeading3}
	case p.Heading >= 4 && p.Heading <= 6:
		return roleIDs{styleHeading1 + p.Heading - 1, paraHeading3, charHeading4}
	}
	return roleIDs{styleBody, paraBody, charBody}
}

// roleStyle is one named style in header.xml.
type roleStyle struct {
	id             int
	name, engName  string
	paraPr, charPr int
	next           int
}

// roleStyles lists the named styles in ID order.
var roleStyles = []roleStyle{
	{styleHeading1, "제목 1", "Heading 1", paraHeading1, charHeading1, styleBody},
	{styleHeading1 + 1, "제목 2", "Heading 2", paraHeading2, charHeading2, styleBody},
	{styleHeading1 + 2, "제목 3", "Heading 3", paraHeading3, charHeading3, styleBody},
	{styleHeading1 + 3, "제목 4", "Heading 4", paraHeading3, charHeading4, styleBody},
	{styleHeading1 + 4, "제목 5", "Heading 5", paraHeading3, charHeading4, styleBody},
	{styleHeading1 + 5, "제목 6", "Heading 6", paraHeading3, charHeading4, styleBody},
	{styleList, "목록", "List", paraList0, charBody, styleList},
	{styleQuote, "인용", "Quote", paraQuote, charQuote, styleQuote},
	{styleCode, "코드", "Code", paraCode, charCode, styleCode},
}

// roleOfStyleName maps a style name written by this package back to the
// paragraph role. ok is false for any other name, so styles of documents
// made elsewhere are read as body text.
func roleOfStyleName(name string) (heading int, kind docir.ParaKind, ok bool) {
	if rest, found := strings.CutPrefix(name, "제목 "); found {
		if n, err := strconv.Atoi(rest); err == nil && n >= 1 && n <= 6 {
			return n, docir.ParaBody, true
		}
		return 0, docir.ParaBody, false
	}
	switch name {
	case "목록":
		return 0, docir.ParaList, true
	case "인용":
		return 0, docir.ParaQuote, true
	case "코드":
		return 0, docir.ParaCode, true
	}
	return 0, docir.ParaBody, false
}

// roleChar is one role charPr: size in 1/100 pt, bold, colour and font ID.
type roleChar struct {
	id, height int
	bold       bool
	color      string
	font       int
}

var roleChars = []roleChar{
	{charHeading1, 1600, true, "#000000", 0},
	{charHeading2, 1400, true, "#000000", 0},
	{charHeading3, 1200, true, "#000000", 0},
	{charHeading4, 1100, true, "#000000", 0},
	{charQuote, 1000, false, quoteTextColor, 0},
	{charCode, 950, false, "#000000", fontCode},
}

// rolePara is one role paraPr. Margins are HWPUNIT (1000 = 10 pt); intent
// below zero is a hanging indent.
type rolePara struct {
	id           int
	align        string
	left, intent int
	prev, next   int
	lineSpacing  int
	keepWithNext bool
	borderFill   int
	offsetX      int // border offset left and right of the text
}

var roleParas = []rolePara{
	{paraHeading1, "LEFT", 0, 0, 1600, 800, 160, true, 1, 0},
	{paraHeading2, "LEFT", 0, 0, 1200, 600, 160, true, 1, 0},
	{paraHeading3, "LEFT", 0, 0, 800, 400, 160, true, 1, 0},
	{paraList0, "JUSTIFY", 2000, -1000, 0, 0, 160, false, 1, 0},
	{paraList0 + 1, "JUSTIFY", 4000, -1000, 0, 0, 160, false, 1, 0},
	{paraList0 + 2, "JUSTIFY", 6000, -1000, 0, 0, 160, false, 1, 0},
	{paraList0 + 3, "JUSTIFY", 8000, -1000, 0, 0, 160, false, 1, 0},
	{paraQuote, "JUSTIFY", 2000, 0, 200, 200, 160, false, 1, 0},
	// Hancom fills the border box over prev/next spacing too, so prev/next
	// pad the code background above and below the text and the box gets no
	// vertical offset; a vertical offset would run into the next paragraph.
	{paraCode, "LEFT", 1000, 0, 500, 500, 130, false, borderFillCode, 400},
}

// listLevelOfParaPr maps a list paraPr ID back to its nesting level.
func listLevelOfParaPr(id int) (int, bool) {
	if id >= paraList0 && id <= paraList0+docir.MaxListLevel {
		return id - paraList0, true
	}
	return 0, false
}

// injectRoleStyles adds the code font, the code background borderFill and
// the role charPr, paraPr and style entries to the golden header.
func injectRoleStyles(s string) string {
	font := fmt.Sprintf(`<hh:font id="%d" face="%s" type="TTF" isEmbedded="0"><hh:typeInfo familyType="FCAT_GOTHIC" weight="6" proportion="9" contrast="0" strokeVariation="1" armStyle="1" letterform="1" midline="1" xHeight="1"/></hh:font>`, fontCode, codeFontFace)
	s = strings.ReplaceAll(s, "</hh:fontface>", font+"</hh:fontface>")

	bf := fmt.Sprintf(`<hh:borderFill id="%d" threeD="0" shadow="0" centerLine="NONE" breakCellSeparateLine="0"><hh:slash type="NONE" Crooked="0" isCounter="0"/><hh:backSlash type="NONE" Crooked="0" isCounter="0"/><hh:leftBorder type="NONE" width="0.1 mm" color="#000000"/><hh:rightBorder type="NONE" width="0.1 mm" color="#000000"/><hh:topBorder type="NONE" width="0.1 mm" color="#000000"/><hh:bottomBorder type="NONE" width="0.1 mm" color="#000000"/><hh:diagonal type="SOLID" width="0.1 mm" color="#000000"/><hc:fillBrush><hc:winBrush faceColor="%s" hatchColor="#000000" alpha="0"/></hc:fillBrush></hh:borderFill>`, borderFillCode, codeFillColor)
	s = strings.Replace(s, "</hh:borderFills>", bf+"</hh:borderFills>", 1)

	var chars strings.Builder
	for _, c := range roleChars {
		fmt.Fprintf(&chars, `<hh:charPr id="%d" height="%d" textColor="%s" shadeColor="none" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="1">`, c.id, c.height, c.color)
		fmt.Fprintf(&chars, `<hh:fontRef hangul="%[1]d" latin="%[1]d" hanja="%[1]d" japanese="%[1]d" other="%[1]d" symbol="%[1]d" user="%[1]d"/>`, c.font)
		chars.WriteString(`<hh:ratio hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:spacing hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/><hh:relSz hangul="100" latin="100" hanja="100" japanese="100" other="100" symbol="100" user="100"/><hh:offset hangul="0" latin="0" hanja="0" japanese="0" other="0" symbol="0" user="0"/>`)
		if c.bold {
			chars.WriteString(`<hh:bold/>`)
		}
		chars.WriteString(`<hh:underline type="NONE" shape="SOLID" color="#000000"/><hh:strikeout shape="NONE" color="#000000"/><hh:outline type="NONE"/><hh:shadow type="NONE" color="#C0C0C0" offsetX="10" offsetY="10"/></hh:charPr>`)
	}
	s = strings.Replace(s, "</hh:charProperties>", chars.String()+"</hh:charProperties>", 1)

	var paras strings.Builder
	for _, p := range roleParas {
		keep := 0
		if p.keepWithNext {
			keep = 1
		}
		fmt.Fprintf(&paras, `<hh:paraPr id="%d" tabPrIDRef="0" condense="0" fontLineHeight="0" snapToGrid="1" suppressLineNumbers="0" checked="0"><hh:align horizontal="%s" vertical="BASELINE"/><hh:heading type="NONE" idRef="0" level="0"/><hh:breakSetting breakLatinWord="KEEP_WORD" breakNonLatinWord="KEEP_WORD" widowOrphan="0" keepWithNext="%d" keepLines="0" pageBreakBefore="0" lineWrap="BREAK"/><hh:autoSpacing eAsianEng="0" eAsianNum="0"/>`, p.id, p.align, keep)
		// Hancom writes margins twice: in HwpUnitChar units for readers that
		// know that namespace, and doubled for those that do not.
		paras.WriteString(`<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">`)
		writeParaMargin(&paras, p, 1)
		paras.WriteString(`</hp:case><hp:default>`)
		writeParaMargin(&paras, p, 2)
		paras.WriteString(`</hp:default></hp:switch>`)
		fmt.Fprintf(&paras, `<hh:border borderFillIDRef="%[1]d" offsetLeft="%[2]d" offsetRight="%[2]d" offsetTop="0" offsetBottom="0" connect="1" ignoreMargin="0"/></hh:paraPr>`, p.borderFill, p.offsetX)
	}
	s = strings.Replace(s, "</hh:paraProperties>", paras.String()+"</hh:paraProperties>", 1)

	var styles strings.Builder
	for _, st := range roleStyles {
		fmt.Fprintf(&styles, `<hh:style id="%d" type="PARA" name="%s" engName="%s" paraPrIDRef="%d" charPrIDRef="%d" nextStyleIDRef="%d" langID="1042" lockForm="0"/>`,
			st.id, st.name, st.engName, st.paraPr, st.charPr, st.next)
	}
	return strings.Replace(s, "</hh:styles>", styles.String()+"</hh:styles>", 1)
}

func writeParaMargin(b *strings.Builder, p rolePara, scale int) {
	fmt.Fprintf(b, `<hh:margin><hc:intent value="%d" unit="HWPUNIT"/><hc:left value="%d" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="%d" unit="HWPUNIT"/><hc:next value="%d" unit="HWPUNIT"/></hh:margin><hh:lineSpacing type="PERCENT" value="%d" unit="HWPUNIT"/>`,
		p.intent*scale, p.left*scale, p.prev*scale, p.next*scale, p.lineSpacing)
}

// fixItemCounts rewrites the itemCnt of each header list and the fontCnt of
// each fontface to the number of entries they hold, so lists grown by
// injection stay consistent.
func fixItemCounts(s string) string {
	for _, c := range []struct{ list, item string }{
		{"hh:borderFills", "<hh:borderFill "},
		{"hh:charProperties", "<hh:charPr "},
		{"hh:paraProperties", "<hh:paraPr "},
		{"hh:bullets", "<hh:bullet "},
		{"hh:tabProperties", "<hh:tabPr "},
		{"hh:numberings", "<hh:numbering "},
		{"hh:styles", "<hh:style "},
	} {
		s = setCountAttr(s, c.list, "itemCnt", c.item)
	}
	return setCountAttr(s, "hh:fontface", "fontCnt", "<hh:font ")
}

// setCountAttr finds every <list ...> element in s and sets its attr to the
// number of item start tags before the matching </list>.
func setCountAttr(s, list, attr, item string) string {
	open, end := "<"+list+" ", "</"+list+">"
	var out strings.Builder
	for {
		i := strings.Index(s, open)
		if i < 0 {
			out.WriteString(s)
			return out.String()
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			out.WriteString(s)
			return out.String()
		}
		elem := s[i : i+j+len(end)]
		tagEnd := strings.IndexByte(elem, '>')
		tag := elem[:tagEnd]
		n := strings.Count(elem[tagEnd:], item)
		key := " " + attr + `="`
		if k := strings.Index(tag, key); k >= 0 {
			v := k + len(key)
			q := strings.IndexByte(tag[v:], '"')
			if q >= 0 {
				tag = tag[:v] + strconv.Itoa(n) + tag[v+q:]
			}
		}
		out.WriteString(s[:i])
		out.WriteString(tag)
		out.WriteString(elem[tagEnd:])
		s = s[i+j+len(end):]
	}
}
