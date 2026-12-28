package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"narak/internal/docir"
)

// defaultFontFace is font 0 of the embedded header; a run in it has no Font.
const defaultFontFace = "함초롬바탕"

type headCharRef struct {
	parentIdx int
	levelIdx  int // -1 for bullet
	charPrID  string
}

// readHeaderRefs reads from header.xml the name, charPr and paraPr of every
// style, the character style of every charPr, the paragraph style of every
// paraPr, and all numbering and bullet definitions. Each maps to the IR style
// the writer would write it from: default attributes are left empty.
func readHeaderRefs(zf *zip.File) (decodeRefs, error) {
	refs := decodeRefs{
		styleNames:  map[string]string{},
		styleChar:   map[string]string{},
		stylePara:   map[string]string{},
		charStyles:  map[string]docir.CharStyle{},
		paraStyles:  map[string]docir.ParaStyle{},
		borderFills: map[string]decodedBorderFill{},
	}
	data, err := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
	if err != nil {
		return refs, err
	}
	hangulFonts := map[string]string{}
	charFont := map[string]string{} // charPr id to its hangul fontRef
	inHangul := false
	var charID string
	var cs docir.CharStyle
	var paraID string
	var ps docir.ParaStyle
	inMargin, inSwitch, inUnitCase, inParaCase, inDefault, gotUnitCase, gotParaCase := false, false, false, false, false, false, false
	var bfID string
	var bfSides [4]docir.BorderSide
	var bfBg string
	inNumbering, inBullet, inParaHead, inTabPr := false, false, false, false
	var curNum docir.NumberingDef
	var curBul docir.BulletDef
	var curTab docir.TabDef
	var curBulCharRef string
	var curHead docir.NumberingLevel
	var curHeadCharRef string
	var paraHeadBuf strings.Builder
	var headCharRefs []headCharRef
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return refs, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := elemName(t.Name, "fontface", "font", "charPr", "fontRef", "ratio", "spacing", "bold", "italic", "underline", "style",
				"paraPr", "align", "heading", "breakSetting", "switch", "case", "default", "margin", "left", "right", "intent", "prev", "next", "lineSpacing",
				"borderFill", "leftBorder", "rightBorder", "topBorder", "bottomBorder", "winBrush",
				"numbering", "bullet", "paraHead", "tabPr", "tabItem")
			switch name {
			case "fontface":
				inHangul = xmlAttr(t, "lang") == "HANGUL"
			case "font":
				if inHangul {
					hangulFonts[xmlAttr(t, "id")] = xmlAttr(t, "face")
				}
			case "charPr":
				charID = xmlAttr(t, "id")
				cs = docir.CharStyle{}
				if h, err := strconv.Atoi(xmlAttr(t, "height")); err == nil && h != 1000 {
					cs.SizePt = float64(h) / 100
				}
				if c := strings.ToUpper(xmlAttr(t, "textColor")); c != "#000000" {
					cs.Color = c
				}
				if c := strings.ToUpper(xmlAttr(t, "shadeColor")); c != "NONE" {
					cs.Shade = c
				}
			case "fontRef":
				if charID != "" {
					charFont[charID] = xmlAttr(t, "hangul")
				}
			case "ratio":
				if charID != "" {
					if v, err := strconv.Atoi(xmlAttr(t, "hangul")); err == nil && v > 0 && v != 100 {
						cs.Ratio = v
					}
				}
			case "spacing":
				if charID != "" {
					cs.Spacing, _ = strconv.Atoi(xmlAttr(t, "hangul"))
				}
			case "bold":
				cs.Bold = charID != ""
			case "italic":
				cs.Italic = charID != ""
			case "underline":
				if charID != "" {
					typ := xmlAttr(t, "type")
					cs.Underline = typ != "" && typ != "NONE"
				}
			case "style":
				id := xmlAttr(t, "id")
				refs.styleNames[id] = xmlAttr(t, "name")
				refs.styleChar[id] = xmlAttr(t, "charPrIDRef")
				refs.stylePara[id] = xmlAttr(t, "paraPrIDRef")
			case "numbering":
				inNumbering = true
				id, _ := strconv.Atoi(xmlAttr(t, "id"))
				start, _ := strconv.Atoi(xmlAttr(t, "start"))
				curNum = docir.NumberingDef{ID: id, Start: start}
			case "bullet":
				inBullet = true
				id, _ := strconv.Atoi(xmlAttr(t, "id"))
				curBul = docir.BulletDef{
					ID:          id,
					Char:        xmlAttr(t, "char"),
					CheckedChar: xmlAttr(t, "checkedChar"),
					UseImage:    xmlAttr(t, "useImage") == "1",
				}
				curBulCharRef = ""
			case "paraHead":
				if inNumbering || inBullet {
					inParaHead = true
					paraHeadBuf.Reset()
					curHead = parseParaHead(t)
					curHeadCharRef = xmlAttr(t, "charPrIDRef")
				}
			case "tabPr":
				inTabPr = true
				id, _ := strconv.Atoi(xmlAttr(t, "id"))
				curTab = docir.TabDef{
					ID:        id,
					AutoLeft:  xmlAttr(t, "autoTabLeft") == "1",
					AutoRight: xmlAttr(t, "autoTabRight") == "1",
				}
				inSwitch, inUnitCase, inDefault, gotUnitCase = false, false, false, false
			case "tabItem":
				if inTabPr && (!inSwitch || inUnitCase || (inDefault && !gotUnitCase)) {
					if v, err := strconv.Atoi(xmlAttr(t, "pos")); err == nil && v >= 0 {
						pos := v / 2
						if inUnitCase {
							pos = marginFromCase(v, xmlAttr(t, "unit"))
						}
						curTab.Stops = append(curTab.Stops, docir.TabStop{
							Pos:    pos,
							Type:   strings.ToLower(strings.TrimSpace(xmlAttr(t, "type"))),
							Leader: strings.ToLower(strings.TrimSpace(xmlAttr(t, "leader"))),
						})
					}
				}
			case "paraPr":
				paraID = xmlAttr(t, "id")
				ps = docir.ParaStyle{}
				if c, err := strconv.Atoi(xmlAttr(t, "condense")); err == nil && c > 0 {
					ps.Condense = c
				}
				if tid, err := strconv.Atoi(xmlAttr(t, "tabPrIDRef")); err == nil && tid > 0 {
					ps.TabID = tid
				}
				inMargin, inSwitch, inUnitCase, inParaCase, inDefault, gotUnitCase, gotParaCase = false, false, false, false, false, false, false
			case "align":
				if paraID != "" {
					switch a := strings.ToLower(xmlAttr(t, "horizontal")); a {
					case "left", "center", "right", "distribute":
						ps.Align = a
					}
				}
			case "heading":
				if paraID != "" && (!inSwitch || inParaCase || (inDefault && !gotParaCase)) {
					switch ht := strings.ToLower(strings.TrimSpace(xmlAttr(t, "type"))); ht {
					case "outline", "number", "bullet":
						ps.HeadType = ht
						ps.HeadID, _ = strconv.Atoi(xmlAttr(t, "idRef"))
						ps.HeadLevel, _ = strconv.Atoi(xmlAttr(t, "level"))
					default:
						ps.HeadType = ""
						ps.HeadID = 0
						ps.HeadLevel = 0
					}
				}
			case "breakSetting":
				if paraID != "" {
					switch strings.ToUpper(strings.TrimSpace(xmlAttr(t, "breakLatinWord"))) {
					case "BREAK_WORD":
						ps.BreakLatin = "break_word"
					case "HYPHENATION":
						ps.BreakLatin = "hyphenation"
					default:
						ps.BreakLatin = ""
					}
					switch strings.ToUpper(strings.TrimSpace(xmlAttr(t, "breakNonLatinWord"))) {
					case "BREAK_WORD":
						ps.BreakNonLatin = "break_word"
					default:
						ps.BreakNonLatin = ""
					}
					ps.KeepWithNext = xmlAttr(t, "keepWithNext") == "1"
					ps.KeepLines = xmlAttr(t, "keepLines") == "1"
					ps.PageBreakBefore = xmlAttr(t, "pageBreakBefore") == "1"
					ps.WidowOrphan = xmlAttr(t, "widowOrphan") == "1"
				}
			case "switch":
				if paraID != "" || inTabPr {
					inSwitch, inUnitCase, inParaCase, inDefault, gotUnitCase, gotParaCase = true, false, false, false, false, false
				}
			case "case":
				if (paraID != "" || inTabPr) && inSwitch {
					ns := xmlAttr(t, "required-namespace")
					if strings.Contains(ns, "HwpUnitChar") {
						inUnitCase, gotUnitCase = true, true
					}
					if strings.Contains(ns, "2016/paragraph") {
						inParaCase, gotParaCase = true, true
					}
				}
			case "default":
				if (paraID != "" || inTabPr) && inSwitch {
					inDefault = true
				}
			case "margin":
				if paraID != "" {
					inMargin = true
				}
			case "left", "right", "intent", "prev", "next":
				if paraID != "" && inMargin && (!inSwitch || inUnitCase || (inDefault && !gotUnitCase)) {
					if v, err := strconv.Atoi(xmlAttr(t, "value")); err == nil {
						hu := marginFromStored(v)
						if inUnitCase {
							hu = marginFromCase(v, xmlAttr(t, "unit"))
						}
						switch name {
						case "left":
							ps.MarginLeft = hu
						case "right":
							ps.MarginRight = hu
						case "intent":
							ps.Indent = hu
						case "prev":
							ps.SpaceBefore = hu
						case "next":
							ps.SpaceAfter = hu
						}
					}
				}
			case "lineSpacing":
				if paraID != "" && (!inSwitch || inUnitCase || (inDefault && !gotUnitCase)) {
					if v, err := strconv.Atoi(xmlAttr(t, "value")); err == nil {
						switch strings.ToUpper(strings.TrimSpace(xmlAttr(t, "type"))) {
						case "", "PERCENT":
							if v > 0 {
								ps.LineSpacingType = ""
								if v != 160 {
									ps.LineSpacing = v
								} else {
									ps.LineSpacing = 0
								}
							}
						case "FIXED":
							if v >= 0 {
								if !inUnitCase {
									v /= 2
								}
								ps.LineSpacingType = "fixed"
								ps.LineSpacing = v
							}
						case "BETWEEN_LINES":
							if v >= 0 {
								if !inUnitCase {
									v /= 2
								}
								ps.LineSpacingType = "between"
								ps.LineSpacing = v
							}
						case "AT_LEAST":
							if v >= 0 {
								if !inUnitCase {
									v /= 2
								}
								ps.LineSpacingType = "at_least"
								ps.LineSpacing = v
							}
						}
					}
				}
			case "borderFill":
				bfID = xmlAttr(t, "id")
				bfSides = [4]docir.BorderSide{{Style: "none"}, {Style: "none"}, {Style: "none"}, {Style: "none"}}
				bfBg = ""
			case "leftBorder":
				if bfID != "" {
					bfSides[0] = parseBorderSide(t)
				}
			case "rightBorder":
				if bfID != "" {
					bfSides[1] = parseBorderSide(t)
				}
			case "topBorder":
				if bfID != "" {
					bfSides[2] = parseBorderSide(t)
				}
			case "bottomBorder":
				if bfID != "" {
					bfSides[3] = parseBorderSide(t)
				}
			case "winBrush":
				if bfID != "" {
					if fc := strings.ToUpper(strings.TrimSpace(xmlAttr(t, "faceColor"))); fc != "" && fc != "NONE" {
						bfBg = fc
					}
				}
			}
		case xml.CharData:
			if inParaHead {
				paraHeadBuf.Write(t)
			}
		case xml.EndElement:
			switch elemName(t.Name, "fontface", "charPr", "paraPr", "margin", "case", "default", "switch", "borderFill", "numbering", "bullet", "paraHead", "tabPr") {
			case "tabPr":
				if inTabPr {
					if curTab.ID != 0 || curTab.AutoLeft || curTab.AutoRight || len(curTab.Stops) > 0 {
						refs.tabs = append(refs.tabs, curTab)
					}
					inTabPr = false
				}
				inSwitch, inUnitCase, inDefault, gotUnitCase = false, false, false, false
			case "fontface":
				inHangul = false
			case "charPr":
				refs.charStyles[charID] = cs
				charID = ""
			case "paraPr":
				if paraID != "" {
					refs.paraStyles[paraID] = ps
					paraID = ""
				}
				inMargin, inSwitch, inUnitCase, inParaCase, inDefault, gotUnitCase, gotParaCase = false, false, false, false, false, false, false
			case "margin":
				inMargin = false
			case "case":
				inUnitCase, inParaCase = false, false
			case "default":
				inDefault = false
			case "switch":
				inSwitch, inUnitCase, inParaCase, inDefault, gotUnitCase, gotParaCase = false, false, false, false, false, false
			case "borderFill":
				if bfID != "" {
					refs.borderFills[bfID] = classifyBorderFill(bfSides, bfBg)
					bfID = ""
				}
			case "paraHead":
				if inParaHead {
					curHead.Format = paraHeadBuf.String()
					if inNumbering {
						lvlIdx := len(curNum.Levels)
						curNum.Levels = append(curNum.Levels, curHead)
						if curHeadCharRef != "" && curHeadCharRef != "4294967295" {
							headCharRefs = append(headCharRefs, headCharRef{
								parentIdx: len(refs.numberings),
								levelIdx:  lvlIdx,
								charPrID:  curHeadCharRef,
							})
						}
					} else if inBullet {
						hl := curHead
						curBul.Head = &hl
						curBulCharRef = curHeadCharRef
					}
					inParaHead = false
				}
			case "numbering":
				if inNumbering {
					refs.numberings = append(refs.numberings, curNum)
					inNumbering = false
				}
			case "bullet":
				if inBullet {
					if curBul.Head != nil && curBulCharRef != "" && curBulCharRef != "4294967295" {
						headCharRefs = append(headCharRefs, headCharRef{
							parentIdx: len(refs.bullets),
							levelIdx:  -1,
							charPrID:  curBulCharRef,
						})
					}
					refs.bullets = append(refs.bullets, curBul)
					inBullet = false
				}
			}
		}
	}
	for id, fontID := range charFont {
		cs := refs.charStyles[id]
		if face := hangulFonts[fontID]; face != defaultFontFace {
			cs.Font = face
		}
		refs.charStyles[id] = cs
	}
	for _, hcr := range headCharRefs {
		cs, ok := refs.charStyles[hcr.charPrID]
		if !ok || cs == (docir.CharStyle{}) {
			continue
		}
		cp := cs
		if hcr.levelIdx >= 0 {
			refs.numberings[hcr.parentIdx].Levels[hcr.levelIdx].CharStyle = &cp
		} else if refs.bullets[hcr.parentIdx].Head != nil {
			refs.bullets[hcr.parentIdx].Head.CharStyle = &cp
		}
	}
	return refs, nil
}

