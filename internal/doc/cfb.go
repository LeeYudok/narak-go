package doc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
	"narak/internal/textenc"
	"narak/internal/xls/cfb"
)

// ErrEncrypted reports a password-protected legacy .doc file.
var ErrEncrypted = errors.New("doc: password-encrypted document is not supported")

// extractDocument parses a legacy .doc binary via its CFB WordDocument +
// 0Table/1Table FIB and Piece Table (PlcPcd). When b is not a valid MS-DOC
// CFB/FIB (e.g. truncated files or raw UTF-16LE test buffers), it falls back
// cleanly to the heuristic extract() scanner.
func extractDocument(b []byte) (string, error) {
	cr, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return extract(b), nil
	}
	wdEntry := cr.Root.Find("WordDocument")
	if wdEntry == nil {
		return extract(b), nil
	}
	wd, err := readCFBStream(wdEntry)
	if err != nil || len(wd) < 34 {
		return extract(b), nil
	}
	wIdent := binary.LittleEndian.Uint16(wd[0:2])
	if wIdent == word95Ident || wIdent == word6Ident {
		if text, ok := extractWord95(wd); ok {
			return text, nil
		}
	}
	if wIdent != 0xA5EC {
		return extract(wd), nil
	}
	flags := binary.LittleEndian.Uint16(wd[10:12])
	if flags&0x0100 != 0 {
		return "", ErrEncrypted
	}
	tableName := "0Table"
	if flags&0x0200 != 0 {
		tableName = "1Table"
	}
	tblEntry := cr.Root.Find(tableName)
	if tblEntry == nil {
		return extract(wd), nil
	}
	tbl, err := readCFBStream(tblEntry)
	if err != nil {
		return extract(wd), nil
	}

	fib, ok := parseFIB(wd)
	if !ok {
		return extract(wd), nil
	}
	if uint64(fib.fcClx)+uint64(fib.lcbClx) > uint64(len(tbl)) || fib.lcbClx == 0 {
		return extract(wd), nil
	}
	units, ok := parsePieceTable(wd, tbl[fib.fcClx:fib.fcClx+fib.lcbClx])
	if !ok || len(units) == 0 {
		return extract(wd), nil
	}

	return renderFIBSubdocuments(units, fib), nil
}

func readCFBStream(e *cfb.Entry) ([]byte, error) {
	s, err := e.Open()
	if err != nil {
		return nil, err
	}
	return io.ReadAll(s)
}

type docFIB struct {
	ccpText uint32
	ccpFtn  uint32
	ccpHdd  uint32
	ccpMcr  uint32
	ccpAtn  uint32
	ccpEdn  uint32
	ccpTxbx uint32
	fcClx   uint32
	lcbClx  uint32
}

// parseFIB reads the Word 97-2003 File Information Block (FIB) character counts
// and Clx (Piece Table) offset/length.
func parseFIB(wd []byte) (docFIB, bool) {
	if len(wd) < 36 {
		return docFIB{}, false
	}
	csw := int(binary.LittleEndian.Uint16(wd[32:34]))
	pos := 34 + csw*2
	if pos+2 > len(wd) {
		return docFIB{}, false
	}
	cslw := int(binary.LittleEndian.Uint16(wd[pos : pos+2]))
	fibRgLwOff := pos + 2
	if cslw < 10 || fibRgLwOff+cslw*4+2 > len(wd) {
		return docFIB{}, false
	}
	var fib docFIB
	fib.ccpText = binary.LittleEndian.Uint32(wd[fibRgLwOff+12 : fibRgLwOff+16])
	fib.ccpFtn = binary.LittleEndian.Uint32(wd[fibRgLwOff+16 : fibRgLwOff+20])
	fib.ccpHdd = binary.LittleEndian.Uint32(wd[fibRgLwOff+20 : fibRgLwOff+24])
	fib.ccpMcr = binary.LittleEndian.Uint32(wd[fibRgLwOff+24 : fibRgLwOff+28])
	fib.ccpAtn = binary.LittleEndian.Uint32(wd[fibRgLwOff+28 : fibRgLwOff+32])
	fib.ccpEdn = binary.LittleEndian.Uint32(wd[fibRgLwOff+32 : fibRgLwOff+36])
	fib.ccpTxbx = binary.LittleEndian.Uint32(wd[fibRgLwOff+36 : fibRgLwOff+40])

	pos = fibRgLwOff + cslw*4
	cbRgFcLcb := int(binary.LittleEndian.Uint16(wd[pos : pos+2]))
	fcLcbOff := pos + 2
	// Entry 33 in FibRgFcLcb97 is (fcClx, lcbClx).
	const clxIndex = 33
	if cbRgFcLcb <= clxIndex || fcLcbOff+(clxIndex+1)*8 > len(wd) {
		return docFIB{}, false
	}
	fib.fcClx = binary.LittleEndian.Uint32(wd[fcLcbOff+clxIndex*8 : fcLcbOff+clxIndex*8+4])
	fib.lcbClx = binary.LittleEndian.Uint32(wd[fcLcbOff+clxIndex*8+4 : fcLcbOff+clxIndex*8+8])
	return fib, true
}

