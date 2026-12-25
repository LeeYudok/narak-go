// Package rtf extracts structured Markdown from Rich Text Format (.rtf) files
// using only the Go standard library and internal/textenc.
//
// Supported: \uN Unicode runs, \ansicpg / \fcharset129 CP949 & CP1252 \'hh
// decoding, \trowd/\intbl Markdown tables, hyperlinks, footnotes, headers,
// footers, shape text boxes (\shptxt), and paragraph/line breaks.
package rtf

import (
	"narak/internal/docir"
	"narak/internal/textenc"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type frameKind int

const (
	frameNormal frameKind = iota
	frameSkip
	frameFldrslt
	frameFootnote
	frameHeader
	frameFooter
)

type frame struct {
	kind frameKind
	url  string // for frameFldrslt: the captured hyperlink target
	buf  strings.Builder
}

// ConvertFile extracts Markdown from an .rtf file and writes it to outDir.
func ConvertFile(path, outDir string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := extract(string(b))
	out := docir.MarkdownOutPath(path, outDir)
	return os.WriteFile(out, []byte(text), 0o644)
}

// extract tokenises the RTF markup and returns structured Markdown text.
func extract(s string) string {
	var body strings.Builder
	var hexBuf []byte
	var headers, footers, footnotes []string
	seenHeader := make(map[string]bool)
	seenFooter := make(map[string]bool)

	// Table state for explicit \trowd / \intbl tables.
	inTable := false
	var tableRows [][]string
	var curRow []string
	var cellBuf strings.Builder

	codepage := 1252
	explicitCP := false
	uc := 1 // \ucN fallback character count
	linkURL := ""
	frames := []frame{}

	activeCapture := func() *frame {
		for idx := len(frames) - 1; idx >= 0; idx-- {
			switch frames[idx].kind {
			case frameFootnote, frameHeader, frameFooter:
				return &frames[idx]
			}
		}
		return nil
	}

	writeStr := func(str string) {
		if str == "" || inSkip(frames) {
			return
		}
		if capF := activeCapture(); capF != nil {
			capF.buf.WriteString(str)
			return
		}
		if inTable {
			cellBuf.WriteString(str)
			return
		}
		body.WriteString(str)
	}

	writeChar := func(r rune) {
		if inSkip(frames) {
			return
		}
		if capF := activeCapture(); capF != nil {
			writeRune(&capF.buf, r)
			return
		}
		if inTable {
			writeRune(&cellBuf, r)
			return
		}
		writeRune(&body, r)
	}

	flushHex := func() {
		if len(hexBuf) == 0 {
			return
		}
		decoded := decodeRTFHex(hexBuf, codepage)
		hexBuf = hexBuf[:0]
		writeStr(decoded)
	}

	flushTable := func() {
		if len(tableRows) == 0 {
			inTable = false
			curRow = nil
			cellBuf.Reset()
			return
		}
		md := renderRTFTable(tableRows)
		if md != "" {
			if body.Len() > 0 && !strings.HasSuffix(body.String(), "\n") {
				body.WriteByte('\n')
			}
			body.WriteString(md)
			body.WriteByte('\n')
		}
		tableRows = nil
		curRow = nil
		cellBuf.Reset()
		inTable = false
	}

	i := 0
	n := len(s)
	for i < n {
		c := s[i]
		switch {
		case c == '\\':
			i++
			if i >= n {
				break
			}
			nc := s[i]
			switch {
			case nc == '\'':
				// hex escape \'hh
				if i+2 < n {
					v := 0
					ok := true
					for k := 1; k <= 2; k++ {
						val := hexVal(s[i+k])
						if val < 0 {
							ok = false
							break
						}
						v = v<<4 | val
					}
					if ok {
						if !inSkip(frames) {
							hexBuf = append(hexBuf, byte(v))
						}
						i += 3
					} else {
						flushHex()
						i++
					}
				} else {
					flushHex()
					i++
				}
			case nc == '{' || nc == '}' || nc == '\\':
				flushHex()
				writeChar(rune(nc))
				i++
			case nc == '~':
				flushHex()
				writeChar(' ')
				i++
			case nc == '_':
				flushHex()
				writeChar('-')
				i++
			case nc == '-':
				flushHex()
				i++
			case isLetter(nc):
				flushHex()
				// control word
				j := i
				for j < n && isLetter(s[j]) {
					j++
				}
				word := s[i:j]
				i = j
				// optional numeric parameter
				param, hasParam := 0, false
				if i < n && (s[i] == '-' || s[i] == '+') {
					hasParam = true
					neg := s[i] == '-'
					i++
					num := 0
					for i < n && isDigit(s[i]) {
						num = num*10 + int(s[i]-'0')
						i++
					}
					if neg {
						num = -num
					}
					param = num
				} else if i < n && isDigit(s[i]) {
					hasParam = true
					num := 0
					for i < n && isDigit(s[i]) {
						num = num*10 + int(s[i]-'0')
						i++
					}
					param = num
				}
				// consume the delimiting space (never output it)
				if i < n && s[i] == ' ' {
					i++
				}
				// Track codepage even inside fonttbl/header.
				if word == "ansicpg" && hasParam && param > 0 {
					codepage = param
					explicitCP = true
					continue
				}
				if word == "fcharset" && hasParam && param == 129 && !explicitCP {
					codepage = 949
					continue
				}
				skip := inSkip(frames)
				switch word {
				case "u":
					if hasParam {
						r := uint16(int16(param))
						if !skip {
							writeChar(rune(r))
						}
					}
					skipFallback(s, &i, uc)
				case "uc":
					if hasParam && param > 0 {
						uc = param
					}
				case "trowd":
					if !skip && activeCapture() == nil {
						inTable = true
						curRow = nil
						cellBuf.Reset()
					}
				case "intbl":
					if !skip && activeCapture() == nil {
						inTable = true
					}
				case "pard":
					if !skip && activeCapture() == nil && inTable && len(curRow) == 0 && strings.TrimSpace(cellBuf.String()) == "" && len(tableRows) > 0 {
						// Only flush if next tokens are not \intbl/\trowd; peek ahead briefly.
						if !upcomingTableControl(s, i) {
							flushTable()
						}
					}
				case "cell":
					if !skip {
						if inTable && activeCapture() == nil {
							curRow = append(curRow, strings.TrimSpace(cellBuf.String()))
							cellBuf.Reset()
						} else {
							writeStr("\t")
						}
					}
				case "row":
					if !skip {
						if inTable && activeCapture() == nil {
							if txt := strings.TrimSpace(cellBuf.String()); txt != "" {
								curRow = append(curRow, txt)
								cellBuf.Reset()
							}
							if len(curRow) > 0 {
								tableRows = append(tableRows, curRow)
								curRow = nil
							}
						} else {
							writeStr("\n")
						}
					}
				case "par", "line":
					if !skip {
						if inTable && activeCapture() == nil {
							if cellBuf.Len() > 0 {
								cellBuf.WriteByte(' ')
							}
						} else {
							if len(tableRows) > 0 && !inTable {
								flushTable()
							}
							writeStr("\n")
						}
					}
				case "tab":
					if !skip {
						writeStr("\t")
					}
				case "page", "sect":
					if !skip {
						if inTable && activeCapture() == nil {
							flushTable()
						}
						writeStr("\n\n")
					}
				case "emdash":
					writeChar('—')
				case "endash":
					writeChar('–')
				case "bulletsign", "bullet":
					writeChar('•')
				case "lquote":
					writeChar('‘')
				case "rquote":
					writeChar('’')
				case "ldblquote":
					writeChar('“')
				case "rdblquote":
					writeChar('”')
				case "enspace", "emspace", "qmspace":
					writeChar(' ')
				}
			default:
				flushHex()
				i++
			}
		case c == '{':
			flushHex()
			dest, ignorable := groupDest(s, i+1)
			switch dest {
			case "fldinst":
				if end := findGroupEnd(s, i+1); end > i {
					if u := firstQuoted(s[i+1 : end]); u != "" {
						linkURL = u
					}
				}
				frames = append(frames, frame{kind: frameSkip})
			case "fldrslt":
				frames = append(frames, frame{kind: frameFldrslt, url: linkURL})
				linkURL = ""
			case "footnote":
				frames = append(frames, frame{kind: frameFootnote})
			case "header", "headerl", "headerr", "headerf":
				frames = append(frames, frame{kind: frameHeader})
			case "footer", "footerl", "footerr", "footerf":
				frames = append(frames, frame{kind: frameFooter})
			case "shptxt":
				if !inSkip(frames) && activeCapture() == nil && body.Len() > 0 {
					body.WriteByte('\n')
				}
				frames = append(frames, frame{kind: frameNormal})
			case "shpinst":
				frames = append(frames, frame{kind: frameNormal})
			default:
				if ignorable || skipDest(dest) {
					frames = append(frames, frame{kind: frameSkip})
				} else {
					frames = append(frames, frame{kind: frameNormal})
				}
			}
			i++
		case c == '}':
			flushHex()
			if len(frames) > 0 {
				fr := frames[len(frames)-1]
				frames = frames[:len(frames)-1]
				switch fr.kind {
				case frameFldrslt:
					if fr.url != "" {
						writeStr(" (" + fr.url + ")")
					}
				case frameFootnote:
					if txt := cleanLine(fr.buf.String()); txt != "" {
						footnotes = append(footnotes, txt)
						writeStr("[^" + strconv.Itoa(len(footnotes)) + "]")
					}
				case frameHeader:
					if txt := cleanLine(fr.buf.String()); txt != "" && !seenHeader[txt] {
						seenHeader[txt] = true
						headers = append(headers, txt)
					}
				case frameFooter:
					if txt := cleanLine(fr.buf.String()); txt != "" && !seenFooter[txt] {
						seenFooter[txt] = true
						footers = append(footers, txt)
					}
				}
			}
			i++
		default:
			flushHex()
			r, sz := utf8.DecodeRuneInString(s[i:])
			if !inSkip(frames) {
				writeChar(r)
			}
			i += sz
		}
	}
	flushHex()
	if len(tableRows) > 0 {
		flushTable()
	}

	var out strings.Builder
	for _, h := range headers {
		out.WriteString("> " + h + "\n\n")
	}
	if bodyTxt := strings.TrimSpace(normalize(strings.TrimSpace(body.String()))); bodyTxt != "" {
		out.WriteString(bodyTxt)
		out.WriteByte('\n')
	}
	if len(footnotes) > 0 {
		out.WriteByte('\n')
		for idx, fn := range footnotes {
			out.WriteString("[^" + strconv.Itoa(idx+1) + "]: " + fn + "\n")
		}
	}
	for _, ft := range footers {
		out.WriteString("\n> " + ft + "\n")
	}
	res := out.String()
	if res == "" {
		return "\n"
	}
	return res
}

func upcomingTableControl(s string, i int) bool {
	limit := i + 120
	if limit > len(s) {
		limit = len(s)
	}
	chunk := s[i:limit]
	if idx := strings.IndexByte(chunk, '\n'); idx >= 0 {
		chunk = chunk[:idx]
	}
	return strings.Contains(chunk, `\intbl`) || strings.Contains(chunk, `\trowd`)
}

func decodeRTFHex(raw []byte, codepage int) string {
	if codepage == 949 {
		for _, b := range raw {
			if b >= 0x80 {
				return string(textenc.ToUTF8(raw))
			}
		}
	}
	var sb strings.Builder
	for _, b := range raw {
		sb.WriteRune(cp1252Rune(b))
	}
	return sb.String()
}

var cp1252High = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func cp1252Rune(b byte) rune {
	if b >= 0x80 && b <= 0x9F {
		return cp1252High[b-0x80]
	}
	return rune(b)
}

func renderRTFTable(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	for i, r := range rows {
		cells := make([]string, cols)
		for j := 0; j < cols; j++ {
			if j < len(r) {
				c := strings.ReplaceAll(r[j], "|", `\|`)
				c = strings.Join(strings.Fields(c), " ")
				cells[j] = c
			}
		}
		b.WriteString("|" + strings.Join(cells, "|") + "|\n")
		if i == 0 {
			b.WriteString("|" + strings.Repeat("---|", cols) + "\n")
		}
	}
	return b.String()
}

func cleanLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// inSkip reports whether the innermost group or any of its ancestors is a
// destination that should be omitted from the output.
func inSkip(frames []frame) bool {
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].kind == frameSkip {
			return true
		}
	}
	return false
}