func parseParaHead(se xml.StartElement) docir.NumberingLevel {
	lvl, _ := strconv.Atoi(xmlAttr(se, "level"))
	start, _ := strconv.Atoi(xmlAttr(se, "start"))
	widthAdjust, _ := strconv.Atoi(xmlAttr(se, "widthAdjust"))
	textOffset, _ := strconv.Atoi(xmlAttr(se, "textOffset"))
	return docir.NumberingLevel{
		Level:          lvl,
		Start:          start,
		Align:          strings.ToLower(strings.TrimSpace(xmlAttr(se, "align"))),
		UseInstWidth:   xmlAttr(se, "useInstWidth") == "1",
		AutoIndent:     xmlAttr(se, "autoIndent") == "1",
		WidthAdjust:    widthAdjust,
		TextOffsetType: strings.ToLower(strings.TrimSpace(xmlAttr(se, "textOffsetType"))),
		TextOffset:     textOffset,
		NumFormat:      strings.ToLower(strings.TrimSpace(xmlAttr(se, "numFormat"))),
		Checkable:      xmlAttr(se, "checkable") == "1",
	}
}

func parseBorderSide(se xml.StartElement) docir.BorderSide {
	typ := strings.ToLower(strings.TrimSpace(xmlAttr(se, "type")))
	if typ == "" || typ == "none" {
		return docir.BorderSide{Style: "none"}
	}
	w := strings.TrimSpace(xmlAttr(se, "width"))
	if w == "" {
		w = "0.12 mm"
	}
	col := strings.ToUpper(strings.TrimSpace(xmlAttr(se, "color")))
	if col == "" {
		col = "#000000"
	}
	return docir.BorderSide{Style: typ, Width: w, Color: col}
}

