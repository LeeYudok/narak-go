package hwpx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/hwp"
)

// ConvertFromHWP converts a binary HWP 5.x document directly into an OWPML
// (.hwpx) archive, preserving nested tables inside table cells, cell geometry
// (Width, Height, ColSpan, RowSpan, Margins), and DocInfo styles without
// flattening through docir.
func ConvertFromHWP(hwpBytes []byte) ([]byte, error) {
	out, _, err := ConvertFromHWPReport(hwpBytes)
	return out, err
}

// ConvertFromHWPReport converts a binary HWP 5.x document into an OWPML (.hwpx)
// archive and returns any parser or omitted-element warnings alongside the output.
func ConvertFromHWPReport(hwpBytes []byte) ([]byte, []string, error) {
	doc, err := hwp.Parse(hwpBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("hwpx from hwp: %w", err)
	}
	var warnings []string
	for _, w := range doc.Warnings {
		warnings = append(warnings, "hwp: "+w)
	}
	styles := hwp.DecodeDocStyles(doc.DocInfo)
	if len(doc.Sections) == 0 {
		out, err := (Codec{}).Encode(&docir.Document{Sections: []docir.Section{{Name: "section0"}}})
		return out, warnings, err
	}

	reg := newStyleRegistry()
	reg.registerHWPLayout(styles)
	var binItems []binItem
	var preview strings.Builder
	sectionXMLs := make([]string, len(doc.Sections))
	for i, secRecs := range doc.Sections {
		paras, err := hwp.Paragraphs(secRecs)
		if err != nil {
			return nil, warnings, fmt.Errorf("hwpx from hwp: section%d: %w", i, err)
		}
		tabStop, outlineID := hwp.SectionTextLayout(secRecs)
		sectionXMLs[i] = buildHWPToHWPXSection(paras, hwpPagePrXML(secRecs), styles, doc.BinData, doc.Header.Compressed(), reg, &binItems,
			hwpSectionTextLayout{tabStop, hwpRef(reg.hwpLayout.numberings, int(outlineID))}, &warnings)
		writeHWPPreview(&preview, paras)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := docir.AddZipEntry(zw, "mimetype", zip.Store, []byte("application/hwp+zip")); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "version.xml", zip.Store, []byte(versionXML)); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "Contents/header.xml", zip.Deflate, buildHeaderXML(reg, len(sectionXMLs))); err != nil {
		return nil, warnings, err
	}
	for i, secXML := range sectionXMLs {
		name := fmt.Sprintf("Contents/section%d.xml", i)
		if err := docir.AddZipEntry(zw, name, zip.Deflate, []byte(secXML)); err != nil {
			return nil, warnings, err
		}
	}
	for _, bi := range binItems {
		if err := docir.AddZipEntry(zw, bi.href, zip.Deflate, bi.data); err != nil {
			return nil, warnings, err
		}
	}
	if err := docir.AddZipEntry(zw, "Preview/PrvText.txt", zip.Deflate, []byte(preview.String())); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "settings.xml", zip.Deflate, []byte(settingsXML)); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "META-INF/container.xml", zip.Deflate, []byte(containerXML)); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "Contents/content.hpf", zip.Deflate, []byte(buildContentHPF(len(doc.Sections), binItems))); err != nil {
		return nil, warnings, err
	}
	if err := docir.AddZipEntry(zw, "META-INF/manifest.xml", zip.Deflate, []byte(manifestXML)); err != nil {
		return nil, warnings, err
	}
	if err := zw.Close(); err != nil {
		return nil, warnings, fmt.Errorf("hwpx from hwp: close zip: %w", err)
	}
	return buf.Bytes(), warnings, nil
}

func hwpPagePrXML(records []*hwp.Record) string {
	layout, ok := hwp.SectionPageDef(records)
	if !ok {
		return buildPagePrXML(nil)
	}
	gutterType := "LEFT_ONLY"
	switch layout.Binding {
	case 1:
		gutterType = "LEFT_RIGHT"
	case 2:
		gutterType = "TOP_BOTTOM"
	}
	return pagePrXML(layout.Page, layout.Gutter, gutterType)
}

func writeHWPPreview(b *strings.Builder, paras []*hwp.Paragraph) {
	for _, p := range paras {
		if text := cleanHWPText(p.Text); text != "" {
			b.WriteString(text)
			b.WriteString("\r\n")
		}
		for _, table := range p.Tables {
			if table.Caption.Before() {
				writeHWPPreview(b, table.Caption.Paragraphs)
			}
			for _, cell := range table.Cells {
				writeHWPPreview(b, cell.Paragraphs)
			}
			if !table.Caption.Before() {
				writeHWPPreview(b, table.Caption.Paragraphs)
			}
		}
	}
}

type hwpSectionTextLayout struct {
	tabStop   uint32
	outlineID int
}

