package hwpml

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// bodyParagraphBlocks consumes one body-level <P> subtree (from just after
// the <P> start token to its matching </P>) and returns its blocks in
// document order: <TEXT> character runs become paragraph blocks, nested
// <TABLE> becomes a table block, <HEADER>/<FOOTER>/<FOOTNOTE>/<ENDNOTE> become
// structured blocks, <DRAWTEXT> flushes cleanly, and <IMAGE> produces an image
// marker block.
func bodyParagraphBlocks(dec *xml.Decoder, sec string, cnt *sectionCounters) ([]Block, error) {
	var blocks []Block
	inCHAR := false
	var buf strings.Builder
	flush := func() {
		s := strings.TrimSpace(buf.String())
		buf.Reset()
		if s != "" {
			blocks = append(blocks, Block{Paragraph: s})
		}
	}
	// The opening <P> was already consumed, so this paragraph's depth starts at 1.
	pDepth := 1
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case `P`:
				pDepth++
			case `TABLE`:
				flush()
				cnt.tableIdx++
				sh, err := parseTable(dec, sec, cnt.tableIdx)
				if err != nil {
					return nil, fmt.Errorf(`table %d: %w`, cnt.tableIdx, err)
				}
				s := sh
				blocks = append(blocks, Block{Sheet: &s})
			case `HEADER`:
				txt, err := collectSubtreeText(dec, `HEADER`)
				if err != nil {
					return nil, err
				}
				if txt != "" && !cnt.seenHeader[txt] {
					cnt.seenHeader[txt] = true
					blocks = append(blocks, Block{Kind: BlockHeader, Paragraph: txt})
				}
			case `FOOTER`:
				txt, err := collectSubtreeText(dec, `FOOTER`)
				if err != nil {
					return nil, err
				}
				if txt != "" && !cnt.seenFooter[txt] {
					cnt.seenFooter[txt] = true
					blocks = append(blocks, Block{Kind: BlockFooter, Paragraph: txt})
				}
			case `FOOTNOTE`:
				txt, err := collectSubtreeText(dec, `FOOTNOTE`)
				if err != nil {
					return nil, err
				}
				if txt != "" {
					cnt.footnoteIdx++
					id := strconv.Itoa(cnt.footnoteIdx)
					buf.WriteString("[^" + id + "]")
					blocks = append(blocks, Block{Kind: BlockFootnote, NoteID: id, Paragraph: txt})
				}
			case `ENDNOTE`:
				txt, err := collectSubtreeText(dec, `ENDNOTE`)
				if err != nil {
					return nil, err
				}
				if txt != "" {
					cnt.endnoteIdx++
					id := "e" + strconv.Itoa(cnt.endnoteIdx)
					buf.WriteString("[^" + id + "]")
					blocks = append(blocks, Block{Kind: BlockEndnote, NoteID: id, Paragraph: txt})
				}
			case `DRAWTEXT`:
				flush()
				txt, err := collectSubtreeText(dec, `DRAWTEXT`)
				if err != nil {
					return nil, err
				}
				if txt != "" {
					blocks = append(blocks, Block{Paragraph: txt})
				}
			case `IMAGE`:
				if binItem := attrStr(t, `BinItem`); binItem != "" {
					flush()
					blocks = append(blocks, Block{Kind: BlockImage, ImageAlt: "이미지 " + binItem})
				}
			case `TAB`:
				buf.WriteByte(' ')
			case `LINEBREAK`:
				buf.WriteByte('\n')
			case `CHAR`:
				inCHAR = true
			}
		case xml.CharData:
			if inCHAR {
				buf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case `CHAR`:
				inCHAR = false
			case `P`:
				pDepth--
				if pDepth == 0 {
					flush()
					return blocks, nil
				}
			}
		}
	}
}

func collectSubtreeText(dec *xml.Decoder, endTag string) (string, error) {
	depth := 1
	inCHAR := false
	var parts []string
	var cur strings.Builder
	flushPara := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
	}
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == endTag {
				depth++
			}
			switch t.Name.Local {
			case `CHAR`:
				inCHAR = true
			case `TAB`:
				cur.WriteByte(' ')
			case `LINEBREAK`:
				cur.WriteByte('\n')
			}
		case xml.CharData:
			if inCHAR {
				cur.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case `CHAR`:
				inCHAR = false
			case `P`:
				flushPara()
			}
			if t.Name.Local == endTag {
				depth--
			}
		}
	}
	flushPara()
	return strings.Join(parts, " "), nil
}

func attrStr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if strings.EqualFold(a.Name.Local, local) {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}