func classifyBorderFill(sides [4]docir.BorderSide, bg string) decodedBorderFill {
	none := docir.BorderSide{Style: "none"}
	defSolid := docir.BorderSide{Style: "solid", Width: "0.12 mm", Color: "#000000"}
	if sides == [4]docir.BorderSide{none, none, none, none} {
		return decodedBorderFill{bgColor: bg, border: "none"}
	}
	if sides == [4]docir.BorderSide{defSolid, defSolid, defSolid, defSolid} {
		return decodedBorderFill{bgColor: bg}
	}
	return decodedBorderFill{
		bgColor: bg,
		borders: &docir.CellBorders{Left: sides[0], Right: sides[1], Top: sides[2], Bottom: sides[3]},
	}
}

// marginFromCase converts a 1x HwpUnitChar margin value into HWPUNIT.
func marginFromCase(v int, unit string) int {
	if strings.EqualFold(unit, "CHAR") {
		return v * 5
	}
	return v
}

// marginFromStored converts a legacy 2x stored HWP margin value into HWPUNIT.
// The low bit marks CHAR units.
func marginFromStored(v int) int {
	if v&1 != 0 {
		return (v >> 1) * 5
	}
	return v >> 1
}

// elemName returns the one of names that is the local name of n, or "".
func elemName(n xml.Name, names ...string) string {
	for _, s := range names {
		if n == (xml.Name{Space: n.Space, Local: s}) {
			return s
		}
	}
	return ""
}

