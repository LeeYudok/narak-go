package hwpx

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	"narak/internal/docir"
)

//go:embed template_header.xml
var headerXML []byte

// Codec implements docir.Codec for OWPML (.hwpx) documents.
type Codec struct{}

func (Codec) Format() string { return "hwpx" }

// Encode serializes a Document IR into a deterministic OWPML .hwpx archive.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	if len(nd.Sections) == 0 {
		nd.Sections = []docir.Section{{Name: "section0"}}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	reg := newStyleRegistry()
	reg.registerTabs(nd.Tabs)
	reg.registerNumberings(nd.Numberings)
	reg.registerBullets(nd.Bullets)
	var binItems []binItem
	sectionXMLs := make([]string, len(nd.Sections))
	for i, sec := range nd.Sections {
		sectionXMLs[i] = buildSectionXML(sec, reg, &binItems)
	}

	// 1. mimetype and version.xml stored uncompressed per Hancom HWPX layout.
	if err := docir.AddZipEntry(zw, "mimetype", zip.Store, []byte("application/hwp+zip")); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "version.xml", zip.Store, []byte(versionXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "Contents/header.xml", zip.Deflate, buildHeaderXML(reg, len(sectionXMLs))); err != nil {
		return nil, err
	}
	for i, secXML := range sectionXMLs {
		name := fmt.Sprintf("Contents/section%d.xml", i)
		if err := docir.AddZipEntry(zw, name, zip.Deflate, []byte(secXML)); err != nil {
			return nil, err
		}
	}
	for _, bi := range binItems {
		if err := docir.AddZipEntry(zw, bi.href, zip.Deflate, bi.data); err != nil {
			return nil, err
		}
	}
	if err := docir.AddZipEntry(zw, "Preview/PrvText.txt", zip.Deflate, []byte("")); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "settings.xml", zip.Deflate, []byte(settingsXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "META-INF/container.xml", zip.Deflate, []byte(containerXML)); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "Contents/content.hpf", zip.Deflate, []byte(buildContentHPF(len(nd.Sections), binItems))); err != nil {
		return nil, err
	}
	if err := docir.AddZipEntry(zw, "META-INF/manifest.xml", zip.Deflate, []byte(manifestXML)); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close hwpx zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode parses an .hwpx byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	doc, _, err := DecodeWithWarnings(b)
	return doc, err
}

// DecodeWithWarnings decodes like Codec.Decode and also returns what it had
// to skip: unreadable BinData entries and page-setting values that are not
// numbers. Each warning is one short English line naming the item. The
// docir.Document is identical to the one Decode returns.
func DecodeWithWarnings(b []byte) (*docir.Document, []string, error) {
	var warnings []string
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, warnings, fmt.Errorf("open hwpx zip: %w", err)
	}
	if err := checkZipEntryCount(zr, MaxZipEntries); err != nil {
		return nil, warnings, err
	}

	var totalBytes int64

	var secFiles []*zip.File
	binMap := map[string]binItem{}
	refs := decodeRefs{}
	for _, zf := range zr.File {
		if isSectionEntry(zf.Name) {
			secFiles = append(secFiles, zf)
		} else if zf.Name == "Contents/header.xml" {
			hr, herr := readHeaderRefs(zf)
			if herr != nil {
				warnings = append(warnings, fmt.Sprintf("hwpx: %s: %v", zf.Name, herr))
			}
			refs.styleNames, refs.styleChar, refs.stylePara = hr.styleNames, hr.styleChar, hr.stylePara
			refs.charStyles, refs.paraStyles, refs.borderFills = hr.charStyles, hr.paraStyles, hr.borderFills
			refs.numberings, refs.bullets, refs.tabs = hr.numberings, hr.bullets, hr.tabs
		} else if strings.HasPrefix(zf.Name, "BinData/") && !strings.HasSuffix(zf.Name, "/") {
			data, rerr := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
			if rerr != nil {
				if errors.Is(rerr, ErrDecompressLimit) {
					return nil, warnings, rerr
				}
				warnings = append(warnings, fmt.Sprintf("hwpx: %s: read: %v", zf.Name, rerr))
				continue
			}
			totalBytes += int64(len(data))
			if totalBytes > MaxDocDecompressedBytes {
				return nil, warnings, &Error{
					Kind:   KindDecompressLimit,
					Entry:  zf.Name,
					Limit:  MaxDocDecompressedBytes,
					Actual: totalBytes,
				}
			}
			if len(data) == 0 {
				warnings = append(warnings, fmt.Sprintf("hwpx: %s: empty entry", zf.Name))
			} else {
				base := path.Base(zf.Name)
				ext := strings.TrimPrefix(strings.ToLower(path.Ext(base)), ".")
				id := strings.TrimSuffix(base, path.Ext(base))
				binMap[id] = binItem{id: id, href: zf.Name, ext: ext, data: data}
			}
		}
	}
	sort.Slice(secFiles, func(i, j int) bool { return secFiles[i].Name < secFiles[j].Name })
	refs.binMap = binMap

	doc := &docir.Document{
		Sections:   make([]docir.Section, 0, len(secFiles)),
		Numberings: refs.numberings,
		Bullets:    refs.bullets,
		Tabs:       refs.tabs,
	}
	for _, zf := range secFiles {
		sec, err := decodeSectionXML(zf, refs, &warnings)
		if err != nil {
			return nil, warnings, fmt.Errorf("section %s: %w", zf.Name, err)
		}
		doc.Sections = append(doc.Sections, sec)
	}
	return doc.Normalize(), warnings, nil
}

// WriteFile encodes doc as .hwpx and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes an .hwpx file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromMarkdown(md))
}

type binItem struct {
	id        string
	href      string
	ext       string
	mediaType string
	data      []byte
}

func imageMediaType(ext string) string {
	switch strings.ToLower(ext) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "bmp":
		return "image/bmp"
	default:
		return "image/png"
	}
}

