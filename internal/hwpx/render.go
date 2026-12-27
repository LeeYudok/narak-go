package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"narak/internal/eqedit"
	"narak/internal/xlsx/model"
)

// Block is one ordered unit of HWPX body content: either a body paragraph
// (Paragraph non-empty) or a table (Sheet non-nil). narak's legacy ParseFile
// returns tables only and drops body paragraphs; ParseBlocks preserves the
// document order of paragraphs and tables so the markdown renderer can emit
// both.
type Block struct {
	Paragraph string
	Sheet     *model.Sheet
}

// ParseBlocks returns the body blocks (paragraphs and tables) of an .hwpx
// document, in document order. Each Contents/sectionN.xml is walked and a
// <tbl> is emitted as a table block while a body-level <p> is emitted as a
// paragraph block with its concatenated <t> text. A document whose sections
// hold no text or table has no blocks; a file without any section is an error.
func ParseBlocks(path string) ([]Block, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf(`open zip %s: %w`, path, err)
	}
	defer zr.Close()
	if err := checkZipEntryCount(&zr.Reader, MaxZipEntries); err != nil {
		return nil, err
	}

	var blocks []Block
	sections := 0
	for _, zf := range zr.File {
		if !isSectionEntry(zf.Name) {
			continue
		}
		sections++
		secBlocks, err := parseSectionBlocks(zf)
		if err != nil {
			return nil, fmt.Errorf(`section %s: %w`, zf.Name, err)
		}
		blocks = append(blocks, secBlocks...)
	}
	if sections == 0 {
		return nil, fmt.Errorf(`no section found in %s`, path)
	}
	return blocks, nil
}

// parseSectionBlocks walks one Contents/sectionN.xml body and collects its
// blocks. The body is a sequence of <p> elements; hancom nests every <tbl>
// inside a body <p>'s <run><ctrl> subtree, so a <tbl> encountered at this
// level directly under the section is a rare outlier handled for safety.
func parseSectionBlocks(zf *zip.File) ([]Block, error) {
	data, err := readZipEntryLimited(zf, MaxEntryDecompressedBytes)
	if err != nil {
		return nil, err
	}

	sec := sectionLabel(zf.Name)
	var out []Block
	idx := 0
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "tbl":
			idx++
			sh, cp, err := parseTable(dec, sec, idx)
			if err != nil {
				return nil, fmt.Errorf(`table %d: %w`, idx, err)
			}
			out = appendTable(out, sh, cp)
		case "p":
			b, err := bodyParagraphBlocks(dec, sec, &idx)
			if err != nil {
				return nil, err
			}
			out = append(out, b...)
		}
	}
	return out, nil
}

// appendTable appends a table block with its caption on the side it reads.
func appendTable(blocks []Block, sh model.Sheet, c caption) []Block {
	if c.text == "" {
		return append(blocks, Block{Sheet: &sh})
	}
	if c.before {
		return append(blocks, Block{Paragraph: c.text}, Block{Sheet: &sh})
	}
	return append(blocks, Block{Sheet: &sh}, Block{Paragraph: c.text})
}

// bodyParagraphBlocks consumes one body-level <p> subtree (from just after
// the <p> start token to its matching </p>) and returns its blocks in
// document order: text run by text run as a paragraph block, and each nested
// <tbl> (under <run><ctrl>) as a table block. Hancom writes a table inside a
// paragraph, so a plain <t>-only walk would otherwise swallow the table.
func bodyParagraphBlocks(dec *xml.Decoder, sec string, tableIdx *int) ([]Block, error) {
	var blocks []Block
	inT := false
	var tbuf strings.Builder
	eqDepth := 0
	inScript := false
	var scriptBuf strings.Builder
	flush := func() {
		s := strings.TrimSpace(tbuf.String())
		tbuf.Reset()
		if s != "" {
			blocks = append(blocks, Block{Paragraph: s})
		}
	}
	// The opening <p> already consumed, so this paragraph's depth starts at 1.
	// Nested <p> inside tables are consumed entirely by parseTable, so they
	// never reach this walker; a text box's inner <p> balances the counter
	// and keeps <t> text collecting here.
	pDepth := 1
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				pDepth++
			case "tbl":
				flush()
				*tableIdx++
				sh, cp, err := parseTable(dec, sec, *tableIdx)
				if err != nil {
					return nil, fmt.Errorf(`table %d: %w`, *tableIdx, err)
				}
				blocks = appendTable(blocks, sh, cp)
			case "equation":
				eqDepth++
			case "script":
				if eqDepth > 0 {
					inScript = true
					scriptBuf.Reset()
				}
			case "t":
				inT = true
			}
		case xml.CharData:
			if inScript {
				scriptBuf.Write(t)
			} else if inT {
				tbuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "script":
				if inScript {
					inScript = false
					if md := eqedit.ToInlineMarkdown(scriptBuf.String()); md != "" {
						if tbuf.Len() > 0 && !strings.HasSuffix(tbuf.String(), " ") {
							tbuf.WriteByte(' ')
						}
						tbuf.WriteString(md)
					}
					scriptBuf.Reset()
				}
			case "equation":
				if eqDepth > 0 {
					eqDepth--
				}
			case "t":
				inT = false
			case "p":
				pDepth--
				if pDepth == 0 {
					flush()
					return blocks, nil
				}
			}
		}
	}
}
