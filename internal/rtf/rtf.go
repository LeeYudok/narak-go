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
	"unicode/utf16"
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
	buf  []byte
	// saved is the formatting to return to when the group closes.
	saved format
	// fonts marks the font table, which is read but not shown.
	fonts bool
}

// format is the character and paragraph state that an RTF group restores.
type format struct {
	codepage int
	uc       int  // \ucN fallback character count
	intbl    bool // the paragraph belongs to a table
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

	ansiCP := 1252
	explicitCP := false
	cur := format{codepage: ansiCP, uc: 1}
	fontCP := map[int]int{} // font number to code page
	fontNum, defaultFont := 0, 0
	setFont := func(n int) {
		cur.codepage = ansiCP
		if cp, ok := fontCP[n]; ok {
			cur.codepage = cp
		}
	}
	var highSurrogate rune
	// Most files are pure ASCII. Bytes above it are text in the code page,
	// unless the whole file is UTF-8.
	isUTF8 := utf8.ValidString(s)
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
			capF.buf = append(capF.buf, str...)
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
			var one strings.Builder
			writeRune(&one, r)
			capF.buf = append(capF.buf, one.String()...)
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
		codepage := cur.codepage
		if len(hexBuf) == 1 && openPair(hexBuf, codepage) {
			codepage = 1252 // half a character: writers put single bullets this way
		}
		decoded := textenc.DecodeCodePage(hexBuf, codepage)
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

	// leaveTable ends the table and moves text that turned out not to be a
	// cell to the body.
	leaveTable := func() {
		text := strings.TrimSpace(cellBuf.String())
		flushTable()
		body.WriteString(text)
	}
	newLine := func() {
		if inSkip(frames) {
			return
		}
		if inTable && activeCapture() == nil {
			if cur.intbl || len(curRow) > 0 {
				if cellBuf.Len() > 0 {
					cellBuf.WriteByte(' ')
				}
				return
			}
			leaveTable()
		}
		writeStr("\n")
	}

	i := 0
	n := len(s)
	isRTF := strings.HasPrefix(s, `{\rtf`)
	for i < n {
		if isRTF && i > 0 && len(frames) == 0 {
			break // whatever follows the document group is not text
		}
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
				if nc == '\\' && openPair(hexBuf, cur.codepage) {
					hexBuf = append(hexBuf, nc)
					i++
					break
				}
				flushHex()
				writeChar(rune(nc))
				i++
			case nc == '\n' || nc == '\r': // same as \par
				flushHex()
				newLine()
				i++
				if nc == '\r' && i < n && s[i] == '\n' {
					i++
				}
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
				// The header sets encodings even though its text is skipped.
				switch {
				case word == "ansicpg" && hasParam && param > 0:
					ansiCP, explicitCP = param, true
					cur.codepage = param
					continue
				case word == "deff" && hasParam:
					defaultFont = param
					continue
				case word == "f" && hasParam:
					fontNum = param
					if !inFontTable(frames) {
						setFont(param)
					}
					continue
				case word == "fcharset" && hasParam && inFontTable(frames):
					// Charset 0 only says "ANSI", so the document's code page holds.
					if cp, ok := textenc.CodePageForCharset(param); ok && param != 0 {
						fontCP[fontNum] = cp
						if cp == 949 && !explicitCP {
							ansiCP, cur.codepage = cp, cp
						}
					}
					continue
				case word == "bin" && hasParam && param > 0:
					i = min(n, i+param)
					continue
				}
				skip := inSkip(frames)
				switch word {
				case "u":
					if hasParam {
						r := rune(uint16(int16(param)))
						switch {
						case skip:
						case utf16.IsSurrogate(r) && r < 0xDC00:
							highSurrogate = r
						case utf16.IsSurrogate(r):
							writeChar(utf16.DecodeRune(highSurrogate, r))
							highSurrogate = 0
						default:
							writeChar(textenc.SymbolRune(r))
						}
					}
					skipFallback(s, &i, cur.uc)
				case "uc":
					if hasParam && param >= 0 {
						cur.uc = param
					}
				case "plain":
					setFont(defaultFont)
				case "trowd":
					if !skip && activeCapture() == nil {
						if inTable && !cur.intbl && len(curRow) == 0 && strings.TrimSpace(cellBuf.String()) != "" {
							leaveTable()
							body.WriteByte('\n')
						}
						// Word repeats the row definition right before \row, so
						// the cells read so far stay.
						inTable = true
					}
				case "intbl":
					if !skip && activeCapture() == nil {
						cur.intbl = true
						if !inTable && body.Len() > 0 && !strings.HasSuffix(body.String(), "\n") {
							body.WriteByte('\n')
						}
						inTable = true
					}
				case "pard":
					cur.intbl = false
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
					newLine()
				case "tab":
					if !skip {
						writeStr("\t")
					}
				case "page", "sect":
					if !skip {
						if inTable && activeCapture() == nil {
							leaveTable()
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
			opened := len(frames)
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
			frames[opened].saved = cur
			frames[opened].fonts = dest == "fonttbl"
			i++
		case c == '}':
			flushHex()
			if len(frames) > 0 {
				fr := frames[len(frames)-1]
				frames = frames[:len(frames)-1]
				cur = fr.saved
				if fr.fonts && !inFontTable(frames) {
					setFont(defaultFont) // text may start without choosing a font
				}
				switch fr.kind {
				case frameFldrslt:
					if fr.url != "" {
						writeStr(" (" + fr.url + ")")
					}
				case frameFootnote:
					if txt := cleanLine(string(fr.buf)); txt != "" {
						footnotes = append(footnotes, txt)
						writeStr("[^" + strconv.Itoa(len(footnotes)) + "]")
					}
				case frameHeader:
					if txt := cleanLine(string(fr.buf)); txt != "" && !seenHeader[txt] {
						seenHeader[txt] = true
						headers = append(headers, txt)
					}
				case frameFooter:
					if txt := cleanLine(string(fr.buf)); txt != "" && !seenFooter[txt] {
						seenFooter[txt] = true
						footers = append(footers, txt)
					}
				}
			}
			i++
		default:
			if c >= utf8.RuneSelf && !isUTF8 || c >= 0x40 && openPair(hexBuf, cur.codepage) {
				if !inSkip(frames) {
					hexBuf = append(hexBuf, c)
				}
				i++
				break
			}
			if c == '\n' || c == '\r' { // line breaks in the source mean nothing
				i++
				break
			}
			flushHex()
			r, sz := utf8.DecodeRuneInString(s[i:])
			if !inSkip(frames) {
				writeChar(r)
			}
			i += sz
		}
	}
	flushHex()
	if inTable {
		if len(curRow) > 0 { // the file ends inside a row
			curRow = append(curRow, strings.TrimSpace(cellBuf.String()))
			tableRows = append(tableRows, curRow)
			cellBuf.Reset()
		}
		leaveTable()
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

// openPair reports whether raw ends with the first half of a double-byte
// character. Its second half may be written as a plain letter.
func openPair(raw []byte, codepage int) bool {
	switch codepage {
	case 932, 936, 949, 950:
	default:
		return false
	}
	open := false
	for _, b := range raw {
		open = !open && b >= 0x81 && b <= 0xFE && (codepage != 932 || b < 0xA1 || b > 0xDF)
	}
	return open
}

// inFontTable reports whether the innermost groups belong to the font table.
func inFontTable(frames []frame) bool {
	for _, f := range frames {
		if f.fonts {
			return true
		}
	}
	return false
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
		"latentstyles", "sp", "filetbl", "revtbl", "rsidtbl", "objclass", "objname", "colorschememapping", "ftnsep", "aftnsep":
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
	case '\r', 0:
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