func buildContentHPF(sectionCount int, binItems []binItem) string {
	var manifest, spine strings.Builder
	for i := 0; i < sectionCount; i++ {
		fmt.Fprintf(&manifest, `    <opf:item id="section%d" href="Contents/section%d.xml" media-type="application/xml"/>`+"\n", i, i)
		fmt.Fprintf(&spine, `    <opf:itemref idref="section%d" linear="yes"/>`+"\n", i)
	}
	for _, bi := range binItems {
		fmt.Fprintf(&manifest, `    <opf:item id="%s" href="%s" media-type="%s" isEmbeded="1"/>`+"\n", bi.id, bi.href, bi.mediaType)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<opf:package xmlns:opf="http://www.idpf.org/2007/opf/" version="" unique-identifier="" id="">` + "\n" +
		`  <opf:metadata><opf:title/><opf:language>ko</opf:language></opf:metadata>` + "\n" +
		`  <opf:manifest>` + "\n" +
		`    <opf:item id="header" href="Contents/header.xml" media-type="application/xml"/>` + "\n" +
		manifest.String() +
		`  </opf:manifest>` + "\n" +
		`  <opf:spine>` + "\n" +
		`    <opf:itemref idref="header" linear="yes"/>` + "\n" +
		spine.String() +
		`  </opf:spine>` + "\n" +
		`</opf:package>` + "\n"
}

func buildHeaderXML(reg *styleRegistry, sectionCount int) []byte {
	base := bytes.Replace(headerXML, []byte(`secCnt="1"`), []byte(fmt.Sprintf(`secCnt="%d"`, sectionCount)), 1)
	return injectHeaderStyles(base, reg)
}

func buildPagePrXML(pd *docir.PageDef) string {
	w, h := uint32(59528), uint32(84188)
	ml, mr, mt, mb := uint32(8504), uint32(8504), uint32(5668), uint32(4252)
	hm, fm := uint32(4252), uint32(4252)
	landscape := false
	if pd != nil {
		if pd.Width > 0 {
			w = pd.Width
		}
		if pd.Height > 0 {
			h = pd.Height
		}
		if pd.MarginLeft > 0 {
			ml = pd.MarginLeft
		}
		if pd.MarginRight > 0 {
			mr = pd.MarginRight
		}
		if pd.MarginTop > 0 {
			mt = pd.MarginTop
		}
		if pd.MarginBottom > 0 {
			mb = pd.MarginBottom
		}
		if pd.HeaderMargin > 0 {
			hm = pd.HeaderMargin
		}
		if pd.FooterMargin > 0 {
			fm = pd.FooterMargin
		}
		landscape = pd.Landscape
	}
	return pagePrXML(docir.PageDef{
		Width: w, Height: h, Landscape: landscape,
		MarginLeft: ml, MarginRight: mr, MarginTop: mt, MarginBottom: mb,
		HeaderMargin: hm, FooterMargin: fm,
	}, 0, "LEFT_ONLY")
}

func pagePrXML(pd docir.PageDef, gutter uint32, gutterType string) string {
	landscape := "WIDELY"
	if pd.Landscape {
		landscape = "NARROWLY"
	}
	return fmt.Sprintf(`<hp:pagePr landscape="%s" width="%d" height="%d" gutterType="%s"><hp:margin header="%d" footer="%d" gutter="%d" left="%d" right="%d" top="%d" bottom="%d"/></hp:pagePr>`,
		landscape, pd.Width, pd.Height, gutterType, pd.HeaderMargin, pd.FooterMargin, gutter,
		pd.MarginLeft, pd.MarginRight, pd.MarginTop, pd.MarginBottom)
}

func buildSectionXML(sec docir.Section, reg *styleRegistry, binItems *[]binItem) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<hs:sec xmlns:ha="http://www.hancom.co.kr/hwpml/2011/app" xmlns:hp="http://www.hancom.co.kr/hwpml/2011/paragraph" xmlns:hp10="http://www.hancom.co.kr/hwpml/2016/paragraph" xmlns:hs="http://www.hancom.co.kr/hwpml/2011/section" xmlns:hc="http://www.hancom.co.kr/hwpml/2011/core" xmlns:hh="http://www.hancom.co.kr/hwpml/2011/head">` + "\n")

	var ctrlExtras strings.Builder
	hfID := 1
	headers := sec.Headers
	if len(headers) == 0 && sec.Header != "" {
		headers = []docir.HeaderFooter{{ApplyPage: "both", Paragraphs: []docir.Paragraph{{Text: sec.Header}}}}
	}
	for _, hf := range headers {
		writeHeaderFooterXML(&ctrlExtras, "header", hfID, "TOP", hf, reg)
		hfID++
	}
	footers := sec.Footers
	if len(footers) == 0 && sec.Footer != "" {
		footers = []docir.HeaderFooter{{ApplyPage: "both", Paragraphs: []docir.Paragraph{{Text: sec.Footer}}}}
	}
	for _, hf := range footers {
		writeHeaderFooterXML(&ctrlExtras, "footer", hfID, "BOTTOM", hf, reg)
		hfID++
	}
	if sec.PageNum || sec.PageNumDef != nil {
		pos, formatType, sideChar := "BOTTOM_CENTER", "DIGIT", "-"
		if sec.PageNumDef != nil {
			if p := strings.ToUpper(strings.TrimSpace(sec.PageNumDef.Pos)); p != "" {
				pos = p
			}
			if f := strings.ToUpper(strings.TrimSpace(sec.PageNumDef.Format)); f != "" {
				formatType = f
			}
			sideChar = sec.PageNumDef.SideChar
		}
		fmt.Fprintf(&ctrlExtras, `<hp:ctrl><hp:pageNum pos="%s" formatType="%s" sideChar="%s"/></hp:ctrl>`, pos, formatType, docir.EscapeXML(sideChar))
	}
	outlineID := reg.numberingID(sec.OutlineID)
	secCharPr := 0
	if len(sec.Blocks) > 0 && sec.Blocks[0].Paragraph != nil {
		p0 := sec.Blocks[0].Paragraph
		role := paragraphRole(p0)
		cs := p0.CharStyle
		if len(p0.Runs) > 0 {
			cs = p0.Runs[0].CharStyle
		}
		if id := reg.registerChar(cs); id != 0 {
			secCharPr = id
		} else {
			secCharPr = role.charPr
		}
	}
	secPrRun := fmt.Sprintf(`<hp:run charPrIDRef="%d"><hp:secPr id="" textDirection="HORIZONTAL" spaceColumns="1134" tabStop="8000" tabStopVal="4000" tabStopUnit="HWPUNIT" outlineShapeIDRef="%d" memoShapeIDRef="0" textVerticalWidthHead="0" masterPageCnt="0"><hp:grid lineGrid="0" charGrid="0" wonggojiFormat="0"/><hp:startNum pageStartsOn="BOTH" page="0" pic="0" tbl="0" equation="0"/><hp:visibility hideFirstHeader="0" hideFirstFooter="0" hideFirstMasterPage="0" border="SHOW_ALL" fill="SHOW_ALL" hideFirstPageNum="0" hideFirstEmptyLine="0" showLineNumber="0"/><hp:lineNumberShape restartType="0" countBy="0" distance="0" startNumber="0"/>`, secCharPr, outlineID) + buildPagePrXML(sec.PageDef) + `<hp:footNotePr><hp:autoNumFormat type="DIGIT" userChar="" prefixChar="" suffixChar=")" supscript="0"/><hp:noteLine length="-1" type="SOLID" width="0.12 mm" color="#000000"/><hp:noteSpacing betweenNotes="283" belowLine="567" aboveLine="850"/><hp:numbering type="CONTINUOUS" newNum="1"/><hp:placement place="EACH_COLUMN" beneathText="0"/></hp:footNotePr><hp:endNotePr><hp:autoNumFormat type="DIGIT" userChar="" prefixChar="" suffixChar=")" supscript="0"/><hp:noteLine length="0" type="SOLID" width="0.12 mm" color="#000000"/><hp:noteSpacing betweenNotes="0" belowLine="567" aboveLine="850"/><hp:numbering type="CONTINUOUS" newNum="1"/><hp:placement place="END_OF_DOCUMENT" beneathText="0"/></hp:endNotePr><hp:pageBorderFill type="BOTH" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill><hp:pageBorderFill type="EVEN" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill><hp:pageBorderFill type="ODD" borderFillIDRef="1" textBorder="PAPER" headerInside="0" footerInside="0" fillArea="PAPER"><hp:offset left="1417" right="1417" top="1417" bottom="1417"/></hp:pageBorderFill></hp:secPr><hp:ctrl><hp:colPr id="" type="NEWSPAPER" layout="LEFT" colCount="1" sameSz="1" sameGap="0"/></hp:ctrl>` + ctrlExtras.String() + `</hp:run>`

	if len(sec.Blocks) == 0 {
		fmt.Fprintf(&b, `  <hp:p id="1" paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0">%s<hp:run charPrIDRef="0"><hp:t/></hp:run></hp:p>`+"\n", secPrRun)
	} else {
		writeBlocksXML(&b, sec.Blocks, reg, binItems, 1, secPrRun)
	}
	b.WriteString(`</hs:sec>` + "\n")
	return b.String()
}