func buildHWPToHWPXSection(paras []*hwp.Paragraph, pagePr string, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, layout hwpSectionTextLayout, warnings *[]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<hs:sec xmlns:ha="http://www.hancom.co.kr/hwpml/2011/app" xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph" xmlns:hp10="http://www.hancom.co.kr/hwpml/2016/paragraph" xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section" xmlns:hc="http://www.hancom.co.kr/hwpml/2011/core" xmlns:hh="http://www.hancom.co.kr/hwpml/2011/head">` + "\n")

	secPrRun := `<hp:run charPrIDRef="0"><hp:secPr id="" textDirection="HORIZONTAL" spaceColumns="1134" tabStop="8000" tabStopVal="4000" tabStopUnit="HWPUNIT" outlineShapeIDRef="0" memoShapeIDRef="0" textVerticalWidthHead="0" masterPageCnt="0"><hp:grid lineGrid="0" charGrid="0" wonggojiFormat="0"/><hp:startNum pageStartsOn="BOTH" page="0" pic="0" tbl="0" equation="0"/><hp:visibility hideFirstHeader="0" hideFirstFooter="0" hideFirstMasterPage="0" border="SHOW_ALL" fill="SHOW_ALL" hideFirstPageNum="0" hideFirstEmptyLine="0" showLineNumber="0"/><hp:lineNumberShape restartType="0" countBy="0" distance="0" startNumber="0"/>` + pagePr + `<hp:footNotePr><hp:autoNumFormat type="DIGIT" userChar="" prefixChar="" suffixChar=")" supscript="0"/><hp:noteLine length="-1" type="SOLID" width="0.12 mm" color="#000000"/><hp:noteSpacing betweenNotes="283" belowLine="567" aboveLine="850"/><hp:numbering type="CONTINUOUS" newNum="1"/><hp:placement place="EACH_COLUMN" beneathText="0"/></hp:footNotePr><hp:endNotePr><hp:autoNumFormat type="DIGIT" userChar="" prefixChar="" suffixChar=")" supscript="0"/><hp:noteLine length="0" type="SOLID" width="0.12 mm" color="#000000"/><hp:noteSpacing betweenNotes="0" belowLine="567" aboveLine="850"/><hp:numbering type="CONTINUOUS" newNum="1"/><hp:placement place="END_OF_DOCUMENT" beneathText="0"/></hp:endNotePr><hp:pageBorderFill type="BOTH" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill><hp:pageBorderFill type="EVEN" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill><hp:pageBorderFill type="ODD" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill></hp:secPr><hp:ctrl><hp:colPr id="" type="NEWSPAPER" layout="LEFT" colCount="1" sameSz="1" sameGap="0"/></hp:ctrl></hp:run>`

	if layout.tabStop != 0 {
		secPrRun = strings.Replace(secPrRun, `tabStop="8000" tabStopVal="4000"`,
			fmt.Sprintf(`tabStop="%d" tabStopVal="%d"`, layout.tabStop, layout.tabStop/2), 1)
	}
	if layout.outlineID != 0 {
		secPrRun = strings.Replace(secPrRun, `outlineShapeIDRef="0"`, fmt.Sprintf(`outlineShapeIDRef="%d"`, layout.outlineID), 1)
	}
	nextID := 1
	if len(paras) == 0 {
		fmt.Fprintf(&b, `  <hp:p id="1" paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0">%s<hp:run charPrIDRef="0"><hp:t/></hp:run></hp:p>`+"\n", secPrRun)
	} else {
		writeHWPParasXML(&b, paras, styles, binMap, docCompressed, reg, binItems, &nextID, secPrRun, warnings)
	}
	b.WriteString(`</hs:sec>` + "\n")
	return b.String()
}