// paraStyleOf returns the paragraph style of paraPr: nil when absent or when
// it matches the writer's default (justify, 160% line spacing, zero margins).
func (r decodeRefs) paraStyleOf(paraPr string) *docir.ParaStyle {
	if paraPr == "" {
		return nil
	}
	ps, ok := r.paraStyles[paraPr]
	if !ok || ps == (docir.ParaStyle{}) {
		return nil
	}
	return &ps
}

// charStyleOf returns the character style of a run in charPr inside a
// paragraph of style styleRef: nil when the run keeps the style's own charPr
// or its charPr looks like the default.
func (r decodeRefs) charStyleOf(charPr, styleRef string) *docir.CharStyle {
	if charPr == "" || charPr == r.styleChar[styleRef] {
		return nil
	}
	cs, ok := r.charStyles[charPr]
	if !ok || cs == (docir.CharStyle{}) {
		return nil
	}
	return &cs
}

// textSeg is a stretch of paragraph text or an inline auto-number in one charPr.
type textSeg struct {
	charPr, text string
	autoNum      *docir.AutoNum
}

// paraText gathers the text of a paragraph run by run.
type paraText struct {
	segs    []textSeg
	charPr  string // charPrIDRef of the open run
	lastRun string // charPrIDRef of the last run, which styles an empty paragraph
}