// groupDest returns the destination control word that opens the group starting
// just after '{' at i, and reports whether it carries the "\*" ignorable marker.
func groupDest(s string, i int) (string, bool) {
	n := len(s)
	ignorable := false
	if i < n && s[i] == '\\' {
		i++
		if i < n && s[i] == '*' {
			ignorable = true
			i++
			if i < n && s[i] == '\\' {
				i++
			}
		}
		start := i
		for i < n && isLetter(s[i]) {
			i++
		}
		return s[start:i], ignorable
	}
	return "", false
}

// findGroupEnd returns the byte index of the '}' that closes the group whose
// '{' is at from-1, i.e. scanning from `from`.
func findGroupEnd(s string, from int) int {
	depth := 0
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return len(s)
}

// firstQuoted returns the first double-quoted string inside s.
func firstQuoted(s string) string {
	q := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			if q < 0 {
				q = i + 1
			} else {
				return s[q:i]
			}
		}
	}
	return ""
}

// skipDest reports whether a destination group d is metadata that should not
// appear in the extracted text.
func skipDest(d string) bool {
	switch d {
	case "fonttbl", "colortbl", "stylesheet", "info", "generator",
		"userprops", "listtable", "listoverridetable", "pict",
		"annotation", "atndate", "atnid", "atnauthor", "atnref", "atrfstart", "atrfend",
		"pnseclvl", "pntxta", "pntxtb", "listlevel", "leveltext", "levelnumbers",
		"datastore", "xmlnstbl", "shprslt", "nonshppict",
		"datafield", "themedata", "objdata", "bkmkstart", "bkmkend", "xe", "tc",
		"latentstyles", "colorschememapping", "ftnsep", "aftnsep":
		return true
	}
	return false
}