// parsePieceTable walks the Clx structure (skipping Prc entries and reading
// the Pcdt PlcPcd) to reassemble the logical UTF-16 character stream in order.
func parsePieceTable(wd, clx []byte) ([]uint16, bool) {
	pos := 0
	for pos < len(clx) {
		clxt := clx[pos]
		if clxt == 0x01 { // Prc: 1 byte + 2 byte cbGrpprl + data
			if pos+3 > len(clx) {
				return nil, false
			}
			cb := int(binary.LittleEndian.Uint16(clx[pos+1 : pos+3]))
			pos += 3 + cb
			continue
		}
		if clxt == 0x02 { // Pcdt: 1 byte + 4 byte lcb + PlcPcd
			if pos+5 > len(clx) {
				return nil, false
			}
			lcb := int(binary.LittleEndian.Uint32(clx[pos+1 : pos+5]))
			plcStart := pos + 5
			if lcb < 16 || plcStart+lcb > len(clx) {
				return nil, false
			}
			plc := clx[plcStart : plcStart+lcb]
			n := (len(plc) - 4) / 12
			if n <= 0 {
				return nil, false
			}
			var out []uint16
			for i := 0; i < n; i++ {
				cp0 := binary.LittleEndian.Uint32(plc[i*4 : i*4+4])
				cp1 := binary.LittleEndian.Uint32(plc[(i+1)*4 : (i+1)*4+4])
				if cp1 <= cp0 {
					continue
				}
				charCount := int(cp1 - cp0)
				pcdOff := (n+1)*4 + i*8
				if pcdOff+6 > len(plc) {
					break
				}
				fc := binary.LittleEndian.Uint32(plc[pcdOff+2 : pcdOff+6])
				if fc&0x40000000 != 0 {
					// Compressed 1-byte ANSI/CP1252 piece
					byteOff := int((fc & 0x3FFFFFFF) / 2)
					if byteOff < 0 || byteOff+charCount > len(wd) {
						return nil, false
					}
					for k := 0; k < charCount; k++ {
						out = append(out, cp1252ToUTF16(wd[byteOff+k]))
					}
				} else {
					// Uncompressed UTF-16LE piece
					byteOff := int(fc & 0x3FFFFFFF)
					byteLen := charCount * 2
					if byteOff < 0 || byteOff+byteLen > len(wd) {
						return nil, false
					}
					for k := 0; k < charCount; k++ {
						off := byteOff + k*2
						out = append(out, binary.LittleEndian.Uint16(wd[off:off+2]))
					}
				}
			}
			return out, len(out) > 0
		}
		break
	}
	return nil, false
}

