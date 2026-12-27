package hwp

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/eqedit"
)

// numberFormats names the number shapes of spec 표 41 by code.
var numberFormats = [...]string{
	"digit", "circled_digit", "roman_capital", "roman_small", "latin_capital", "latin_small",
	"circled_latin_capital", "circled_latin_small", "hangul_syllable", "circled_hangul_syllable",
	"hangul_jamo", "circled_hangul_jamo", "hangul_phonetic", "ideograph", "circled_ideograph",
	"decagon_circle", "decagon_circle_hanja",
}

func numberFormat(code uint32) string {
	if code < uint32(len(numberFormats)) {
		return numberFormats[code]
	}
	return numberFormats[0]
}

// paraMarks holds the number or bullet drawn in front of each paragraph,
// keyed by its PARA_HEADER record.
type paraMarks map[*Record]string

// paragraphMarks numbers every paragraph of the document in reading order.
// Running headers, footers and hidden comments keep out of the count.
func paragraphMarks(doc *Document) paraMarks {
	styles := DecodeDocStyles(doc.DocInfo)
	counter := docir.NewListCounter(listDefs(styles))
	marks := paraMarks{}
	for _, section := range doc.Sections {
		_, outlineID := SectionTextLayout(section)
		marks.add(section, styles, counter, int(outlineID))
	}
	return marks
}

func (m paraMarks) add(recs []*Record, styles DocStyles, counter *docir.ListCounter, outlineID int) {
	for _, r := range recs {
		if r.Tag == TagCtrlHeader {
			switch CtrlID(r.Data) {
			case "head", "foot", "tcmt":
				continue
			}
		}
		if r.Tag == TagParaHeader && len(r.Data) >= 10 {
			if ps, ok := styles.ParaShapeByID(binary.LittleEndian.Uint16(r.Data[8:])); ok {
				if mark := counter.Marker(headTypes[ps.HeadType&3], int(ps.HeadID), int(ps.HeadLevel), outlineID); mark != "" {
					m[r] = mark
				}
			}
		}
		m.add(r.Children, styles, counter, outlineID)
	}
}

var headTypes = [4]string{"", "outline", "number", "bullet"}

// listDefs converts the numbering and bullet definitions of DocInfo.
func listDefs(styles DocStyles) ([]docir.NumberingDef, []docir.BulletDef) {
	numberings := make([]docir.NumberingDef, len(styles.Numberings))
	for i, n := range styles.Numberings {
		numberings[i].Levels = make([]docir.NumberingLevel, len(n.Levels))
		for k, l := range n.Levels {
			numberings[i].Levels[k] = docir.NumberingLevel{
				Start: int(min(l.Start, 1<<20)), Format: l.Format, NumFormat: numberFormat(l.Attr >> 5 & 31),
			}
		}
	}
	bullets := make([]docir.BulletDef, len(styles.Bullets))
	for i, r := range styles.Bullets {
		if r != 0 {
			bullets[i].Char = string(r)
		}
	}
	return numberings, bullets
}

// text returns a paragraph as it reads on the page: its number or bullet, and
// its characters with the text of inline controls where they are anchored.
func (m paraMarks) text(p *Paragraph) string {
	text := docText(inlineText(p))
	if mark := m[p.Record]; mark != "" && text != "" {
		return mark + " " + text
	}
	return text
}

// inlineText is p.Text with the characters that controls draw in the line:
// object numbers, overlapped characters, ruby base text and form captions.
func inlineText(p *Paragraph) string {
	if p.Record == nil {
		return p.Text
	}
	var anchors []int
	for _, c := range p.Controls {
		if c.Extended() {
			anchors = append(anchors, TextPos(p.Controls, c.Pos))
		}
	}
	units := utf16.Encode([]rune(p.Text))
	var b strings.Builder
	done, i := 0, 0
	for _, r := range p.Record.Children {
		if r.Tag != TagCtrlHeader {
			continue
		}
		if i == len(anchors) {
			break
		}
		at := min(max(anchors[i], done), len(units))
		i++
		if text := controlText(r); text != "" {
			b.WriteString(string(utf16.Decode(units[done:at])))
			b.WriteString(text)
			done = at
		}
	}
	if done == 0 && b.Len() == 0 {
		return p.Text
	}
	b.WriteString(string(utf16.Decode(units[done:])))
	return b.String()
}

// controlText is the text a control draws in the line that anchors it.
func controlText(r *Record) string {
	switch CtrlID(r.Data) {
	case "atno":
		return objectNumber(r.Data)
	case "tcps": // 글자 겹침
		text, _ := docInfoString(r.Data[4:])
		return visible(text)
	case "tdut": // 덧말: the base text is kept only here
		text, _ := docInfoString(r.Data[4:])
		return visible(text)
	case "form":
		return formText(r)
	case "eqed":
		if script, ok := DecodeEqEdit(r); ok {
			return eqedit.ToInlineMarkdown(script)
		}
	case "fn  ":
		return noteReference(r.Data, "[^%d]")
	case "en  ":
		return noteReference(r.Data, "[^endnote-%d]")
	}
	return ""
}

// noteReference points at the note text written at the end of the section or
// document. A note without a stored number is labelled by its position there.
func noteReference(b []byte, label string) string {
	if len(b) < 6 {
		return ""
	}
	if n := binary.LittleEndian.Uint16(b[4:]); n > 0 {
		return fmt.Sprintf(label, n)
	}
	return ""
}

// visible drops the control characters of a stored string.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s)
}

// objectNumber is the number of a picture, table or equation caption (spec
// 표 144). Page numbers are not body text, and a note is labelled by its own
// number.
func objectNumber(b []byte) string {
	if len(b) < 16 {
		return ""
	}
	attrs := binary.LittleEndian.Uint32(b[4:])
	if kind := attrs & 15; kind < 3 || kind > 5 {
		return ""
	}
	side := func(at int) string { return visible(string(rune(binary.LittleEndian.Uint16(b[at:])))) }
	return side(12) + docir.FormatNumber(numberFormat(attrs>>4&255), int(binary.LittleEndian.Uint16(b[8:]))) + side(14)
}

// formText is the visible text of a form control: the caption of a button or
// check box, or the value of an edit or combo box. Its FORM_OBJECT record
// keeps the properties as "Name:type:value", with a length before a string.
func formText(ctrl *Record) string {
	rec := ctrl.Find(TagFormObject)
	if rec == nil || len(rec.Data) < 14 {
		return ""
	}
	units := make([]uint16, (len(rec.Data)-14)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(rec.Data[14+2*i:])
	}
	props := string(utf16.Decode(units))
	switch string(rec.Data[:4]) {
	case "tbc+", "tbr+":
		box := "☐ "
		if strings.Contains(props, " Value:int:1") {
			box = "☑ "
		}
		return box + formString(props, "Caption")
	case "tbp+":
		return formString(props, "Caption")
	case "tde+", "boc+":
		return formString(props, "Text")
	}
	return ""
}

// formString reads the wstring property name of a form object.
func formString(props, name string) string {
	_, rest, ok := strings.Cut(props, name+":wstring:")
	if !ok {
		return ""
	}
	size, value, _ := strings.Cut(rest, ":")
	n := 0
	for _, d := range size {
		if d < '0' || d > '9' || n > 1<<16 {
			return ""
		}
		n = n*10 + int(d-'0')
	}
	units := utf16.Encode([]rune(value))
	return visible(string(utf16.Decode(units[:min(n, len(units))])))
}