func writeHWPParasXML(b *strings.Builder, paras []*hwp.Paragraph, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, firstPrefix string, warnings *[]string) {
	prefix := firstPrefix
	for _, p := range paras {
		pid := *nextID
		*nextID++
		paraPrID := hwpParaPrID(styles, p.Header.ParaShapeID, reg)
		styleID := hwpRef(reg.hwpLayout.styles, int(p.Header.StyleID))
		fmt.Fprintf(b, `  <hp:p id="%d" paraPrIDRef="%d" styleIDRef="%d" pageBreak="%d" columnBreak="%d" merged="0">%s`,
			pid, paraPrID, styleID, (p.Header.BreakType>>2)&1, (p.Header.BreakType>>3)&1, prefix)
		initial := prefix != ""
		prefix = ""

		units := utf16.Encode([]rune(p.Text))
		spans := hwpCharSpans(p, styles, reg)
		objs := hwpObjects(p, len(units), styles, binMap, docCompressed, initial, warnings)
		tabs := hwpTabs(p.Controls)

		// Cut the text at every character-shape boundary and object anchor so
		// that tables and pictures sit between the characters they sit
		// between in the source.
		cuts := []int{0, len(units)}
		for _, s := range spans {
			cuts = append(cuts, min(s.start, len(units)))
		}
		for _, o := range objs {
			cuts = append(cuts, min(max(o.pos, 0), len(units)))
		}
		sort.Ints(cuts)
		charAt := func(pos int) int {
			id := 0
			for _, s := range spans {
				if s.start <= pos {
					id = s.charID
				}
			}
			return id
		}
		wrote := false
		oi := 0
		for ci, at := range cuts {
			for oi < len(objs) && objs[oi].pos <= at {
				writeHWPObjectXML(b, objs[oi], pid, charAt(objs[oi].pos), styles, binMap, docCompressed, reg, binItems, nextID, warnings)
				oi++
				wrote = true
			}
			if ci+1 >= len(cuts) || cuts[ci+1] <= at {
				continue
			}
			seg := hwpTextXML(units[at:cuts[ci+1]], at, tabs)
			if seg == "" {
				continue
			}
			fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charAt(at), seg)
			wrote = true
		}
		for ; oi < len(objs); oi++ {
			writeHWPObjectXML(b, objs[oi], pid, charAt(objs[oi].pos), styles, binMap, docCompressed, reg, binItems, nextID, warnings)
			wrote = true
		}
		if !wrote {
			// An empty paragraph keeps its character shape: its line height
			// depends on the font size.
			fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t/></hp:run>`, charAt(0))
		}
		b.WriteString(buildHWPParaLineSegsXML(p, len(units), len(tabs), len(objs), initial))
		b.WriteString("</hp:p>\n")
	}
}

// hwpCharSpan is where a character shape starts in Paragraph.Text.
type hwpCharSpan struct {
	start, charID int
}

// hwpCharSpans maps PARA_CHAR_SHAPE runs onto Paragraph.Text offsets. The
// runs count control characters that Paragraph.Text drops, so every position
// goes through hwp.TextPos. CHAR_SHAPE 0 is a real shape, not "no style".
func hwpCharSpans(p *hwp.Paragraph, styles hwp.DocStyles, reg *styleRegistry) []hwpCharSpan {
	spans := make([]hwpCharSpan, 0, len(p.CharShapes))
	for _, run := range p.CharShapes {
		spans = append(spans, hwpCharSpan{
			start:  max(hwp.TextPos(p.Controls, int(run.Pos)), 0),
			charID: hwpCharPrID(styles, run.ShapeID, reg),
		})
	}
	return spans
}

// hwpObject is a table, picture or page control anchored at a Paragraph.Text
// offset. ctrl is the inner XML of an hp:ctrl element.
type hwpObject struct {
	pos   int
	table *hwp.Table
	pic   *hwp.Picture
	img   *docir.Image
	ctrl  string
	note  *hwp.Note
	box   *hwp.TextBox
	line  *hwp.LineShape
	part  *hwp.HeaderFooter
}

func appendWarning(warnings *[]string, msg string) {
	if warnings != nil && msg != "" {
		*warnings = append(*warnings, msg)
	}
}

func unsupportedGSOWarning(r *hwp.Record) string {
	var hasContainer, hasPic bool
	var shapeTag uint16
	hwp.Walk(r.Children, func(c *hwp.Record) {
		switch c.Tag {
		case hwp.TagShapeContainer:
			hasContainer = true
		case hwp.TagShapePicture:
			hasPic = true
		case hwp.TagShapeEllipse, hwp.TagShapeArc, hwp.TagShapePolygon, hwp.TagShapeCurve,
			hwp.TagShapeOLE, hwp.TagShapeTextArt, hwp.TagShapeRectangle,
			hwp.TagChartData, hwp.TagVideoData, hwp.TagShapeUnknown:
			if shapeTag == 0 {
				shapeTag = c.Tag
			}
		}
	})
	if hasContainer {
		return "hwpx: skipped grouped shape container (SHAPE_COMPONENT_CONTAINER)"
	}
	if shapeTag != 0 {
		return fmt.Sprintf("hwpx: skipped unsupported drawing shape (%s)", hwp.TagName(shapeTag))
	}
	if hasPic {
		return "hwpx: skipped picture with unresolved BinData"
	}
	return "hwpx: skipped unsupported drawing object (gso)"
}

// hwpObjects returns the objects and layout controls of p with their anchors. Each
// extended control in the text has one CTRL_HEADER child, in the same order.
// Pictures come only from the paragraph's own drawing objects ("gso "), not
// from a header, footer or other control that carries its own paragraphs.
func hwpObjects(p *hwp.Paragraph, textLen int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed, initial bool, warnings *[]string) []hwpObject {
	var anchors []int
	for _, c := range p.Controls {
		if c.Extended() {
			anchors = append(anchors, hwp.TextPos(p.Controls, c.Pos))
		}
	}
	var objs []hwpObject
	ti, ci := 0, 0
	var children []*hwp.Record
	if p.Record != nil {
		children = p.Record.Children
	}
	for _, r := range children {
		if r.Tag != hwp.TagCtrlHeader {
			continue
		}
		pos := textLen
		if ci < len(anchors) {
			pos = anchors[ci]
		}
		ci++
		switch id := hwp.CtrlID(r.Data); id {
		case "tbl ":
			if ti < len(p.Tables) {
				objs = append(objs, hwpObject{pos: pos, table: p.Tables[ti]})
				ti++
			}
		case "atno":
			if number, ok := hwp.DecodeAutoNumber(r.Data); ok {
				objs = append(objs, hwpObject{pos: pos, ctrl: autoNumberXML(number)})
			}
		case "gso ":
			if box, ok := hwp.DecodeRectTextBox(r); ok {
				objs = append(objs, hwpObject{pos: pos, box: &box})
				continue
			}
			if line, ok := hwp.DecodeLineShape(r); ok {
				objs = append(objs, hwpObject{pos: pos, line: &line})
				continue
			}
			if pic, ok := hwp.DecodePicture(r, styles, binMap, docCompressed); ok && pic.Image != nil && len(pic.Image.Data) > 0 {
				objs = append(objs, hwpObject{pos: pos, pic: &pic})
				continue
			}
			for _, img := range hwp.ExtractDirectImages(&hwp.Record{Children: []*hwp.Record{r}}, styles, binMap, docCompressed) {
				if len(img.Data) > 0 {
					objs = append(objs, hwpObject{pos: pos, img: img})
				}
			}
			appendWarning(warnings, unsupportedGSOWarning(r))
		case "fn  ", "en  ":
			if note, ok := hwp.DecodeNote(r); ok {
				objs = append(objs, hwpObject{pos: pos, note: &note})
			}
		case "head", "foot":
			if part, ok := hwp.DecodeHeaderFooter(r); ok {
				objs = append(objs, hwpObject{pos: pos, part: &part})
			}
		case "cold":
			if cd, ok := hwp.ParseColDef(r.Data); ok {
				if initial && pos == 0 && cd.Count == 1 && cd.Gap == 0 && cd.Kind == 0 && cd.Direction == 0 {
					continue
				}
				objs = append(objs, hwpObject{pos: pos, ctrl: buildColPrXML(cd, 0)})
			}
		case "pgnp":
			if pn, ok := hwp.DecodePageNum(r.Data); ok {
				objs = append(objs, hwpObject{pos: pos, ctrl: pageNumXML(pn)})
			}
		case "pghd":
			if ph, ok := hwp.DecodePageHiding(r.Data); ok {
				objs = append(objs, hwpObject{pos: pos, ctrl: pageHidingXML(ph)})
			}
		case "nwno":
			if nn, ok := hwp.DecodeNewNumber(r.Data); ok {
				objs = append(objs, hwpObject{pos: pos, ctrl: newNumberXML(nn)})
			}
		case "eqed", "form", "memo", "tcps", "dutl":
			appendWarning(warnings, fmt.Sprintf("hwpx: skipped unsupported control (%s)", id))
		}
	}
	for ; ti < len(p.Tables); ti++ {
		objs = append(objs, hwpObject{pos: textLen, table: p.Tables[ti]})
	}
	sort.SliceStable(objs, func(i, j int) bool { return objs[i].pos < objs[j].pos })
	return objs
}

func writeHWPObjectXML(b *strings.Builder, o hwpObject, pid, charID int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, warnings *[]string) {
	fmt.Fprintf(b, `<hp:run charPrIDRef="%d">`, charID)
	if o.ctrl != "" {
		fmt.Fprintf(b, `<hp:ctrl>%s</hp:ctrl></hp:run>`, o.ctrl)
		return
	}
	if o.note != nil {
		id := *nextID
		*nextID++
		b.WriteString(buildNoteXML(*o.note, id, styles, binMap, docCompressed, reg, binItems, nextID, warnings))
	} else if o.box != nil {
		id := *nextID
		*nextID++
		b.WriteString(buildTextBoxXML(*o.box, id, styles, binMap, docCompressed, reg, binItems, nextID, warnings))
	} else if o.line != nil {
		id := *nextID
		*nextID++
		b.WriteString(buildLineShapeXML(*o.line, id))
	} else if o.part != nil {
		id := *nextID
		*nextID++
		b.WriteString(buildHeaderFooterXML(*o.part, id, styles, binMap, docCompressed, reg, binItems, nextID, warnings))
	} else if o.table != nil {
		tid := *nextID
		*nextID++
		writeHWPTableXML(b, o.table, tid, styles, binMap, docCompressed, reg, binItems, nextID, warnings)
	} else if o.pic != nil {
		img := o.pic.Image
		id := fmt.Sprintf("image%d", len(*binItems)+1)
		ext := img.Format
		if ext == "" {
			ext = "png"
		}
		*binItems = append(*binItems, binItem{
			id:        id,
			href:      fmt.Sprintf("BinData/%s.%s", id, ext),
			ext:       ext,
			mediaType: imageMediaType(ext),
			data:      img.Data,
		})
		b.WriteString(buildPictureXML(*o.pic, id, pid))
	} else {
		img := o.img
		id := fmt.Sprintf("image%d", len(*binItems)+1)
		ext := img.Format
		if ext == "" {
			ext = "png"
		}
		*binItems = append(*binItems, binItem{
			id:        id,
			href:      fmt.Sprintf("BinData/%s.%s", id, ext),
			ext:       ext,
			mediaType: imageMediaType(ext),
			data:      img.Data,
		})
		w, h := img.Width, img.Height
		if w == 0 {
			w = 14173
		}
		if h == 0 {
			h = 4000
		}
		writePicXML(b, id, pid, w, h)
	}
	b.WriteString(`<hp:t/></hp:run>`)
}

// hwpParaPrID registers the paraPr of PARA_SHAPE id: alignment, margins,
// first-line indent, paragraph spacing, wrapping, tab stops and heading.
func hwpParaPrID(styles hwp.DocStyles, id uint16, reg *styleRegistry) int {
	ps, ok := styles.ParaShapeByID(id)
	if !ok {
		return 0
	}
	spec := paraSpec{
		align:     strings.ToUpper(ps.Align),
		lineType:  hwpLineType(ps.LineType),
		lineValue: ps.LineSpacing,
		left:      int(ps.Left),
		right:     int(ps.Right),
		indent:    int(ps.Indent),
		prev:      int(ps.Prev),
		next:      int(ps.Next),
		tabID:     hwpRef(reg.hwpLayout.tabs, int(ps.TabID)),
		level:     int(ps.HeadLevel),
	}
	switch ps.BreakLatin {
	case 1:
		spec.breakLatin = "HYPHENATION"
	case 2:
		spec.breakLatin = "BREAK_WORD"
	}
	// Hancom's HWPX names for Hangul wrapping are reversed: a set HWP
	// character-break bit exports as KEEP_WORD.
	if !ps.BreakHangul {
		spec.breakHangul = "BREAK_WORD"
	}
	switch ps.LineWrap {
	case 1:
		spec.lineWrap = "SQUEEZE"
	case 2:
		spec.lineWrap = "KEEP"
	}
	switch ps.HeadType {
	case 1:
		spec.heading = "OUTLINE"
		spec.headID = hwpRef(reg.hwpLayout.numberings, int(ps.HeadID))
	case 2:
		spec.heading = "NUMBER"
		spec.headID = hwpRef(reg.hwpLayout.numberings, int(ps.HeadID))
	case 3:
		if ch, ok := styles.BulletByID(ps.HeadID); ok {
			spec.heading = "BULLET"
			spec.headID = reg.registerBullet(ch)
		}
	}
	return reg.registerParaSpec(spec)
}

func hwpLineType(t uint8) string {
	switch t {
	case 1:
		return "FIXED"
	case 2:
		return "BETWEEN_LINES"
	case 3:
		return "AT_LEAST"
	default:
		return "PERCENT"
	}
}

func writeHWPTableXML(b *strings.Builder, tab *hwp.Table, tblID int, styles hwp.DocStyles, binMap map[string][]byte, docCompressed bool, reg *styleRegistry, binItems *[]binItem, nextID *int, warnings *[]string) {
	rows := int(tab.Rows)
	cols := int(tab.Cols)
	if rows <= 0 {
		rows = 1
	}
	if cols <= 0 {
		cols = 1
	}

	totalW := uint64(0)
	totalH := uint64(0)
	rowH := make([]uint32, rows)
	for _, c := range tab.Cells {
		if int(c.Row) == 0 {
			totalW += uint64(c.Width)
		}
		if int(c.Row) < rows && c.RowSpan <= 1 {
			rowH[c.Row] = max(rowH[c.Row], c.Height)
		}
	}
	for r := range rowH {
		if rowH[r] == 0 {
			rowH[r] = 2000
		}
		totalH += uint64(rowH[r])
	}
	if totalW == 0 {
		totalW = 42520
	}
	placement := tab.Placement

	tblBF := 2
	if bf, ok := styles.BorderFillByID(tab.BorderFill); ok {
		tblBF = registerHWPBorderFill(reg, bf)
	}
	pageBreak := "NONE"
	switch tab.Attrs & 3 {
	case 1, 3:
		pageBreak = "TABLE"
	case 2:
		pageBreak = "CELL"
	}
	attrs := placement.Attrs
	if !placement.Present {
		// Some producers omit the common attributes. Keep the inline defaults.
		attrs = 1 | 2<<3 | 2<<8 | 1<<13 | 4<<15 | 2<<18 | 1<<21
	}
	// HWP writers use 0–3 for square, top/bottom, behind and in front.
	wrap := hwpEnum((attrs>>21)&7, "TOP_AND_BOTTOM", "SQUARE", "TOP_AND_BOTTOM", "BEHIND_TEXT", "IN_FRONT_OF_TEXT")
	flow := [...]string{"BOTH_SIDES", "LEFT_ONLY", "RIGHT_ONLY", "LARGEST_ONLY"}
	fmt.Fprintf(b, `<hp:tbl id="%d" zOrder="%d" numberingType="TABLE" textWrap="%s" textFlow="%s" lock="0" dropcapstyle="None" pageBreak="%s" repeatHeader="%d" rowCnt="%d" colCnt="%d" cellSpacing="%d" borderFillIDRef="%d" noAdjust="%d">`,
		1000+tblID, placement.ZOrder, wrap, flow[(attrs>>24)&3], pageBreak, (tab.Attrs>>2)&1, rows, cols, tab.CellSpacing, tblBF, (tab.Attrs>>3)&1)
	writeHWPTablePlacement(b, placement, attrs, totalW, totalH)
	om, pad := tab.OutMargin, tab.Padding
	fmt.Fprintf(b, `<hp:outMargin left="%d" right="%d" top="%d" bottom="%d"/>`, om[0], om[1], om[2], om[3])
	caption := tab.Caption
	if len(caption.Paragraphs) > 0 {
		side := [...]string{"LEFT", "RIGHT", "TOP", "BOTTOM"}
		fmt.Fprintf(b, `<hp:caption side="%s" fullSz="%d" width="%d" gap="%d" lastWidth="%d">`,
			side[caption.Dir&3], caption.FullSize, caption.Width, caption.Gap, caption.LastWidth)
		writeHWPSubListStart(b, caption.ListAttrs)
		writeHWPParasXML(b, caption.Paragraphs, styles, binMap, docCompressed, reg, binItems, nextID, "", warnings)
		b.WriteString(`</hp:subList></hp:caption>`)
	}
	fmt.Fprintf(b, `<hp:inMargin left="%d" right="%d" top="%d" bottom="%d"/>`, pad[0], pad[1], pad[2], pad[3])

	byRow := make([][]*hwp.Cell, rows)
	for _, c := range tab.Cells {
		if int(c.Row) < rows {
			byRow[c.Row] = append(byRow[c.Row], c)
		}
	}
	for r := 0; r < rows; r++ {
		b.WriteString("<hp:tr>")
		for _, c := range byRow[r] {
			cs, rs := max(c.ColSpan, 1), max(c.RowSpan, 1)
			bfID := 2
			if bf, ok := styles.BorderFillByID(c.BorderFillID); ok {
				bfID = registerHWPBorderFill(reg, bf)
			}

			fmt.Fprintf(b, `<hp:tc name="" header="%d" hasMargin="%d" protect="%d" editable="%d" dirty="0" borderFillIDRef="%d">`,
				(c.Flags>>2)&1, c.Flags&1, (c.Flags>>1)&1, (c.Flags>>3)&1, bfID)
			writeHWPSubListStart(b, c.Attrs)
			if len(c.Paragraphs) == 0 {
				fmt.Fprintf(b, `<hp:p id="%d" paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0"><hp:run charPrIDRef="0"><hp:t/></hp:run></hp:p>`, *nextID)
				*nextID++
			} else {
				writeHWPParasXML(b, c.Paragraphs, styles, binMap, docCompressed, reg, binItems, nextID, "", warnings)
			}
			b.WriteString(`</hp:subList>`)
			fmt.Fprintf(b, `<hp:cellAddr colAddr="%d" rowAddr="%d"/>`, c.Col, c.Row)
			fmt.Fprintf(b, `<hp:cellSpan colSpan="%d" rowSpan="%d"/>`, cs, rs)
			fmt.Fprintf(b, `<hp:cellSz width="%d" height="%d"/>`, c.Width, c.Height)
			fmt.Fprintf(b, `<hp:cellMargin left="%d" right="%d" top="%d" bottom="%d"/>`, c.Margins[0], c.Margins[1], c.Margins[2], c.Margins[3])
			b.WriteString("</hp:tc>")
		}
		b.WriteString("</hp:tr>")
	}
	b.WriteString("</hp:tbl>")
}

