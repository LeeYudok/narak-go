package hwpml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"sort"
	"strings"

	"narak/internal/docir"
)

// Codec implements docir.Codec for HWPML (.hml) single-file XML documents.
type Codec struct{}

func (Codec) Format() string { return "hwpml" }

// Encode serializes a Document IR into a deterministic HWPML XML document.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	nd := doc.Normalize()
	if len(nd.Sections) == 0 {
		nd.Sections = []docir.Section{{Name: "section0"}}
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="no"?>` + "\n")
	b.WriteString(`<HWPML Version="2.8" SubVersion="8.0.0.0" Style="embed">` + "\n")
	fmt.Fprintf(&b, `  <HEAD SecCnt="%d">`+"\n", len(nd.Sections))
	b.WriteString(hwpmlHeadBody)
	b.WriteString("  </HEAD>\n")
	b.WriteString("  <BODY>\n")
	for i, sec := range nd.Sections {
		fmt.Fprintf(&b, `    <SECTION Id="%d">`+"\n", i)
		for _, blk := range sec.Blocks {
			if blk.Paragraph != nil {
				fmt.Fprintf(&b, `      <P ParaShape="0" Style="0"><TEXT CharShape="0"><CHAR>%s</CHAR></TEXT></P>`+"\n", docir.EscapeXML(blk.Paragraph.Text))
			} else if blk.Table != nil {
				b.WriteString(`      <P ParaShape="0" Style="0"><TEXT CharShape="0">`)
				writeHWPMLTable(&b, blk.Table)
				b.WriteString("</TEXT></P>\n")
			}
		}
		b.WriteString("    </SECTION>\n")
	}
	b.WriteString("  </BODY>\n")
	b.WriteString("</HWPML>\n")
	return []byte(b.String()), nil
}

// Decode parses an HWPML XML byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	doc := &docir.Document{}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "SECTION" {
			continue
		}
		secName := sectionLabel(se)
		blocks, err := parseSection(dec, secName)
		if err != nil {
			return nil, fmt.Errorf("section %s: %w", secName, err)
		}
		sec := docir.Section{Name: secName}
		for _, blk := range blocks {
			if blk.Paragraph != "" {
				sec.Blocks = append(sec.Blocks, docir.Block{
					Paragraph: &docir.Paragraph{Text: blk.Paragraph},
				})
			} else if blk.Sheet != nil {
				sec.Blocks = append(sec.Blocks, docir.Block{
					Table: docir.SheetToTable(blk.Sheet),
				})
			}
		}
		doc.Sections = append(doc.Sections, sec)
	}
	return doc.Normalize(), nil
}

// WriteFile encodes doc as HWPML (.hml) and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes an HWPML (.hml) file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromMarkdown(md))
}

func writeHWPMLTable(b *strings.Builder, t *docir.Table) {
	fmt.Fprintf(b, `<TABLE RowCount="%d" ColCount="%d">`, t.Rows, t.Cols)
	byRow := make(map[int][]docir.Cell)
	for _, c := range t.Cells {
		byRow[c.Row] = append(byRow[c.Row], c)
	}
	for r := 0; r < t.Rows; r++ {
		rowCells := byRow[r]
		sort.Slice(rowCells, func(i, j int) bool { return rowCells[i].Col < rowCells[j].Col })
		b.WriteString("<ROW>")
		for _, c := range rowCells {
			rs := c.RowSpan
			if rs < 1 {
				rs = 1
			}
			cs := c.ColSpan
			if cs < 1 {
				cs = 1
			}
			fmt.Fprintf(b, `<CELL ColAddr="%d" RowAddr="%d" ColSpan="%d" RowSpan="%d"><PARALIST><P><TEXT><CHAR>%s</CHAR></TEXT></P></PARALIST></CELL>`,
				c.Col, c.Row, cs, rs, docir.EscapeXML(c.Text))
		}
		b.WriteString("</ROW>")
	}
	b.WriteString("</TABLE>")
}

const hwpmlHeadBody = `    <DOCSUMMARY><TITLE/></DOCSUMMARY>
    <DOCSETTING>
      <BEGINNUMBER Endnote="1" Equation="1" Footnote="1" Page="1" Picture="1" Table="1"/>
      <CARETPOS List="0" Para="0" Pos="0"/>
    </DOCSETTING>
    <MAPPINGTABLE>
      <FACENAMELIST>
        <FONTFACE Count="1" Lang="Hangul"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="Latin"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="Hanja"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="Japanese"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="Other"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="Symbol"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
        <FONTFACE Count="1" Lang="User"><FONT Id="0" Name="함초롬바탕" Type="ttf"/></FONTFACE>
      </FACENAMELIST>
      <BORDERFILLLIST Count="2">
        <BORDERFILL Id="1" BackSlash="0" CounterBackSlash="0" CounterSlash="0" CrookedSlash="0" Shadow="false" Slash="0" ThreeD="false">
          <LEFTBORDER Type="None" Width="0.1mm"/><RIGHTBORDER Type="None" Width="0.1mm"/>
          <TOPBORDER Type="None" Width="0.1mm"/><BOTTOMBORDER Type="None" Width="0.1mm"/>
        </BORDERFILL>
        <BORDERFILL Id="2" BackSlash="0" CounterBackSlash="0" CounterSlash="0" CrookedSlash="0" Shadow="false" Slash="0" ThreeD="false">
          <LEFTBORDER Type="Solid" Width="0.12mm"/><RIGHTBORDER Type="Solid" Width="0.12mm"/>
          <TOPBORDER Type="Solid" Width="0.12mm"/><BOTTOMBORDER Type="Solid" Width="0.12mm"/>
        </BORDERFILL>
      </BORDERFILLLIST>
      <CHARSHAPELIST Count="1">
        <CHARSHAPE BorderFillId="1" Height="1000" Id="0" ShadeColor="4294967295" SymMark="0" TextColor="0" UseFontSpace="false" UseKerning="false">
          <FONTID Hangul="0" Hanja="0" Japanese="0" Latin="0" Other="0" Symbol="0" User="0"/>
          <RATIO Hangul="100" Hanja="100" Japanese="100" Latin="100" Other="100" Symbol="100" User="100"/>
          <CHARSPACING Hangul="0" Hanja="0" Japanese="0" Latin="0" Other="0" Symbol="0" User="0"/>
          <RELSIZE Hangul="100" Hanja="100" Japanese="100" Latin="100" Other="100" Symbol="100" User="100"/>
          <CHAROFFSET Hangul="0" Hanja="0" Japanese="0" Latin="0" Other="0" Symbol="0" User="0"/>
        </CHARSHAPE>
      </CHARSHAPELIST>
      <TABDEFLIST Count="1"><TABDEF AutoTabLeft="false" AutoTabRight="false" Id="0"/></TABDEFLIST>
      <PARASHAPELIST Count="1">
        <PARASHAPE Align="Justify" BreakLatinWord="KeepWord" BreakNonLatinWord="true" Condense="0" FontLineHeight="false" HeadingType="None" Id="0" KeepLines="false" KeepWithNext="false" Level="0" PageBreakBefore="false" SnapToGrid="true" TabDef="0" VerAlign="Baseline" WidowOrphan="false">
          <PARAMARGIN Indent="0" Left="0" LineSpacing="160" LineSpacingType="Percent" Next="0" Prev="0" Right="0"/>
          <PARABORDER BorderFill="1" Connect="false" IgnoreMargin="false"/>
        </PARASHAPE>
      </PARASHAPELIST>
      <STYLELIST Count="1">
        <STYLE CharShape="0" EngName="Normal" Id="0" LangId="1042" LockForm="0" Name="바탕글" NextStyle="0" ParaShape="0" Type="Para"/>
      </STYLELIST>
    </MAPPINGTABLE>
`