func writeHeaderFooterXML(b *strings.Builder, tag string, id int, vertAlign string, hf docir.HeaderFooter, reg *styleRegistry) {
	apply := "BOTH"
	switch strings.ToLower(strings.TrimSpace(hf.ApplyPage)) {
	case "even":
		apply = "EVEN"
	case "odd":
		apply = "ODD"
	}
	fmt.Fprintf(b, `<hp:ctrl><hp:%s id="%d" applyPageType="%s"><hp:subList id="" textDirection="HORIZONTAL" lineWrap="BREAK" vertAlign="%s" linkListIDRef="0" linkListNextIDRef="0" textWidth="0" textHeight="0" hasTextRef="0" hasNumRef="0">`, tag, id, apply, vertAlign)
	for i := range hf.Paragraphs {
		p := &hf.Paragraphs[i]
		role := paragraphRole(p)
		fmt.Fprintf(b, `<hp:p id="%d" paraPrIDRef="%d" styleIDRef="%d" pageBreak="0" columnBreak="0" merged="0">`, i, paraPrFor(p, role, reg), role.style)
		writeParaRunsXML(b, p, role, reg)
		b.WriteString(`</hp:p>`)
	}
	fmt.Fprintf(b, `</hp:subList></hp:%s></hp:ctrl>`, tag)
}

func pageHidingRunXML(ph *docir.PageHiding) string {
	if ph == nil {
		return ""
	}
	return fmt.Sprintf(`<hp:run charPrIDRef="0"><hp:ctrl><hp:pageHiding hideHeader="%d" hideFooter="%d" hideMasterPage="%d" hideBorder="%d" hideFill="%d" hidePageNum="%d"/></hp:ctrl></hp:run>`,
		flag(ph.HideHeader), flag(ph.HideFooter), flag(ph.HideMasterPage), flag(ph.HideBorder), flag(ph.HideFill), flag(ph.HidePageNum))
}

func writeBlocksXML(b *strings.Builder, blocks []docir.Block, reg *styleRegistry, binItems *[]binItem, paraID int, firstPrefix string) {
	firstPara := firstPrefix != ""
	openObjPara := false
	closeObjPara := func() {
		if openObjPara {
			b.WriteString("</hp:p>\n")
			paraID++
			openObjPara = false
		}
	}
	for _, blk := range blocks {
		prefix := ""
		if firstPara {
			prefix = firstPrefix
			firstPara = false
		}
		if blk.PageHiding != nil {
			prefix += pageHidingRunXML(blk.PageHiding)
		}
		if blk.Paragraph != nil {
			closeObjPara()
			role := paragraphRole(blk.Paragraph)
			fmt.Fprintf(b, `  <hp:p id="%d" paraPrIDRef="%d" styleIDRef="%d" pageBreak="%d" columnBreak="%d" merged="0">%s`, paraID, paraPrFor(blk.Paragraph, role, reg), role.style, flag(blk.PageBreak), flag(blk.ColumnBreak), prefix)
			writeParaRunsXML(b, blk.Paragraph, role, reg)
			b.WriteString("</hp:p>\n")
			paraID++
		} else if blk.Table != nil {
			canInline := openObjPara && blk.Table.InlineWithPrev && prefix == "" && !blk.PageBreak && !blk.ColumnBreak
			charPr := reg.registerChar(blk.Table.CharStyle)
			if !canInline {
				closeObjPara()
				fmt.Fprintf(b, `  <hp:p id="%d" paraPrIDRef="%d" styleIDRef="0" pageBreak="%d" columnBreak="%d" merged="0">%s`, paraID, reg.registerPara(blk.Table.ParaStyle), flag(blk.PageBreak), flag(blk.ColumnBreak), prefix)
				openObjPara = true
			} else if blk.Table.InlineSep != "" {
				fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charPr, textXML(blk.Table.InlineSep))
			}
			fmt.Fprintf(b, `<hp:run charPrIDRef="%d">`, charPr)
			writeTableXML(b, blk.Table, paraID, reg, binItems)
			b.WriteString(`<hp:t/></hp:run>`)
		} else if blk.Image != nil && len(blk.Image.Data) > 0 {
			idx := len(*binItems) + 1
			id := fmt.Sprintf("image%d", idx)
			ext := blk.Image.Format
			if ext == "" {
				ext = "png"
			}
			*binItems = append(*binItems, binItem{
				id:        id,
				href:      fmt.Sprintf("BinData/%s.%s", id, ext),
				ext:       ext,
				mediaType: imageMediaType(ext),
				data:      blk.Image.Data,
			})
			w, h := blk.Image.Width, blk.Image.Height
			if w == 0 {
				w = 14173 // ~50mm default
			}
			if h == 0 {
				h = 14173
			}
			canInline := openObjPara && blk.Image.InlineWithPrev && prefix == "" && !blk.PageBreak && !blk.ColumnBreak
			charPr := reg.registerChar(blk.Image.CharStyle)
			if !canInline {
				closeObjPara()
				fmt.Fprintf(b, `  <hp:p id="%d" paraPrIDRef="%d" styleIDRef="0" pageBreak="%d" columnBreak="%d" merged="0">%s`, paraID, reg.registerPara(blk.Image.ParaStyle), flag(blk.PageBreak), flag(blk.ColumnBreak), prefix)
				openObjPara = true
			} else if blk.Image.InlineSep != "" {
				fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charPr, textXML(blk.Image.InlineSep))
			}
			fmt.Fprintf(b, `<hp:run charPrIDRef="%d">`, charPr)
			writePicXML(b, id, paraID, w, h)
			b.WriteString(`<hp:t/></hp:run>`)
		}
	}
	closeObjPara()
}

