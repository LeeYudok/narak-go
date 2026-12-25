package hwpx

import (
	"fmt"
	"strings"

	"narak/internal/hwp"
)

func buildColPrXML(cd hwp.ColDef, id int) string {
	sameSz := 0
	if cd.SameSize || len(cd.Widths) == 0 {
		sameSz = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<hp:colPr id="%d" type="%s" layout="%s" colCount="%d" sameSz="%d" sameGap="%d">`,
		id, hwpEnum(uint32(cd.Kind), "NEWSPAPER", "NEWSPAPER", "BalancedNewspaper", "Parallel"),
		hwpEnum(uint32(cd.Direction), "LEFT", "LEFT", "RIGHT", "MIRROR"), cd.Count, sameSz, cd.Gap)
	if sameSz == 0 {
		for i, w := range cd.Widths {
			gap := int(cd.Gap)
			if i < len(cd.Gaps) {
				gap = int(cd.Gaps[i])
			}
			fmt.Fprintf(&b, `<hp:colSz width="%d" gap="%d"/>`, w, gap)
		}
	}
	b.WriteString(`</hp:colPr>`)
	return b.String()
}

func applyPageTypeName(applyTo uint8) string {
	switch applyTo {
	case 1:
		return "EVEN"
	case 2:
		return "ODD"
	default:
		return "BOTH"
	}
}

func buildHeaderFooterXML(hf hwp.HeaderFooter, id int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, warnings *[]string) string {
	tag := "header"
	if hf.IsFooter {
		tag = "footer"
	}
	var b strings.Builder
	align := hwpEnum((hf.ListAttrs>>21)&3, "TOP", "TOP", "CENTER", "BOTTOM")
	fmt.Fprintf(&b, `<hp:ctrl><hp:%s id="%d" applyPageType="%s"><hp:subList id="%d" textDirection="HORIZONTAL" lineWrap="BREAK" vertAlign="%s" linkListIDRef="0" linkListNextIDRef="0" textWidth="%d" textHeight="%d" hasTextRef="%d" hasNumRef="%d">`,
		tag, id, applyPageTypeName(hf.ApplyTo), *nextID, align, hf.TextWidth, hf.TextHeight, hf.TextRef&1, hf.NumRef&1)
	*nextID++
	writeHWPParasXML(&b, hf.Paras, styles, binMap, docCompressed, reg, binItems, nextID, "", warnings)
	fmt.Fprintf(&b, `</hp:subList></hp:%s></hp:ctrl>`, tag)
	return b.String()
}

func buildNoteXML(n hwp.Note, id int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, warnings *[]string) string {
	tag := "footNote"
	if n.IsEndNote {
		tag = "endNote"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<hp:ctrl><hp:%s instId="%d" number="%d" suffixChar="%d"><hp:subList id="%d" textDirection="HORIZONTAL" lineWrap="BREAK" vertAlign="TOP" linkListIDRef="0" linkListNextIDRef="0" textWidth="42520" textHeight="4252" hasTextRef="0" hasNumRef="0">`, tag, id, n.Number, n.Suffix, *nextID)
	*nextID++
	writeHWPParasXML(&b, n.Paras, styles, binMap, docCompressed, reg, binItems, nextID, "", warnings)
	fmt.Fprintf(&b, `</hp:subList></hp:%s></hp:ctrl>`, tag)
	return b.String()
}