func writeHWPTablePlacement(b *strings.Builder, placement hwp.ObjectPlacement, attrs uint32, width, height uint64) {
	widthRef := hwpEnum((attrs>>15)&7, "ABSOLUTE", "PAPER", "PAGE", "COLUMN", "PARA", "ABSOLUTE")
	heightRef := hwpEnum((attrs>>18)&3, "ABSOLUTE", "PAPER", "PAGE", "ABSOLUTE")
	if placement.Width != 0 {
		width = uint64(placement.Width)
	} else {
		widthRef = "ABSOLUTE"
	}
	if placement.Height != 0 {
		height = uint64(placement.Height)
	} else {
		heightRef = "ABSOLUTE"
	}
	fmt.Fprintf(b, `<hp:sz width="%d" widthRelTo="%s" height="%d" heightRelTo="%s" protect="%d"/>`,
		width, widthRef, height, heightRef, (attrs>>20)&1)
	vertRel := hwpEnum((attrs>>3)&3, "PARA", "PAPER", "PAGE", "PARA")
	horzRel := [...]string{"PAPER", "PAGE", "COLUMN", "PARA"}
	vertAlign := hwpEnum((attrs>>5)&7, "TOP", "TOP", "CENTER", "BOTTOM", "INSIDE", "OUTSIDE")
	horzAlign := hwpEnum((attrs>>10)&7, "LEFT", "LEFT", "CENTER", "RIGHT", "INSIDE", "OUTSIDE")
	fmt.Fprintf(b, `<hp:pos treatAsChar="%d" affectLSpacing="%d" flowWithText="%d" allowOverlap="%d" holdAnchorAndSO="0" vertRelTo="%s" horzRelTo="%s" vertAlign="%s" horzAlign="%s" vertOffset="%d" horzOffset="%d"/>`,
		attrs&1, (attrs>>2)&1, (attrs>>13)&1, (attrs>>14)&1, vertRel, horzRel[(attrs>>8)&3], vertAlign, horzAlign, placement.VertOffset, placement.HorzOffset)
}