// startRun opens a run in charPr.
func (t *paraText) startRun(charPr string) {
	t.charPr, t.lastRun = charPr, charPr
}

// write appends s to the text of the open run.
func (t *paraText) write(s string) {
	if s == "" {
		return
	}
	if n := len(t.segs); n > 0 && t.segs[n-1].autoNum == nil && t.segs[n-1].charPr == t.charPr {
		t.segs[n-1].text += s
		return
	}
	t.segs = append(t.segs, textSeg{charPr: t.charPr, text: s})
}

// addAutoNum appends an inline auto-number in the open run.
func (t *paraText) addAutoNum(an docir.AutoNum) {
	cp := an
	t.segs = append(t.segs, textSeg{charPr: t.charPr, autoNum: &cp})
}

// hasAutoNum reports whether any gathered segment is an inline auto-number.
func (t *paraText) hasAutoNum() bool {
	for _, s := range t.segs {
		if s.autoNum != nil {
			return true
		}
	}
	return false
}

// String returns the text gathered so far.
func (t *paraText) String() string {
	var b strings.Builder
	for _, s := range t.segs {
		b.WriteString(s.text)
	}
	return b.String()
}

// clearText drops the gathered text and keeps the open run.
func (t *paraText) clearText() { t.segs = nil }

// newParagraph clears the text and the runs for the next paragraph.
func (t *paraText) newParagraph() { *t = paraText{} }