func buildTextBoxXML(tb hwp.TextBox, id int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, warnings *[]string) string {
	var b strings.Builder
	w, h := tb.Width, tb.Height
	attrs := tb.Placement.Attrs
	wrap := hwpEnum((attrs>>21)&7, "TOP_AND_BOTTOM", "SQUARE", "TOP_AND_BOTTOM", "BEHIND_TEXT", "IN_FRONT_OF_TEXT")
	fmt.Fprintf(&b, `<hp:rect id="%d" zOrder="%d" numberingType="NONE" textWrap="%s" textFlow="BOTH_SIDES" lock="0" dropcapstyle="None" groupLevel="0" ratio="0">`, id, tb.Placement.ZOrder, wrap)
	fmt.Fprintf(&b, `<hp:offset x="0" y="0"/><hp:orgSz width="%d" height="%d"/><hp:curSz width="0" height="0"/><hp:flip horizontal="0" vertical="0"/><hp:rotationInfo angle="0" centerX="%d" centerY="%d" rotateimage="1"/>`, w, h, w/2, h/2)
	b.WriteString(`<hp:renderingInfo><hc:transMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/><hc:scaMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/><hc:rotMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/></hp:renderingInfo>`)
	b.WriteString(`<hp:lineShape color="#000000" width="33" style="SOLID" endCap="FLAT" headStyle="NORMAL" tailStyle="NORMAL" headfill="0" tailfill="0" headSz="MEDIUM_MEDIUM" tailSz="MEDIUM_MEDIUM" outlineStyle="NORMAL" alpha="0"/>`)
	fmt.Fprintf(&b, `<hp:drawText lastWidth="%d" name="" editable="0">`, w)
	writeHWPSubListStart(&b, tb.ListAttrs)
	writeHWPParasXML(&b, tb.Paras, styles, binMap, docCompressed, reg, binItems, nextID, "", warnings)
	fmt.Fprintf(&b, `</hp:subList><hp:textMargin left="%d" right="%d" top="%d" bottom="%d"/></hp:drawText>`,
		tb.Margins[0], tb.Margins[1], tb.Margins[2], tb.Margins[3])
	fmt.Fprintf(&b, `<hc:pt0 x="0" y="0"/><hc:pt1 x="%d" y="0"/><hc:pt2 x="%d" y="%d"/><hc:pt3 x="0" y="%d"/>`, w, w, h, h)
	writeHWPTablePlacement(&b, tb.Placement, attrs, uint64(w), uint64(h))
	b.WriteString(`<hp:outMargin left="0" right="0" top="0" bottom="0"/></hp:rect>`)
	return b.String()
}

// PictureLayout holds picture geometry, crop, rotation, and flip attributes.
type PictureLayout struct {
	OrgW, OrgH int32
	CurW, CurH int32
	FlipH      bool
	FlipV      bool
	Angle      int32
	ClipLeft   int32
	ClipRight  int32
	ClipTop    int32
	ClipBottom int32
}

func buildPicLayoutXML(pl PictureLayout) string {
	fh, fv := 0, 0
	if pl.FlipH {
		fh = 1
	}
	if pl.FlipV {
		fv = 1
	}
	return fmt.Sprintf(`<hp:orgSz width="%d" height="%d"/><hp:curSz width="%d" height="%d"/><hp:flip horizontal="%d" vertical="%d"/><hp:rotationInfo angle="%d" centerX="%d" centerY="%d" rotateimage="1"/><hp:imgClip left="%d" right="%d" top="%d" bottom="%d"/>`,
		pl.OrgW, pl.OrgH, pl.CurW, pl.CurH, fh, fv, pl.Angle, pl.CurW/2, pl.CurH/2, pl.ClipLeft, pl.ClipRight, pl.ClipTop, pl.ClipBottom)
}

