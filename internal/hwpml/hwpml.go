// Package hwpml reads HWPML (한글 word processor XML single-file format,
// the .hml files exported by older 한글 versions with an <HWPML> root
// element) and returns its body — paragraphs, tables, headers, footers,
// footnotes, endnotes, text boxes, and images — as ordered blocks.
// Unlike hwpx it is a single XML file, not a zip container.
package hwpml

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"

	"narak/internal/docir"
	"narak/internal/xlsx/model"
)

// BlockKind classifies an HWPML block. Zero value (BlockBody) is a normal body
// paragraph or table block for backward compatibility.
type BlockKind uint8

const (
	BlockBody BlockKind = iota
	BlockHeader
	BlockFooter
	BlockFootnote
	BlockEndnote
	BlockImage
)

// Block is one ordered unit of HWPML body content: a body paragraph, a table,
// a header/footer, a footnote/endnote, or an image marker.
type Block struct {
	Kind      BlockKind
	Paragraph string
	Sheet     *model.Sheet
	NoteID    string
	ImageAlt  string
}

// ParseBlocks returns the body blocks of an .hml HWPML document, in document
// order. Sections under <BODY> are walked and each body-level <P> paragraph is
// emitted as paragraph/table/note/header/footer/image blocks.
func ParseBlocks(path string) ([]Block, error) {
	blocks, _, err := ParseBlocksWarnings(path)
	return blocks, err
}

// ParseBlocksWarnings is ParseBlocks that also names the text it left out.
func ParseBlocksWarnings(path string) ([]Block, []string, error) {
	blocks, err := readBlocks(path)
	if err != nil {
		return nil, []string{}, err
	}
	dropped := 0
	for i := range blocks {
		if blocks[i].Sheet != nil {
			dropped += docir.ReadableSheet(blocks[i].Sheet)
		}
		text, n := docir.ReadableText(blocks[i].Paragraph)
		blocks[i].Paragraph = text
		dropped += n
	}
	if w := docir.UnreadableWarning("hwpml", dropped); w != "" {
		return blocks, []string{w}, nil
	}
	return blocks, []string{}, nil
}

func readBlocks(path string) ([]Block, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf(`open HWPML %s: %w`, path, err)
	}
	defer f.Close()

	blocks, err := parseSections(f)
	if err != nil {
		return nil, fmt.Errorf(`parse HWPML %s: %w`, path, err)
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf(`no content found in %s`, path)
	}
	return blocks, nil
}

type sectionCounters struct {
	tableIdx    int
	footnoteIdx int
	endnoteIdx  int
	seenHeader  map[string]bool
	seenFooter  map[string]bool
}

// parseSections scans the XML stream for <SECTION> elements under <BODY> and
// collects each section's blocks in document order.
func parseSections(r io.Reader) ([]Block, error) {
	dec := xml.NewDecoder(r)
	var out []Block
	cnt := &sectionCounters{
		seenHeader: make(map[string]bool),
		seenFooter: make(map[string]bool),
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != `SECTION` {
			continue
		}
		cnt.tableIdx = 0
		secBlocks, err := parseSectionWithCounters(dec, sectionLabel(se), cnt)
		if err != nil {
			return nil, err
		}
		out = append(out, secBlocks...)
	}
	return out, nil
}

// sectionLabel returns the section identifier used in table names, falling
// back to a 0-based name when no Id attribute is present.
func sectionLabel(se xml.StartElement) string {
	for _, a := range se.Attr {
		if a.Name.Local == `Id` {
			return `section` + a.Value
		}
	}
	return `section0`
}

// parseSection collects a section's blocks. Body-level <P> paragraphs are
// walked so their <TEXT> runs and nested <TABLE>/note/box elements come
// through in document order. The walk stops at the section's closing </SECTION>.
func parseSection(dec *xml.Decoder, sec string) ([]Block, error) {
	return parseSectionWithCounters(dec, sec, &sectionCounters{
		seenHeader: make(map[string]bool),
		seenFooter: make(map[string]bool),
	})
}

func parseSectionWithCounters(dec *xml.Decoder, sec string, cnt *sectionCounters) ([]Block, error) {
	var out []Block
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == `P` {
				b, err := bodyParagraphBlocks(dec, sec, cnt)
				if err != nil {
					return nil, err
				}
				out = append(out, b...)
			}
		case xml.EndElement:
			if t.Name.Local == `SECTION` {
				return out, nil
			}
		}
	}
	return out, nil
}