func writeHWPSubListStart(b *strings.Builder, attrs uint32) {
	// HWP stores the sublist formatting in the upper half of the attribute word.
	dir := hwpEnum((attrs>>16)&7, "HORIZONTAL", "HORIZONTAL", "VERTICAL")
	wrap := hwpEnum((attrs>>19)&3, "BREAK", "BREAK", "SQUEEZE", "KEEP")
	align := hwpEnum((attrs>>21)&3, "TOP", "TOP", "CENTER", "BOTTOM")
	fmt.Fprintf(b, `<hp:subList id="" textDirection="%s" lineWrap="%s" vertAlign="%s" linkListIDRef="0" linkListNextIDRef="0" textWidth="0" textHeight="0" hasTextRef="0" hasNumRef="0">`, dir, wrap, align)
}

func hwpEnum(index uint32, fallback string, values ...string) string {
	if index < uint32(len(values)) {
		return values[index]
	}
	return fallback
}

func autoNumberXML(number hwp.AutoNumber) string {
	format := hwpEnum(number.Format, "DIGIT", "DIGIT", "CIRCLED_DIGIT", "ROMAN_CAPITAL", "ROMAN_SMALL",
		"LATIN_CAPITAL", "LATIN_SMALL", "CIRCLED_LATIN_CAPITAL", "CIRCLED_LATIN_SMALL",
		"HANGUL_SYLLABLE", "CIRCLED_HANGUL_SYLLABLE", "HANGUL_JAMO", "CIRCLED_HANGUL_JAMO",
		"HANGUL_PHONETIC", "IDEOGRAPH", "CIRCLED_IDEOGRAPH", "DECAGON_CIRCLE", "DECAGON_CIRCLE_HANJA")
	char := func(r rune) string {
		if r < 32 || r >= 0xD800 && r <= 0xDFFF || r >= 0xFFFE {
			return ""
		}
		return docir.EscapeXML(string(r))
	}
	kind := hwpEnum(number.Kind, "TABLE", "PAGE", "FOOTNOTE", "ENDNOTE", "PICTURE", "TABLE")
	return fmt.Sprintf(`<hp:autoNum num="%d" numType="%s"><hp:autoNumFormat type="%s" userChar="%s" prefixChar="%s" suffixChar="%s" supscript="%d"/></hp:autoNum>`,
		number.Number, kind, format, char(number.User), char(number.Prefix), char(number.Suffix), number.Superscript)
}