func buildPictureXML(pic hwp.Picture, binID string, picID int) string {
	var b strings.Builder
	attrs := pic.Placement.Attrs
	if !pic.Placement.Present {
		attrs = 1 | 2<<3 | 2<<8 | 1<<13 | 4<<15 | 2<<18 | 1<<21
	}
	wrap := hwpEnum((attrs>>21)&7, "TOP_AND_BOTTOM", "SQUARE", "TOP_AND_BOTTOM", "BEHIND_TEXT", "IN_FRONT_OF_TEXT")
	flow := [...]string{"BOTH_SIDES", "LEFT_ONLY", "RIGHT_ONLY", "LARGEST_ONLY"}
	effect := hwpEnum(uint32(pic.Effect), "REAL_PIC", "REAL_PIC", "GRAY_SCALE", "BLACK_WHITE")

	w, h := pic.Placement.Width, pic.Placement.Height
	if w == 0 && pic.Image != nil {
		w = pic.Image.Width
	}
	if h == 0 && pic.Image != nil {
		h = pic.Image.Height
	}
	if w == 0 {
		w = 14173
	}
	if h == 0 {
		h = 4000
	}
	orgW, orgH := pic.OrgW, pic.OrgH
	if orgW == 0 {
		orgW = w
	}
	if orgH == 0 {
		orgH = h
	}
	dimW, dimH := pic.DimW, pic.DimH
	if dimW == 0 {
		dimW = orgW
	}
	if dimH == 0 {
		dimH = orgH
	}

	fmt.Fprintf(&b, `<hp:pic id="%d" zOrder="%d" numberingType="PICTURE" textWrap="%s" textFlow="%s" lock="0" dropcapstyle="None" href="" groupLevel="%d" instid="%d" reverse="0">`,
		2000+picID, pic.Placement.ZOrder, wrap, flow[(attrs>>24)&3], pic.GroupLevel, 2000+picID)
	fmt.Fprintf(&b, `<hp:offset x="%d" y="%d"/><hp:orgSz width="%d" height="%d"/><hp:curSz width="%d" height="%d"/>`,
		pic.OffsetX, pic.OffsetY, orgW, orgH, pic.CurW, pic.CurH)
	fmt.Fprintf(&b, `<hp:flip horizontal="%d" vertical="%d"/><hp:rotationInfo angle="%d" centerX="%d" centerY="%d" rotateimage="1"/>`,
		xmlBit(pic.FlipH), xmlBit(pic.FlipV), pic.Angle, pic.CenterX, pic.CenterY)
	fmt.Fprintf(&b, `<hp:renderingInfo><hc:transMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/><hc:scaMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/><hc:rotMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/></hp:renderingInfo>`,
		pic.Trans[0], pic.Trans[1], pic.Trans[2], pic.Trans[3], pic.Trans[4], pic.Trans[5],
		pic.Scale[0], pic.Scale[1], pic.Scale[2], pic.Scale[3], pic.Scale[4], pic.Scale[5],
		pic.Rot[0], pic.Rot[1], pic.Rot[2], pic.Rot[3], pic.Rot[4], pic.Rot[5])
	fmt.Fprintf(&b, `<hc:img binaryItemIDRef="%s" bright="%d" contrast="%d" effect="%s" alpha="0"/>`,
		binID, pic.Bright, pic.Contrast, effect)
	fmt.Fprintf(&b, `<hp:imgRect><hc:pt0 x="0" y="0"/><hc:pt1 x="%d" y="0"/><hc:pt2 x="%d" y="%d"/><hc:pt3 x="0" y="%d"/></hp:imgRect>`,
		w, w, h, h)
	fmt.Fprintf(&b, `<hp:imgClip left="%d" right="%d" top="%d" bottom="%d"/>`,
		pic.ClipLeft, pic.ClipRight, pic.ClipTop, pic.ClipBottom)
	fmt.Fprintf(&b, `<hp:inMargin left="%d" right="%d" top="%d" bottom="%d"/>`,
		pic.InMargin[0], pic.InMargin[1], pic.InMargin[2], pic.InMargin[3])
	fmt.Fprintf(&b, `<hp:imgDim dimwidth="%d" dimheight="%d"/><hp:effects/>`, dimW, dimH)
	writeHWPTablePlacement(&b, pic.Placement, attrs, uint64(w), uint64(h))
	fmt.Fprintf(&b, `<hp:outMargin left="%d" right="%d" top="%d" bottom="%d"/></hp:pic>`,
		pic.OutMargin[0], pic.OutMargin[1], pic.OutMargin[2], pic.OutMargin[3])
	return b.String()
}