// writeCellContentXML writes the paragraphs, nested tables and pictures of c
// in c.ContentOrder(). A cell without Paragraphs writes its Text as one
// paragraph first, left out when the cell holds only tables or pictures.
func writeCellContentXML(b *strings.Builder, c *docir.Cell, tblID int, reg *styleRegistry, binItems *[]binItem) {
	id := 0
	if len(c.Paragraphs) == 0 && (c.Text != "" || !cellHasObjects(*c)) {
		fmt.Fprintf(b, `<hp:p id="0" paraPrIDRef="0" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0"><hp:run charPrIDRef="0"><hp:t>%s</hp:t></hp:run></hp:p>`, docir.EscapeXML(c.Text))
		id++
	}
	openObjPara := false
	closeObjPara := func() {
		if openObjPara {
			b.WriteString(`</hp:p>`)
			id++
			openObjPara = false
		}
	}
	var pi, ti, ii int
	for _, part := range c.ContentOrder() {
		switch part {
		case docir.CellParagraph:
			if pi < len(c.Paragraphs) {
				closeObjPara()
				cp := &c.Paragraphs[pi]
				role := paragraphRole(cp)
				fmt.Fprintf(b, `<hp:p id="%d" paraPrIDRef="%d" styleIDRef="%d" pageBreak="0" columnBreak="0" merged="0">`, id, paraPrFor(cp, role, reg), role.style)
				writeParaRunsXML(b, cp, role, reg)
				b.WriteString(`</hp:p>`)
				id++
			}
			pi++
		case docir.CellTable:
			if ti < len(c.Tables) && c.Tables[ti] != nil {
				tbl := c.Tables[ti]
				charPr := reg.registerChar(tbl.CharStyle)
				if !openObjPara || !tbl.InlineWithPrev {
					closeObjPara()
					fmt.Fprintf(b, `<hp:p id="%d" paraPrIDRef="%d" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0">`, id, reg.registerPara(tbl.ParaStyle))
					openObjPara = true
				} else if tbl.InlineSep != "" {
					fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charPr, textXML(tbl.InlineSep))
				}
				fmt.Fprintf(b, `<hp:run charPrIDRef="%d">`, charPr)
				writeTableXML(b, tbl, tblID*100+ti+1, reg, binItems)
				b.WriteString(`<hp:t/></hp:run>`)
			}
			ti++
		case docir.CellImage:
			if ii < len(c.Images) && c.Images[ii] != nil && len(c.Images[ii].Data) > 0 {
				img := c.Images[ii]
				binID := addBinImage(binItems, img)
				charPr := reg.registerChar(img.CharStyle)
				if !openObjPara || !img.InlineWithPrev {
					closeObjPara()
					fmt.Fprintf(b, `<hp:p id="%d" paraPrIDRef="%d" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0">`, id, reg.registerPara(img.ParaStyle))
					openObjPara = true
				} else if img.InlineSep != "" {
					fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charPr, textXML(img.InlineSep))
				}
				fmt.Fprintf(b, `<hp:run charPrIDRef="%d">`, charPr)
				writePicXML(b, binID, tblID*1000+ii+1, img.Width, img.Height)
				b.WriteString(`<hp:t/></hp:run>`)
			}
			ii++
		}
	}
	closeObjPara()
}

// addBinImage adds the data of img as the next BinData item and returns its id.
func addBinImage(binItems *[]binItem, img *docir.Image) string {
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
	return id
}

// flag writes a boolean as the 0/1 of an HWPX attribute.
func flag(v bool) int {
	if v {
		return 1
	}
	return 0
}

func writePicXML(b *strings.Builder, binID string, picID int, w, h uint32) {
	fmt.Fprintf(b, `<hp:pic id="%d" zOrder="0" numberingType="PICTURE" textWrap="TOP_AND_BOTTOM" textFlow="BOTH_SIDES" lock="0" dropcapstyle="None" href="" groupLevel="0" instid="%d" reverse="0"><hp:offset x="0" y="0"/><hp:orgSz width="%d" height="%d"/><hp:curSz width="%d" height="%d"/><hp:flip horizontal="0" vertical="0"/><hp:rotationInfo angle="0" centerX="0" centerY="0" rotateimage="1"/><hp:renderingInfo><hc:transMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/><hc:scaMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/><hc:rotMatrix e1="1" e2="0" e3="0" e4="0" e5="1" e6="0"/></hp:renderingInfo><hc:img binaryItemIDRef="%s" bright="0" contrast="0" effect="REAL_PIC" alpha="0"/><hp:imgRect><hc:pt0 x="0" y="0"/><hc:pt1 x="%d" y="0"/><hc:pt2 x="%d" y="%d"/><hc:pt3 x="0" y="%d"/></hp:imgRect><hp:imgClip left="0" right="%d" top="0" bottom="%d"/><hp:inMargin left="0" right="0" top="0" bottom="0"/><hp:imgDim dimwidth="%d" dimheight="%d"/><hp:effects/><hp:sz width="%d" widthRelTo="ABSOLUTE" height="%d" heightRelTo="ABSOLUTE" protect="0"/><hp:pos treatAsChar="1" affectLSpacing="0" flowWithText="1" allowOverlap="0" holdAnchorAndSO="0" vertRelTo="PARA" horzRelTo="COLUMN" vertAlign="TOP" horzAlign="LEFT" vertOffset="0" horzOffset="0"/><hp:outMargin left="0" right="0" top="0" bottom="0"/></hp:pic>`,
		2000+picID, 2000+picID, w, h, w, h, binID, w, w, h, h, w, h, w, h, w, h)
}

// paraPrFor returns the paraPr of p: its own ParaStyle when set, otherwise
// the one of its role.
func paraPrFor(p *docir.Paragraph, role roleIDs, reg *styleRegistry) int {
	if id := reg.registerPara(p.ParaStyle); id != 0 {
		return id
	}
	return role.paraPr
}