// cleanHWPText drops carriage returns and control characters but keeps every
// space, tab and line break: spaces at a character-shape boundary are text.
func cleanHWPText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 32 && r != '\t' && r != '\n' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hwpTabs maps each inline tab onto its position after removed controls.
func hwpTabs(controls []hwp.Control) map[int][6]uint16 {
	var tabs map[int][6]uint16
	for _, c := range controls {
		if c.Code == hwp.CtrlTab {
			if tabs == nil {
				tabs = make(map[int][6]uint16)
			}
			tabs[hwp.TextPos(controls, c.Pos)] = c.Info
		}
	}
	return tabs
}

func hwpTextXML(units []uint16, start int, tabs map[int][6]uint16) string {
	var out strings.Builder
	from := 0
	for i, u := range units {
		if u != '\t' {
			continue
		}
		out.WriteString(textXML(cleanHWPText(string(utf16.Decode(units[from:i])))))
		info := tabs[start+i]
		width := uint32(info[0]) | uint32(info[1])<<16
		fmt.Fprintf(&out, `<hp:tab width="%d" leader="%d" type="%d"/>`, width, byte(info[2]), info[2]>>8)
		from = i + 1
	}
	out.WriteString(textXML(cleanHWPText(string(utf16.Decode(units[from:])))))
	return out.String()
}