var cp1252HighUTF16 = [32]uint16{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func cp1252ToUTF16(b byte) uint16 {
	if b >= 0x80 && b <= 0x9F {
		return cp1252HighUTF16[b-0x80]
	}
	return uint16(b)
}

func renderFIBSubdocuments(units []uint16, fib docFIB) string {
	take := func(off, n int) []uint16 {
		if n <= 0 || off >= len(units) {
			return nil
		}
		end := off + n
		if end > len(units) {
			end = len(units)
		}
		return units[off:end]
	}

	off := 0
	bodyUnits := take(off, int(fib.ccpText))
	off += int(fib.ccpText)
	ftnUnits := take(off, int(fib.ccpFtn))
	off += int(fib.ccpFtn)
	hddUnits := take(off, int(fib.ccpHdd))
	off += int(fib.ccpHdd)
	off += int(fib.ccpMcr)
	atnUnits := take(off, int(fib.ccpAtn))
	off += int(fib.ccpAtn)
	ednUnits := take(off, int(fib.ccpEdn))
	off += int(fib.ccpEdn)
	txbxUnits := take(off, int(fib.ccpTxbx))

	var out strings.Builder
	if hddLines := extractPlainSubdocLines(hddUnits); len(hddLines) > 0 {
		for _, l := range hddLines {
			out.WriteString("> " + l + "\n\n")
		}
	}
	if bodyMD := renderStructuredDocUnits(bodyUnits); bodyMD != "" {
		out.WriteString(bodyMD)
		if !strings.HasSuffix(bodyMD, "\n") {
			out.WriteByte('\n')
		}
	}
	if txbxLines := extractPlainSubdocLines(txbxUnits); len(txbxLines) > 0 {
		out.WriteByte('\n')
		for _, l := range txbxLines {
			out.WriteString(l + "\n\n")
		}
	}
	if ftnLines := extractPlainSubdocLines(ftnUnits); len(ftnLines) > 0 {
		out.WriteByte('\n')
		for i, l := range ftnLines {
			out.WriteString("[^" + strconv.Itoa(i+1) + "]: " + l + "\n")
		}
	}
	if ednLines := extractPlainSubdocLines(ednUnits); len(ednLines) > 0 {
		out.WriteByte('\n')
		for i, l := range ednLines {
			out.WriteString("[^e" + strconv.Itoa(i+1) + "]: " + l + "\n")
		}
	}
	if atnLines := extractPlainSubdocLines(atnUnits); len(atnLines) > 0 {
		out.WriteString("\n## Comments\n\n")
		for _, l := range atnLines {
			out.WriteString("- " + l + "\n")
		}
	}
	res := strings.TrimSpace(out.String())
	if res == "" {
		return ""
	}
	return res + "\n"
}

func extractPlainSubdocLines(units []uint16) []string {
	if len(units) == 0 {
		return nil
	}
	txt := renderStructuredDocUnits(units)
	var out []string
	seen := make(map[string]bool)
	for _, l := range strings.Split(txt, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out
}

// docField is one Word field: its instruction and the result shown for it.
type docField struct {
	instruction []rune
	result      []rune
	inResult    bool
}

// markdown gives what the reader sees of the field. A button field has no
// result; its label is part of the instruction.
func (f docField) markdown() string {
	instruction := strings.TrimSpace(string(f.instruction))
	name, rest, _ := strings.Cut(instruction, " ")
	switch strings.ToUpper(name) {
	case "MACROBUTTON", "GOTOBUTTON":
		_, label, _ := strings.Cut(strings.TrimSpace(rest), " ")
		return label
	}
	text := string(f.result)
	if strings.ToUpper(name) != "HYPERLINK" || strings.TrimSpace(text) == "" {
		return text
	}
	url := extractURL(instruction)
	if url == "" || strings.Contains(text, "](") {
		return text
	}
	return "[" + strings.TrimSpace(text) + "](" + docir.URLTarget(url) + ")"
}

// renderStructuredDocUnits converts a Word Piece Table UTF-16 slice into
// Markdown paragraphs, Markdown hyperlinks, and GFM tables (reconstructed from
// Word 0x07 cell/row delimiters).
func renderStructuredDocUnits(units []uint16) string {
	var out strings.Builder
	var cur strings.Builder
	var tableRows [][]string
	var curRow []string

	var fields []docField // open fields, innermost last
	write := func(r rune) {
		if len(fields) == 0 {
			cur.WriteRune(r)
			return
		}
		f := &fields[len(fields)-1]
		if f.inResult {
			f.result = append(f.result, r)
		} else {
			f.instruction = append(f.instruction, r)
		}
	}

	flushTable := func() {
		if len(tableRows) == 0 {
			return
		}
		cols := 0
		for _, r := range tableRows {
			if len(r) > cols {
				cols = len(r)
			}
		}
		if cols > 0 {
			for i, r := range tableRows {
				cells := make([]string, cols)
				for j := 0; j < cols; j++ {
					if j < len(r) {
						c := strings.ReplaceAll(r[j], "|", `\|`)
						c = strings.Join(strings.Fields(c), " ")
						cells[j] = c
					}
				}
				out.WriteString("|" + strings.Join(cells, "|") + "|\n")
				if i == 0 {
					out.WriteString("|" + strings.Repeat("---|", cols) + "\n")
				}
			}
			out.WriteByte('\n')
		}
		tableRows = nil
	}

	endField := func() {
		if len(fields) == 0 {
			return
		}
		f := fields[len(fields)-1]
		fields = fields[:len(fields)-1]
		for _, r := range f.markdown() {
			write(r)
		}
	}
	// A field result may run over several paragraphs or cells. What is read of
	// it belongs to the text before the break.
	breakFields := func() {
		for i := range fields {
			f := &fields[i]
			if f.inResult {
				cur.WriteString(f.markdown())
				f.result = nil
			}
		}
	}

	flushPara := func() {
		breakFields()
		txt := strings.TrimSpace(cur.String())
		cur.Reset()
		if txt == "" {
			return
		}
		flushTable()
		out.WriteString(txt + "\n\n")
	}

	for i := 0; i < len(units); i++ {
		u := units[i]
		switch {
		case u == 0x07:
			breakFields()
			// In MS-DOC, a table cell ends with 0x07, and a table row ends with
			// an extra 0x07 (so cur is empty right after the last cell's 0x07).
			if cur.Len() == 0 && len(curRow) > 0 {
				tableRows = append(tableRows, curRow)
				curRow = nil
			} else {
				curRow = append(curRow, strings.TrimSpace(cur.String()))
				cur.Reset()
			}
		case u == 0x0D || u == 0x0C:
			if len(curRow) > 0 {
				// Multi-paragraph cell or stray cell marker
				if txt := strings.TrimSpace(cur.String()); txt != "" {
					curRow = append(curRow, txt)
					cur.Reset()
				}
				tableRows = append(tableRows, curRow)
				curRow = nil
			} else {
				flushPara()
			}
		case u == 0x0B:
			write(' ')
		case u == 0x09:
			write(' ')
		case u == 0x1E: // non-breaking hyphen
			write('-')
		case u == 0x13:
			fields = append(fields, docField{})
		case u == 0x14:
			if len(fields) > 0 {
				fields[len(fields)-1].inResult = true
			}
		case u == 0x15:
			endField()
		case u >= 0x20 && u != 0xFFFE && u != 0xFFFF:
			if u >= 0xE000 && u <= 0xF8FF {
				write(textenc.SymbolRune(rune(u)))
				continue
			}
			var r rune
			if u >= 0xD800 && u <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				r = utf16.DecodeRune(rune(u), rune(units[i+1]))
				i++
			} else if u >= 0xD800 && u <= 0xDFFF {
				continue
			} else {
				r = rune(u)
			}
			write(r)
		}
	}
	if len(curRow) > 0 {
		if txt := strings.TrimSpace(cur.String()); txt != "" {
			curRow = append(curRow, txt)
			cur.Reset()
		}
		tableRows = append(tableRows, curRow)
		curRow = nil
	}
	flushPara()
	flushTable()
	return strings.TrimRight(out.String(), "\n")
}