func sameCharStyle(a, b *docir.CharStyle) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// decodedParagraph builds the IR paragraph for the text gathered in t, in
// the style styleRef and paraPr paraPrRef. Paragraphs in the role styles this
// package writes get their heading level or kind back. Text in one character
// style gives the paragraph that CharStyle; text in several gives Runs. Text
// that is empty apart from white space gives a blank paragraph styled like
// its first or last run.
func decodedParagraph(t *paraText, styleRef, paraPrRef string, refs decodeRefs) docir.Paragraph {
	s := t.String()
	p := docir.Paragraph{Text: s}
	isRoleParaPr := false
	if heading, kind, ok := roleOfStyleName(refs.styleNames[styleRef]); ok {
		p.Heading, p.Kind = heading, kind
		if kind == docir.ParaList {
			if id, err := strconv.Atoi(paraPrRef); err == nil {
				if lvl, matched := listLevelOfParaPr(id); matched {
					p.Level = lvl
					isRoleParaPr = true
				}
			}
		} else if paraPrRef != "" && paraPrRef == refs.stylePara[styleRef] {
			isRoleParaPr = true
		}
	}
	if isRoleParaPr {
		if ps := refs.paraStyleOf(paraPrRef); ps != nil && ps.HeadType != "" {
			p.ParaStyle = ps
		}
	} else {
		p.ParaStyle = refs.paraStyleOf(paraPrRef)
	}
	if p.Kind != docir.ParaCode {
		p.Text = strings.TrimSpace(s)
	}
	var runs []docir.TextRun
	hasAutoNum := false
	for _, seg := range t.segs {
		cs := refs.charStyleOf(seg.charPr, styleRef)
		if seg.autoNum != nil {
			hasAutoNum = true
			an := *seg.autoNum
			runs = append(runs, docir.TextRun{CharStyle: cs, AutoNum: &an})
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].AutoNum == nil && sameCharStyle(runs[n-1].CharStyle, cs) {
			runs[n-1].Text += seg.text
			continue
		}
		runs = append(runs, docir.TextRun{Text: seg.text, CharStyle: cs})
	}
	switch {
	case hasAutoNum:
		p.Runs = runs
	case strings.TrimSpace(s) == "":
		p.Text, p.Blank = "", true
		if len(runs) > 0 {
			p.CharStyle = runs[0].CharStyle
		} else {
			p.CharStyle = refs.charStyleOf(t.lastRun, styleRef)
		}
	case len(runs) == 1:
		p.CharStyle = runs[0].CharStyle
	default:
		p.Runs = runs
	}
	return p
}