func registerHWPBorderFill(reg *styleRegistry, bf hwp.BorderFill) int {
	spec := customBorderFillKey{bgColor: bf.BgColor}
	for i, sd := range bf.Sides {
		spec.sides[i] = borderSideSpec{typ: hwpBorderType(sd.Type), width: hwpBorderWidth(sd.Width), color: sd.Color}
	}
	if bf.HatchColor != "" {
		spec.hatchColor = bf.HatchColor
		spec.hatchStyle = hwpEnum(uint32(bf.HatchType), "", "HORIZONTAL", "VERTICAL", "SLASH", "BACK_SLASH", "CROSS", "CROSS_DIAGONAL")
	}
	return reg.registerBorderFillSpec(spec)
}

func hwpBorderType(t uint8) string {
	return hwpEnum(uint32(t), "SOLID", "NONE", "SOLID", "DASH", "DOT", "DASH_DOT",
		"DASH_DOT_DOT", "LONG_DASH", "CIRCLE", "DOUBLE_SLIM", "SLIM_THICK", "THICK_SLIM",
		"SLIM_THICK_SLIM", "WAVE", "DOUBLEWAVE", "THICK3D", "THICKREV3D", "3D", "REV3D")
}

func hwpBorderWidth(w uint8) string {
	widths := [...]string{
		"0.1 mm", "0.12 mm", "0.15 mm", "0.2 mm", "0.25 mm", "0.3 mm",
		"0.4 mm", "0.5 mm", "0.6 mm", "0.7 mm", "1.0 mm", "1.5 mm",
		"2.0 mm", "3.0 mm", "4.0 mm", "5.0 mm",
	}
	if int(w) < len(widths) {
		return widths[w]
	}
	return "0.12 mm"
}