// writeParaRunsXML writes the runs of p. A run without its own CharStyle
// uses the paragraph's, and without that the charPr of its role.
func writeParaRunsXML(b *strings.Builder, p *docir.Paragraph, role roleIDs, reg *styleRegistry) {
	charFor := func(cs *docir.CharStyle) int {
		if id := reg.registerChar(cs); id != 0 {
			return id
		}
		return role.charPr
	}
	if len(p.Runs) > 0 {
		for _, r := range p.Runs {
			if r.AutoNum != nil {
				numType := strings.ToUpper(strings.TrimSpace(r.AutoNum.NumType))
				if numType == "" {
					numType = "PAGE"
				}
				fmtType := strings.ToUpper(strings.TrimSpace(r.AutoNum.Format))
				if fmtType == "" {
					fmtType = "DIGIT"
				}
				fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:ctrl><hp:autoNum num="%d" numType="%s"><hp:autoNumFormat type="%s" userChar="%s" prefixChar="%s" suffixChar="%s" supscript="%d"/></hp:autoNum></hp:ctrl></hp:run>`,
					charFor(r.CharStyle), r.AutoNum.Num, numType, fmtType,
					docir.EscapeXML(r.AutoNum.UserChar), docir.EscapeXML(r.AutoNum.PrefixChar), docir.EscapeXML(r.AutoNum.SuffixChar), flag(r.AutoNum.Supscript))
				continue
			}
			fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charFor(r.CharStyle), textXML(r.Text))
		}
		return
	}
	fmt.Fprintf(b, `<hp:run charPrIDRef="%d"><hp:t>%s</hp:t></hp:run>`, charFor(p.CharStyle), textXML(p.Text))
}

// textXML escapes s for an <hp:t> element and writes each line break as
// <hp:lineBreak/>, which Hancom shows as a line break inside the paragraph.
func textXML(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = docir.EscapeXML(l)
	}
	return strings.Join(lines, "<hp:lineBreak/>")
}

// Default table geometry in HWPUNIT when the Document gives no sizes.
const (
	defaultTableWidth = 42520
	defaultRowHeight  = 2000
)

func writeTableXML(b *strings.Builder, t *docir.Table, tblID int, reg *styleRegistry, binItems *[]binItem) {
	totalWidth := defaultTableWidth
	var row0W uint32
	for _, c := range t.Cells {
		if c.Row == 0 && c.Width > 0 {
			row0W += c.Width
		}
	}
	if row0W > 0 {
		totalWidth = int(row0W)
	}
	colW := totalWidth
	if t.Cols > 0 {
		colW = totalWidth / t.Cols
	}
	// Without widths from the source, size the columns by their content.
	var colWidths []int
	if row0W == 0 {
		colWidths = autoColumnWidths(t, totalWidth)
	}
	fmt.Fprintf(b, `<hp:tbl id="%d" zOrder="0" numberingType="TABLE" textWrap="TOP_AND_BOTTOM" textFlow="BOTH_SIDES" lock="0" dropcapstyle="None" pageBreak="CELL" repeatHeader="%d" rowCnt="%d" colCnt="%d" cellSpacing="0" borderFillIDRef="2" noAdjust="0">`,
		1000+tblID, flag(!t.NoRepeatHeader), t.Rows, t.Cols)
	totalHeight := tableTotalHeight(t)
	fmt.Fprintf(b, `<hp:sz width="%d" widthRelTo="ABSOLUTE" height="%d" heightRelTo="ABSOLUTE" protect="0"/>`, totalWidth, totalHeight)
	b.WriteString(`<hp:pos treatAsChar="1" affectLSpacing="0" flowWithText="1" allowOverlap="0" holdAnchorAndSO="0" vertRelTo="PARA" horzRelTo="COLUMN" vertAlign="TOP" horzAlign="LEFT" vertOffset="0" horzOffset="0"/>`)
	outM := defaultTableOutMargin
	if t.OutMargin != nil {
		outM = *t.OutMargin
	}
	inM := defaultTableInMargin
	if t.InMargin != nil {
		inM = *t.InMargin
	}
	fmt.Fprintf(b, `<hp:outMargin left="%d" right="%d" top="%d" bottom="%d"/>`, outM.Left, outM.Right, outM.Top, outM.Bottom)
	fmt.Fprintf(b, `<hp:inMargin left="%d" right="%d" top="%d" bottom="%d"/>`, inM.Left, inM.Right, inM.Top, inM.Bottom)

	byRow := make(map[int][]docir.Cell)
	for _, c := range t.Cells {
		byRow[c.Row] = append(byRow[c.Row], c)
	}
	for r := 0; r < t.Rows; r++ {
		rowCells := byRow[r]
		sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
		b.WriteString(`<hp:tr>`)
		for _, c := range rowCells {
			rs := c.RowSpan
			if rs < 1 {
				rs = 1
			}
			cs := c.ColSpan
			if cs < 1 {
				cs = 1
			}
			bfID := reg.registerCellBorderFill(c)
			cw := colW * cs
			if colWidths != nil {
				cw = 0
				for k := c.Col; k < c.Col+cs && k < len(colWidths); k++ {
					cw += colWidths[k]
				}
			}
			if c.Width > 0 {
				cw = int(c.Width)
			}
			ch := defaultRowHeight * rs
			if c.Height > 0 {
				ch = int(c.Height)
			}
			hasMargin := 0
			cm := defaultCellMargin
			if c.Margin != nil {
				hasMargin = 1
				cm = *c.Margin
			}
			vertAlign := "CENTER"
			switch strings.ToLower(strings.TrimSpace(c.VertAlign)) {
			case "top":
				vertAlign = "TOP"
			case "bottom":
				vertAlign = "BOTTOM"
			}
			fmt.Fprintf(b, `<hp:tc name="" header="0" hasMargin="%d" protect="0" editable="0" dirty="0" borderFillIDRef="%d"><hp:subList id="" textDirection="HORIZONTAL" lineWrap="BREAK" vertAlign="%s" linkListIDRef="0" linkListNextIDRef="0" textWidth="0" textHeight="0" hasTextRef="0" hasNumRef="0">`, hasMargin, bfID, vertAlign)
			writeCellContentXML(b, &c, tblID, reg, binItems)
			fmt.Fprintf(b, `</hp:subList><hp:cellAddr colAddr="%d" rowAddr="%d"/><hp:cellSpan colSpan="%d" rowSpan="%d"/><hp:cellSz width="%d" height="%d"/><hp:cellMargin left="%d" right="%d" top="%d" bottom="%d"/></hp:tc>`,
				c.Col, c.Row, cs, rs, cw, ch, cm.Left, cm.Right, cm.Top, cm.Bottom)
		}
		b.WriteString(`</hp:tr>`)
	}
	b.WriteString(`</hp:tbl>`)
}

// tableTotalHeight computes the total height of t in HWPUNIT without
// double-counting cells that span multiple rows.
func tableTotalHeight(t *docir.Table) int {
	if t.Rows <= 0 {
		return 0
	}
	rowH := make([]int, t.Rows)
	for _, c := range t.Cells {
		if c.Row < 0 || c.Row >= t.Rows || c.RowSpan > 1 {
			continue
		}
		if int(c.Height) > rowH[c.Row] {
			rowH[c.Row] = int(c.Height)
		}
	}
	for _, c := range t.Cells {
		if c.Row < 0 || c.Row >= t.Rows || c.RowSpan <= 1 || c.Height == 0 {
			continue
		}
		end := min(c.Row+c.RowSpan, t.Rows)
		sum, zeros := 0, 0
		for r := c.Row; r < end; r++ {
			if rowH[r] == 0 {
				zeros++
			} else {
				sum += rowH[r]
			}
		}
		if int(c.Height) <= sum {
			continue
		}
		deficit := int(c.Height) - sum
		if zeros > 0 {
			each := deficit / zeros
			rem := deficit % zeros
			lastZero := -1
			for r := c.Row; r < end; r++ {
				if rowH[r] == 0 {
					rowH[r] = each
					lastZero = r
				}
			}
			if lastZero >= 0 {
				rowH[lastZero] += rem
			}
		} else {
			rowH[end-1] += deficit
		}
	}
	total := 0
	for _, h := range rowH {
		if h <= 0 {
			h = defaultRowHeight
		}
		total += h
	}
	return total
}

// cellsToTable builds the IR table from the <tc> cells of a <tbl>, one IR
// cell per <tc>. The table's rowCnt/colCnt attributes set its size, grown to
// fit any cell that reaches past them. Going through a Sheet instead would
// drop empty cells, and with them any empty trailing column.
func cellsToTable(pt parsedTable, tbl xml.StartElement) *docir.Table {
	t := &docir.Table{OutMargin: pt.outMargin, InMargin: pt.inMargin}
	for _, a := range tbl.Attr {
		switch elemName(a.Name, "rowCnt", "colCnt", "repeatHeader") {
		case "rowCnt":
			t.Rows, _ = strconv.Atoi(a.Value)
		case "colCnt":
			t.Cols, _ = strconv.Atoi(a.Value)
		case "repeatHeader":
			if a.Value == "0" {
				t.NoRepeatHeader = true
			}
		}
	}
	for _, c := range pt.cells {
		if c.row < 0 || c.col < 0 {
			continue
		}
		rs, cs := max(c.rowSpan, 1), max(c.colSpan, 1)
		t.Rows = max(t.Rows, c.row+rs)
		t.Cols = max(t.Cols, c.col+cs)
		text, paras, order := cellContent(c)
		t.Cells = append(t.Cells, docir.Cell{Row: c.row, Col: c.col, RowSpan: rs, ColSpan: cs, Text: text, Paragraphs: paras,
			Tables: c.tables, Images: c.images, Order: order, Width: c.width, Height: c.height,
			BgColor: c.bgColor, Border: c.border, Borders: c.borders, Margin: c.margin, VertAlign: c.vertAlign})
	}
	sort.SliceStable(t.Cells, func(i, j int) bool {
		if t.Cells[i].Row != t.Cells[j].Row {
			return t.Cells[i].Row < t.Cells[j].Row
		}
		return t.Cells[i].Col < t.Cells[j].Col
	})
	dropDefaultCellSizes(t)
	return t
}

// cellContent returns the IR text, paragraphs and content order of a decoded
// cell; the order is nil when it is the default one. A cell with one plain
// paragraph in the default order keeps it as Text, which is how the writer
// writes a cell without Paragraphs; one blank paragraph next to a table or
// picture stays a paragraph, because the writer leaves the empty paragraph
// out of such a cell. Other cells keep every paragraph, and Normalize joins
// their text.
func cellContent(c cell) (string, []docir.Paragraph, []docir.CellPart) {
	order := c.order
	if docir.IsDefaultCellOrder(order) {
		order = nil
	}
	objects := len(c.tables) > 0 || len(c.images) > 0
	if order == nil && len(c.paras) == 1 && plainParagraph(c.paras[0]) && !(c.paras[0].Blank && objects) {
		return c.paras[0].Text, nil, nil
	}
	return "", c.paras, order
}

// plainParagraph reports whether p is body text without styling.
func plainParagraph(p docir.Paragraph) bool {
	return p.Kind == docir.ParaBody && p.Heading == 0 && p.CharStyle == nil && p.ParaStyle == nil && len(p.Runs) == 0
}

// cellHasObjects reports whether the writer writes a table or picture into c.
func cellHasObjects(c docir.Cell) bool {
	for _, t := range c.Tables {
		if t != nil {
			return true
		}
	}
	for _, img := range c.Images {
		if img != nil && len(img.Data) > 0 {
			return true
		}
	}
	return false
}

// dropDefaultCellSizes clears the cell sizes that writeTableXML would write
// for the same table without sizes, so a table this package wrote decodes to
// the same Document. Widths are cleared only together: a source whose column
// widths differ from the automatic ones keeps all of them.
func dropDefaultCellSizes(t *docir.Table) {
	for i := range t.Cells {
		if t.Cells[i].Height == uint32(defaultRowHeight*t.Cells[i].RowSpan) {
			t.Cells[i].Height = 0
		}
	}
	widths := autoColumnWidths(t, defaultTableWidth)
	for _, c := range t.Cells {
		want := 0
		for k := c.Col; k < c.Col+c.ColSpan && k < len(widths); k++ {
			want += widths[k]
		}
		if c.Width == 0 || int(c.Width) != want {
			return
		}
	}
	for i := range t.Cells {
		t.Cells[i].Width = 0
	}
}

const versionXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><hv:HCFVersion xmlns:hv="http://www.hancom.co.kr/hwpml/2011/version" tagetApplication="WORDPROCESSOR" major="5" minor="0" micro="5" buildNumber="0" os="1" xmlVersion="1.31" application="Hancom Office Hangul" appVersion="9, 6, 1, 2367 WIN32LEWindows_Unknown_Version"/>`

// decodeSectionXML decodes one section part. styleNames maps style IDs to
// names; paragraphs in the role styles this package writes get their
// heading level or kind back. Values it has to skip are appended to warnings.
func decodeSectionXML(zf *zip.File, refs decodeRefs, warnings *[]string) (docir.Section, error) {
	data, err := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
	if err != nil {
		return docir.Section{}, err
	}

	sec := docir.Section{Name: sectionLabel(zf.Name)}
	dec := xml.NewDecoder(bytes.NewReader(data))
	tblIdx := 0

	var pt paraText
	inT := false
	var styleRef, paraPrRef string
	// pDepth counts open <p> elements; only a top-level paragraph (depth 1)
	// can be blank or carry a break. pObj marks a top-level paragraph that
	// anchors an object, and so is no empty line of its own.
	pDepth, pObj, pHasObj := 0, false, false
	var pageBreak, columnBreak bool // breaks of the top-level paragraph, given to its first block
	var pageHiding *docir.PageHiding
	seenHeader := map[string]bool{}
	seenFooter := map[string]bool{}
	emit := func(blk docir.Block) {
		blk.PageBreak, blk.ColumnBreak = pageBreak, columnBreak
		pageBreak, columnBreak = false, false
		if pageHiding != nil {
			blk.PageHiding = pageHiding
			pageHiding = nil
		}
		sec.Blocks = append(sec.Blocks, blk)
	}
	flushPara := func(blankOK bool) {
		empty := strings.TrimSpace(pt.String()) == "" && !pt.hasAutoNum()
		if empty && !blankOK {
			pt.clearText()
			return
		}
		p := decodedParagraph(&pt, styleRef, paraPrRef, refs)
		pt.clearText()
		emit(docir.Block{Paragraph: &p})
		pHasObj = false
	}

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return sec, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "secPr":
				if sec.OutlineID == 0 {
					if id, err := strconv.Atoi(xmlAttr(t, "outlineShapeIDRef")); err == nil && id > 0 {
						sec.OutlineID = id
					}
				}
			case "pagePr":
				if sec.PageDef == nil {
					if pd := parsePagePr(dec, t.Attr, zf.Name, warnings); pd != nil {
						sec.PageDef = pd
					}
				}
			case "header":
				var pn *docir.PageNumDef
				hf := parseHeaderFooter(dec, "header", xmlAttr(t, "applyPageType"), refs, &pn)
				if pn != nil && !headerFooterHasPageAutoNum(hf) {
					sec.PageNum = true
					if sec.PageNumDef == nil {
						sec.PageNumDef = pn
					}
				}
				if len(hf.Paragraphs) > 0 && !seenHeader[hf.ApplyPage] {
					seenHeader[hf.ApplyPage] = true
					sec.Headers = append(sec.Headers, hf)
				}
			case "footer":
				var pn *docir.PageNumDef
				hf := parseHeaderFooter(dec, "footer", xmlAttr(t, "applyPageType"), refs, &pn)
				if pn != nil && !headerFooterHasPageAutoNum(hf) {
					sec.PageNum = true
					if sec.PageNumDef == nil {
						sec.PageNumDef = pn
					}
				}
				if len(hf.Paragraphs) > 0 && !seenFooter[hf.ApplyPage] {
					seenFooter[hf.ApplyPage] = true
					sec.Footers = append(sec.Footers, hf)
				}
			case "pageNum":
				sec.PageNum = true
				if sec.PageNumDef == nil {
					sec.PageNumDef = parsePageNumDef(t)
				}
			case "pageHiding":
				if ph := parsePageHiding(t); ph != nil {
					pageHiding = mergePageHiding(pageHiding, ph)
				}
			case "autoNum":
				pt.addAutoNum(parseAutoNum(dec, t))
			case "tbl":
				inlinePrev := false
				inlineSep := ""
				if strings.TrimSpace(pt.String()) == "" && !pt.hasAutoNum() && pDepth == 1 && pHasObj {
					inlinePrev = true
					inlineSep = pt.String()
					pt.clearText()
				} else {
					flushPara(false)
				}
				pObj, pHasObj = true, true
				tblIdx++
				parsedTbl, perr := parseTableData(dec, refs)
				if perr != nil {
					return sec, fmt.Errorf("table %d: %w", tblIdx, perr)
				}
				if parsedTbl.pageHiding != nil {
					pageHiding = mergePageHiding(pageHiding, parsedTbl.pageHiding)
				}
				tbl := cellsToTable(parsedTbl, t)
				tbl.ParaStyle = refs.paraStyleOf(paraPrRef)
				tbl.CharStyle = refs.charStyleOf(pt.charPr, styleRef)
				if inlinePrev {
					tbl.InlineWithPrev = true
					tbl.InlineSep = inlineSep
				}
				emit(docir.Block{Table: tbl})
			case "pic":
				inlinePrev := false
				inlineSep := ""
				if strings.TrimSpace(pt.String()) == "" && !pt.hasAutoNum() && pDepth == 1 && pHasObj {
					inlinePrev = true
					inlineSep = pt.String()
					pt.clearText()
				} else {
					flushPara(false)
				}
				pObj = true
				if img, _ := parsePic(dec, refs.binMap); img != nil {
					pHasObj = true
					img.ParaStyle = refs.paraStyleOf(paraPrRef)
					img.CharStyle = refs.charStyleOf(pt.charPr, styleRef)
					if inlinePrev {
						img.InlineWithPrev = true
						img.InlineSep = inlineSep
					}
					emit(docir.Block{Image: img})
				}
			case "rect", "ellipse", "line", "container", "equation", "ole":
				pObj = true
			case "p":
				pDepth++
				if pDepth == 1 {
					pObj, pHasObj = false, false
					pt.newParagraph()
					pageBreak, columnBreak = xmlAttr(t, "pageBreak") == "1", xmlAttr(t, "columnBreak") == "1"
					pageHiding = nil
					styleRef, paraPrRef = xmlAttr(t, "styleIDRef"), xmlAttr(t, "paraPrIDRef")
				} else {
					pObj = true
				}
			case "lineBreak":
				if inT {
					pt.write("\n")
				}
			case "tab":
				if inT {
					pt.write("\t")
				}
			case "t":
				inT = true
			case "run":
				pt.startRun(xmlAttr(t, "charPrIDRef"))
			}
		case xml.CharData:
			if inT {
				pt.write(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				flushPara(pDepth == 1 && !pObj)
				if pDepth == 1 && pageHiding != nil && len(sec.Blocks) > 0 {
					last := &sec.Blocks[len(sec.Blocks)-1]
					last.PageHiding = mergePageHiding(last.PageHiding, pageHiding)
					pageHiding = nil
				}
				pDepth--
			}
		}
	}
	flushPara(false)
	// The writer gives a section without blocks one empty paragraph to hold
	// its section properties; that paragraph is no content of its own.
	if len(sec.Blocks) == 1 && sec.Blocks[0].Paragraph != nil && sec.Blocks[0].Paragraph.Blank &&
		plainParagraph(*sec.Blocks[0].Paragraph) && !sec.Blocks[0].PageBreak && !sec.Blocks[0].ColumnBreak && sec.Blocks[0].PageHiding == nil {
		sec.Blocks = nil
	}
	return sec, nil
}

// parsePagePr reads a pagePr element and its margin child. part names the
// section part in warnings; a size or margin value that is not a number is
// skipped (the field keeps its zero value) and appended to warnings.
func parsePagePr(dec *xml.Decoder, attrs []xml.Attr, part string, warnings *[]string) *docir.PageDef {
	pd := &docir.PageDef{}
	skip := func(elem string, a xml.Attr, err error) {
		*warnings = append(*warnings, fmt.Sprintf("hwpx: %s: %s %s=%q: %v", part, elem, a.Name.Local, a.Value, err))
	}
	for _, a := range attrs {
		switch a.Name.Local {
		case "width":
			if v, err := strconv.ParseUint(a.Value, 10, 32); err == nil {
				pd.Width = uint32(v)
			} else {
				skip("pagePr", a, err)
			}
		case "height":
			if v, err := strconv.ParseUint(a.Value, 10, 32); err == nil {
				pd.Height = uint32(v)
			} else {
				skip("pagePr", a, err)
			}
		case "landscape":
			if strings.EqualFold(a.Value, "NARROWLY") {
				pd.Landscape = true
			}
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "margin" {
				for _, a := range t.Attr {
					v, err := strconv.ParseUint(a.Value, 10, 32)
					if err != nil {
						skip("margin", a, err)
						continue
					}
					switch a.Name.Local {
					case "left":
						pd.MarginLeft = uint32(v)
					case "right":
						pd.MarginRight = uint32(v)
					case "top":
						pd.MarginTop = uint32(v)
					case "bottom":
						pd.MarginBottom = uint32(v)
					case "header":
						pd.HeaderMargin = uint32(v)
					case "footer":
						pd.FooterMargin = uint32(v)
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "pagePr" {
				if isDefaultA4PageDef(pd) {
					return nil
				}
				return pd
			}
		}
	}
	if isDefaultA4PageDef(pd) {
		return nil
	}
	return pd
}

func isDefaultA4PageDef(p *docir.PageDef) bool {
	if p == nil {
		return true
	}
	return p.Width == 59528 && p.Height == 84188 &&
		p.MarginLeft == 8504 && p.MarginRight == 8504 &&
		p.MarginTop == 5668 && p.MarginBottom == 4252 &&
		p.HeaderMargin == 4252 && p.FooterMargin == 4252 &&
		!p.Landscape
}

func parsePageHiding(se xml.StartElement) *docir.PageHiding {
	ph := docir.PageHiding{
		HideHeader:     xmlAttr(se, "hideHeader") == "1",
		HideFooter:     xmlAttr(se, "hideFooter") == "1",
		HideMasterPage: xmlAttr(se, "hideMasterPage") == "1",
		HideBorder:     xmlAttr(se, "hideBorder") == "1",
		HideFill:       xmlAttr(se, "hideFill") == "1",
		HidePageNum:    xmlAttr(se, "hidePageNum") == "1",
	}
	if ph == (docir.PageHiding{}) {
		return nil
	}
	return &ph
}

func mergePageHiding(a, b *docir.PageHiding) *docir.PageHiding {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	m := docir.PageHiding{
		HideHeader:     a.HideHeader || b.HideHeader,
		HideFooter:     a.HideFooter || b.HideFooter,
		HideMasterPage: a.HideMasterPage || b.HideMasterPage,
		HideBorder:     a.HideBorder || b.HideBorder,
		HideFill:       a.HideFill || b.HideFill,
		HidePageNum:    a.HidePageNum || b.HidePageNum,
	}
	return &m
}

func parsePageNumDef(se xml.StartElement) *docir.PageNumDef {
	return &docir.PageNumDef{
		Pos:      strings.ToLower(strings.TrimSpace(xmlAttr(se, "pos"))),
		Format:   strings.ToLower(strings.TrimSpace(xmlAttr(se, "formatType"))),
		SideChar: xmlAttr(se, "sideChar"),
	}
}

func parseAutoNum(dec *xml.Decoder, se xml.StartElement) docir.AutoNum {
	num, _ := strconv.Atoi(xmlAttr(se, "num"))
	an := docir.AutoNum{
		Num:     num,
		NumType: strings.ToLower(strings.TrimSpace(xmlAttr(se, "numType"))),
		Format:  "digit",
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if elemName(t.Name, "autoNumFormat") == "autoNumFormat" {
				if ft := strings.ToLower(strings.TrimSpace(xmlAttr(t, "type"))); ft != "" {
					an.Format = ft
				}
				an.UserChar = xmlAttr(t, "userChar")
				an.PrefixChar = xmlAttr(t, "prefixChar")
				an.SuffixChar = xmlAttr(t, "suffixChar")
				an.Supscript = xmlAttr(t, "supscript") == "1"
			}
		case xml.EndElement:
			if elemName(t.Name, "autoNum") == "autoNum" {
				return an
			}
		}
	}
	return an
}

func headerFooterHasPageAutoNum(hf docir.HeaderFooter) bool {
	for _, p := range hf.Paragraphs {
		for _, r := range p.Runs {
			if r.AutoNum != nil && (r.AutoNum.NumType == "" || r.AutoNum.NumType == "page") {
				return true
			}
		}
	}
	return false
}

func parseHeaderFooter(dec *xml.Decoder, endTag, applyPage string, refs decodeRefs, pageNumOut **docir.PageNumDef) docir.HeaderFooter {
	ap := "both"
	switch strings.ToLower(strings.TrimSpace(applyPage)) {
	case "even":
		ap = "even"
	case "odd":
		ap = "odd"
	}
	hf := docir.HeaderFooter{ApplyPage: ap}
	var pt paraText
	inP, inT := false, false
	var styleRef, paraPrRef string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch elemName(t.Name, "p", "run", "t", "lineBreak", "tab", "autoNum", "pageNum") {
			case "p":
				inP = true
				pt.newParagraph()
				styleRef, paraPrRef = xmlAttr(t, "styleIDRef"), xmlAttr(t, "paraPrIDRef")
			case "run":
				if inP {
					pt.startRun(xmlAttr(t, "charPrIDRef"))
				}
			case "t":
				if inP {
					inT = true
				}
			case "lineBreak":
				if inP && inT {
					pt.write("\n")
				}
			case "tab":
				if inP && inT {
					pt.write("\t")
				}
			case "autoNum":
				if inP {
					pt.addAutoNum(parseAutoNum(dec, t))
				}
			case "pageNum":
				if pageNumOut != nil && *pageNumOut == nil {
					*pageNumOut = parsePageNumDef(t)
				}
			}
		case xml.CharData:
			if inP && inT {
				pt.write(string(t))
			}
		case xml.EndElement:
			switch elemName(t.Name, "t", "p", endTag) {
			case "t":
				inT = false
			case "p":
				if inP {
					if strings.TrimSpace(pt.String()) != "" || pt.hasAutoNum() {
						hf.Paragraphs = append(hf.Paragraphs, decodedParagraph(&pt, styleRef, paraPrRef, refs))
					}
					inP = false
				}
			case endTag:
				return hf
			}
		}
	}
	return hf
}

func parsePic(dec *xml.Decoder, binMap map[string]binItem) (*docir.Image, string) {
	var binID, text string
	var w, h uint32
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "caption":
				if c, err := parseCaption(dec, t); err == nil {
					text = c.text
				}
			case "img":
				for _, a := range t.Attr {
					if a.Name.Local == "binaryItemIDRef" {
						binID = a.Value
					}
				}
			case "sz":
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "width":
						if v, err := strconv.ParseUint(a.Value, 10, 32); err == nil {
							w = uint32(v)
						}
					case "height":
						if v, err := strconv.ParseUint(a.Value, 10, 32); err == nil {
							h = uint32(v)
						}
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "pic" {
				bi, ok := binMap[binID]
				if !ok || len(bi.data) == 0 {
					return nil, text
				}
				return &docir.Image{
					ID:     binID,
					Format: bi.ext,
					Data:   bi.data,
					Width:  w,
					Height: h,
				}, text
			}
		}
	}
	return nil, text
}

const settingsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><ha:HWPApplicationSetting xmlns:ha="http://www.hancom.co.kr/hwpml/2011/app" xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><ha:CaretPosition listIDRef="0" paraIDRef="0" pos="0"/></ha:HWPApplicationSetting>`

const manifestXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><odf:manifest xmlns:odf="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"/>`

const containerXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><ocf:container xmlns:ocf="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:hpf="http://www.hancom.co.kr/schema/2011/hpf"><ocf:rootfiles><ocf:rootfile full-path="Contents/content.hpf" media-type="application/hwpml-package+xml"/></ocf:rootfiles></ocf:container>`