// skipFallback advances i past n logical character slots (each \'hh counts as
// one slot), the ANSI fallback text after a \uN escape.
func skipFallback(s string, i *int, n int) {
	l := len(s)
	for k := 0; k < n && *i < l; k++ {
		if s[*i] == '\\' && *i+1 < l && (s[*i+1] == '\'' || s[*i+1] == '\\') {
			if s[*i+1] == '\'' {
				*i += 4
			} else {
				j := *i + 1
				for j < l && isLetter(s[j]) {
					j++
				}
				if j < l && (s[j] == '-' || s[j] == '+') {
					j++
				}
				for j < l && isDigit(s[j]) {
					j++
				}
				*i = j
			}
		} else {
			*i++
		}
	}
}

func hexVal(c uint8) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func isDigit(c uint8) bool { return c >= '0' && c <= '9' }
func isLetter(c uint8) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func writeRune(b *strings.Builder, r rune) {
	switch r {
	case '\r':
		return
	case '\n':
		b.WriteByte(' ')
		return
	}
	b.WriteRune(r)
}

// normalize collapses whitespace and trims each line so the extracted text
// reads as flowing paragraphs rather than one token per source line.
func normalize(s string) string {
	var b strings.Builder
	any := false
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		line = strings.TrimLeft(line, " \t")
		if any {
			b.WriteByte('\n')
		}
		b.WriteString(line)
		any = true
	}
	res := b.String()
	var out strings.Builder
	strip := func(c byte) bool {
		switch c {
		case '.', ',', ':', ';', '!', '?', ')':
			return true
		}
		return false
	}
	for i := 0; i < len(res); i++ {
		if res[i] == ' ' && i+1 < len(res) && strip(res[i+1]) {
			continue
		}
		out.WriteByte(res[i])
	}
	return out.String() + "\n"
}