// pageNumXML writes an hp:pageNum for a "pgnp" control.
func pageNumXML(pn hwp.PageNum) string {
	pos := [...]string{"NONE", "TOP_LEFT", "TOP_CENTER", "TOP_RIGHT", "BOTTOM_LEFT", "BOTTOM_CENTER", "BOTTOM_RIGHT", "OUTSIDE_TOP", "OUTSIDE_BOTTOM", "INSIDE_TOP", "INSIDE_BOTTOM"}
	format := [...]string{"DIGIT", "CIRCLED_DIGIT", "ROMAN_CAPITAL", "ROMAN_SMALL", "LATIN_CAPITAL", "LATIN_SMALL"}
	p, f := "BOTTOM_CENTER", "DIGIT"
	if int(pn.Pos) < len(pos) {
		p = pos[pn.Pos]
	}
	if int(pn.Format) < len(format) {
		f = format[pn.Format]
	}
	side := ""
	if pn.Side >= 32 {
		side = docir.EscapeXML(string(pn.Side))
	}
	return fmt.Sprintf(`<hp:pageNum pos="%s" formatType="%s" sideChar="%s"/>`, p, f, side)
}

// newNumberXML writes an hp:newNum for a "nwno" control.
func newNumberXML(nn hwp.NewNumber) string {
	kind := hwpEnum(nn.Kind, "PAGE", "PAGE", "FOOTNOTE", "ENDNOTE", "PICTURE", "TABLE", "EQUATION")
	return fmt.Sprintf(`<hp:newNum num="%d" numType="%s"/>`, nn.Number, kind)
}

// pageHidingXML writes an hp:pageHiding for a "pghd" control.
func pageHidingXML(ph hwp.PageHiding) string {
	bit := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	return fmt.Sprintf(`<hp:pageHiding hideHeader="%d" hideFooter="%d" hideMasterPage="%d" hideBorder="%d" hideFill="%d" hidePageNum="%d"/>`,
		bit(ph.Header), bit(ph.Footer), bit(ph.MasterPage), bit(ph.Border), bit(ph.Fill), bit(ph.PageNum))
}
