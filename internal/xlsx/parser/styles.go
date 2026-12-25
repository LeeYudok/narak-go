package parser

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

// styleSheet holds the parsed pieces of xl/styles.xml that decide how a cell's
// stored value is displayed: shared number formats and, per cell style, the
// id of the format that applies to it.
type styleSheet struct {
	numFmts     map[int]string // numFmtId -> format code (built-in + custom)
	cellFormats []int          // cellXfs/xf: index -> numFmtId
}

// isDateFmt reports whether a number-format id denotes a date/time format.
// Excel's built-in date/time ids are 14..22 and 45..47; any custom format
// whose code contains a real date token (y/d/h/s, or an explicit mm:ss) is
// also treated as a date. A lone 'm' is ambiguous (month vs. minute) and is
// only accepted beside a y or d, otherwise columns of plain numbers would be
// mistaken for dates.
func isDateFmt(id int, code string) bool {
	if id >= 14 && id <= 22 {
		return true
	}
	if id >= 45 && id <= 47 {
		return true
	}
	s := stripFmtLiterals(code)
	hasY := strings.Contains(s, "y")
	hasD := strings.Contains(s, "d")
	hasH := strings.Contains(s, "h")
	hasS := strings.Contains(s, "s")
	if hasY || hasD || hasH || hasS {
		return true
	}
	// "mm:ss" style time-only formats carry neither y nor d.
	return strings.Contains(s, "mm:") || strings.Contains(s, "ss")
}

// stripFmtLiterals removes the quoted/escaped literal parts of a number
// format so tokens like y/m/d/h/s are not hidden by the text around them.
func stripFmtLiterals(code string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c == '\\' && i+1 < len(code) {
			i++
			continue
		}
		if c == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		b.WriteByte(c)
	}
	return strings.ToLower(b.String())
}

// parseStyles reads xl/styles.xml and returns the style sheet, or a zero
// value when the part is absent so callers can degrade to raw numbers.
func parseStyles(zr *zip.ReadCloser) styleSheet {
	ss := styleSheet{numFmts: map[int]string{}}
	for _, zf := range zr.File {
		if zf.Name != "xl/styles.xml" {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return ss
		}
		defer rc.Close()
		ss.parse(rc)
		break
	}
	return ss
}

func (ss *styleSheet) parse(r io.Reader) {
	if ss.numFmts == nil {
		ss.numFmts = map[int]string{}
	}
	dec := xml.NewDecoder(r)
	var (
		curNumFmtID  int
		curNumFmt    string
		cellStyleXfs bool // inside <cellStyleXfs>, whose <xf> must be ignored
		inNumFmt     bool
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmt":
				inNumFmt = true
				curNumFmtID = -1
				curNumFmt = ""
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "numFmtId":
						if n, e := strconv.Atoi(a.Value); e == nil {
							curNumFmtID = n
						}
					case "formatCode":
						curNumFmt = a.Value
					}
				}
			case "cellStyleXfs":
				cellStyleXfs = true
			case "cellXfs":
				cellStyleXfs = false
			case "xf":
				// Only <cellXfs> entries apply to cells; the <cellStyleXfs>
				// block echoes <xf> too and must not feed the cell style table.
				if cellStyleXfs {
					continue
				}
				nfid := 0
				seen := false
				for _, a := range t.Attr {
					if a.Name.Local == "numFmtId" {
						if n, e := strconv.Atoi(a.Value); e == nil {
							nfid = n
							seen = true
						}
					}
				}
				if seen {
					ss.cellFormats = append(ss.cellFormats, nfid)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "numFmt" && inNumFmt && curNumFmtID >= 0 && curNumFmt != "" {
				ss.numFmts[curNumFmtID] = curNumFmt
				inNumFmt = false
			}
		case xml.CharData:
			if inNumFmt {
				curNumFmt += string(t)
			}
		}
	}
}

// formatID returns the number format id that applies to a cell style index.
func (ss *styleSheet) formatID(style int) int {
	if style < 0 || style >= len(ss.cellFormats) {
		return 0 // General
	}
	return ss.cellFormats[style]
}

// isDateStyle reports whether the cell style renders as a date/time.
func (ss *styleSheet) isDateStyle(style int) bool {
	id := ss.formatID(style)
	code := ss.numFmts[id]
	if id >= 14 && id <= 22 || id >= 45 && id <= 47 {
		return true
	}
	return isDateFmt(id, code)
}

// displayFormat returns a format-code-derived layout token for the date
// formatter. For now this supports the common Korean/Excel date layouts.
func (ss *styleSheet) dateLayout(style int) string {
	id := ss.formatID(style)
	code := ss.numFmts[id]
	return dateLayoutFromCode(id, code)
}