func buildLineShapeXML(ln hwp.LineShape, id int) string {
	var b strings.Builder
	attrs := ln.Placement.Attrs
	wrap := hwpEnum((attrs>>21)&7, "TOP_AND_BOTTOM", "SQUARE", "TOP_AND_BOTTOM", "BEHIND_TEXT", "IN_FRONT_OF_TEXT")
	flow := [...]string{"BOTH_SIDES", "LEFT_ONLY", "RIGHT_ONLY", "LARGEST_ONLY"}
	color := ln.LineColor
	if color == "" {
		color = "#000000"
	}
	width := ln.LineWidth
	if width <= 0 {
		width = 33
	}
	style := hwpBorderType(ln.LineStyle)
	endCap := hwpEnum((ln.LineAttr>>6)&0xF, "FLAT", "ROUND", "FLAT")
	headStyle := hwpEnum((ln.LineAttr>>10)&0x3F, "NORMAL", "NORMAL", "ARROW", "SPEAR", "CONCAVE_ARROW", "EMPTY_DIAMOND", "EMPTY_CIRCLE", "EMPTY_BOX")
	tailStyle := hwpEnum((ln.LineAttr>>16)&0x3F, "NORMAL", "NORMAL", "ARROW", "SPEAR", "CONCAVE_ARROW", "EMPTY_DIAMOND", "EMPTY_CIRCLE", "EMPTY_BOX")
	outline := hwpEnum(uint32(ln.OutlineStyle), "NORMAL", "NORMAL", "OUTER", "INNER")

	fmt.Fprintf(&b, `<hp:line id="%d" zOrder="%d" numberingType="PICTURE" textWrap="%s" textFlow="%s" lock="0" dropcapstyle="None" href="" groupLevel="%d" isReverseHV="%d">`,
		id, ln.Placement.ZOrder, wrap, flow[(attrs>>24)&3], ln.GroupLevel, xmlBit(ln.IsReverseHV))
	fmt.Fprintf(&b, `<hp:offset x="%d" y="%d"/><hp:orgSz width="%d" height="%d"/><hp:curSz width="%d" height="%d"/>`,
		ln.OffsetX, ln.OffsetY, ln.OrgW, ln.OrgH, ln.CurW, ln.CurH)
	fmt.Fprintf(&b, `<hp:flip horizontal="%d" vertical="%d"/><hp:rotationInfo angle="%d" centerX="%d" centerY="%d" rotateimage="0"/>`,
		xmlBit(ln.FlipH), xmlBit(ln.FlipV), ln.Angle, ln.CenterX, ln.CenterY)
	fmt.Fprintf(&b, `<hp:renderingInfo><hc:transMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/><hc:scaMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/><hc:rotMatrix e1="%g" e2="%g" e3="%g" e4="%g" e5="%g" e6="%g"/></hp:renderingInfo>`,
		ln.Trans[0], ln.Trans[1], ln.Trans[2], ln.Trans[3], ln.Trans[4], ln.Trans[5],
		ln.Scale[0], ln.Scale[1], ln.Scale[2], ln.Scale[3], ln.Scale[4], ln.Scale[5],
		ln.Rot[0], ln.Rot[1], ln.Rot[2], ln.Rot[3], ln.Rot[4], ln.Rot[5])
	fmt.Fprintf(&b, `<hp:lineShape color="%s" width="%d" style="%s" endCap="%s" headStyle="%s" tailStyle="%s" headfill="%d" tailfill="%d" headSz="MEDIUM_MEDIUM" tailSz="MEDIUM_MEDIUM" outlineStyle="%s" alpha="0"/>`,
		color, width, style, endCap, headStyle, tailStyle, (ln.LineAttr>>30)&1, (ln.LineAttr>>31)&1, outline)
	fmt.Fprintf(&b, `<hc:startPt x="%d" y="%d"/><hc:endPt x="%d" y="%d"/>`, ln.StartX, ln.StartY, ln.EndX, ln.EndY)
	szW := uint64(max(ln.Placement.Width, ln.CurW))
	szH := uint64(max(ln.Placement.Height, max(ln.CurH, 1)))
	writeHWPTablePlacement(&b, ln.Placement, attrs, szW, szH)
	fmt.Fprintf(&b, `<hp:outMargin left="%d" right="%d" top="%d" bottom="%d"/></hp:line>`,
		ln.OutMargin[0], ln.OutMargin[1], ln.OutMargin[2], ln.OutMargin[3])
	return b.String()
}

func buildHWPParaLineSegsXML(p *hwp.Paragraph, unitsLen, tabCount, objCount int, initial bool) string {
	if len(p.LineSegs) == 0 {
		return ""
	}
	emittedAxis := unitsLen + 7*tabCount + 8*objCount + 1
	if initial {
		emittedAxis += 16
	}
	rawAxis := hwpRawTextAxis(p.Controls, unitsLen)
	if len(p.LineSegs) > 1 && emittedAxis != rawAxis {
		return ""
	}
	return buildLineSegArrayXML(p.LineSegs, emittedAxis)
}

func hwpRawTextAxis(ctrls []hwp.Control, unitsLen int) int {
	axis := unitsLen
	for _, c := range ctrls {
		switch {
		case c.Code == hwp.CtrlTab:
			axis += 7
		case c.Code == hwp.CtrlLineBreak || c.Code == hwp.CtrlHyphen || c.Code == hwp.CtrlNBSP || c.Code == hwp.CtrlFixedSpace:
		case c.Code == 0 || c.Code == hwp.CtrlParaBreak || c.Code >= 24:
			axis++
		default:
			axis += 8
		}
	}
	return axis
}

func buildLineSegArrayXML(segs []hwp.LineSeg, textRunes int) string {
	if !hwp.ValidLineSegs(segs, textRunes) {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<hp:linesegarray>`)
	for _, s := range segs {
		fmt.Fprintf(&b, `<hp:lineseg textpos="%d" vertpos="%d" vertsize="%d" textheight="%d" baseline="%d" spacing="%d" horzpos="%d" horzsize="%d" flags="%d"/>`,
			s.TextStartPos, s.VertPos, s.LineHeight, s.TextHeight, s.Baseline, s.LineSpacing, s.HorzStart, s.SegWidth, s.Flags)
	}
	b.WriteString(`</hp:linesegarray>`)
	return b.String()
}
