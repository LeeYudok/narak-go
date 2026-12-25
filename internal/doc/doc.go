// Package doc extracts readable text from legacy Microsoft Word (.doc) files.
// A .doc file is a Compound File (CFB) container whose main text lives in the
// "WordDocument" stream, usually as UTF-16LE (or a single-byte codepage). The
// body text here is located by scanning that stream for the first Hangul/CJK
// run and reading forward until the null padding that ends a document body.
//
// This is a best-effort reader: it rebuilds paragraphs, tables (cells are
// flattened) and hyperlink fields, but does not fully parse the FIB/piece
// table, so compressed single-byte pieces or complex layouts may not render
// exactly. It is meant to be improved incrementally.
package doc

import (
	"narak/internal/docir"
	"os"
	"strings"
)

// ConvertFile extracts Markdown from a .doc file and writes it to outDir.
func ConvertFile(path, outDir string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text, err := extractDocument(b)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	return os.WriteFile(out, []byte(text), 0o644)
}

// extract reads the WordDocument stream bytes of a .doc file and returns a
// readable Markdown rendering of the main text.
func extract(b []byte) string {
	units := decodeUnits(b)
	start := findBodyStart(units)
	if start < 0 {
		return ""
	}
	var bld strings.Builder
	linkMode := 0 // 0=none, 1=field instruction, 2=field result
	fieldBuf := strings.Builder{}
	linkURL := ""
scan:
	for i := start; i+1 < len(units); i++ {
		u := units[i]
		switch {
		case u == 0x07: // \a cell mark -> flatten with a space
			bld.WriteByte(' ')
		case u == 0x0D: // paragraph mark
			flushField(&bld, &fieldBuf, &linkURL, &linkMode)
			bld.WriteByte('\n')
		case u == 0x0B || u == 0x0C: // line break / page break
			flushField(&bld, &fieldBuf, &linkURL, &linkMode)
			bld.WriteByte('\n')
		case u == 0x09: // tab
			bld.WriteByte(' ')
		case u == 0x13 || u == 0x14 || u == 0x15 || u == 0x01 || u == 0x02:
			// hyperlink field markers: 0x13 begin, 0x14 separator, 0x15 end
			handleField(&bld, &fieldBuf, &linkURL, &linkMode, u)
		case u >= 0x20 && u != 0xFFFE && u != 0xFFFF && u != 0x006:
			if u >= 0xE000 && u <= 0xF8FF {
				continue // private-use junk
			}
			if linkMode == 1 || linkMode == 2 {
				fieldBuf.WriteRune(rune(u))
			} else {
				bld.WriteRune(rune(u))
			}
		case u == 0x000:
			if trailingNulls(units, i) >= 4 {
				break scan
			}
		default:
			// other control characters are ignored
		}
	}
	flushField(&bld, &fieldBuf, &linkURL, &linkMode)
	return normalize(strings.TrimSpace(bld.String()))
}

// decodeUnits gives the little-endian UTF-16 code units of the stream.
func decodeUnits(b []byte) []uint16 {
	out := make([]uint16, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		out[i/2] = uint16(b[i]) | uint16(b[i+1])<<8
	}
	return out
}

// findBodyStart returns the index of the first Hangul/CJK code unit. This is
// where the readable body begins in the sample documents; the FIB is not
// reliable enough to locate it otherwise.
// findBodyStart returns the index of the first character of the main document
// body. The body is the region that holds paragraph marks (0x0D) and Hangul
// prose; the formatting metadata (FIB and the style sheet) that precedes it
// never contains paragraph marks, so the text run right before the first
// paragraph mark is the title that starts the body.
func findBodyStart(u []uint16) int {
	for i := 0; i < len(u); i++ {
		if u[i] != 0x0D {
			continue
		}
		start := runStart(u, i)
		if runHas(u[start:i], isHangul) {
			return start
		}
	}
	return findFirstPrintable(u)
}

// runStart walks back from i to the start of the contiguous body-text run
// ending at i (exclusive of the paragraph mark).
func runStart(u []uint16, i int) int {
	for i > 0 && isBodyText(u[i-1]) {
		i--
	}
	return i
}

func runHas(u []uint16, pred func(uint16) bool) bool {
	for _, v := range u {
		if pred(v) {
			return true
		}
	}
	return false
}

func isHangul(v uint16) bool { return v >= 0xAC00 && v <= 0xD7A3 }

// isBodyText reports whether a code unit is part of readable body prose:
// printable, excluding surrogates, private-use junk and noncharacters.
func isBodyText(v uint16) bool {
	if v < 0x20 || v == 0xFFFE || v == 0xFFFF || v == 0x006 {
		return false
	}
	if v >= 0xD800 && v <= 0xDFFF {
		return false
	}
	if v >= 0xE000 && v <= 0xF8FF {
		return false
	}
	return true
}

func findFirstPrintable(u []uint16) int {
	for i := 0; i < len(u); i++ {
		if u[i] >= 0x20 && u[i] != 0xFFFE && u[i] != 0xFFFF {
			return i
		}
	}
	return -1
}

// trailingNulls reports how many consecutive zero units start at i.
func trailingNulls(u []uint16, i int) int {
	n := 0
	for ; i < len(u); i++ {
		if u[i] != 0 {
			break
		}
		n++
	}
	return n
}

// handleField advances the hyperlink field decoding state machine.
func handleField(b *strings.Builder, buf *strings.Builder, url *string, mode *int, u uint16) {
	switch u {
	case 0x13: // field begin -> read instruction
		buf.Reset()
		*mode = 1
	case 0x14: // field separator -> instruction complete, extract url
		*url = extractURL(buf.String())
		buf.Reset()
		*mode = 2
	case 0x15: // field end -> write result (url)
		flushField(b, buf, url, mode)
	default: // 0x01 / 0x02 level markers: ignore
	}
}

// flushField writes any buffered field result (with its hyperlink URL).
func flushField(b *strings.Builder, buf *strings.Builder, url *string, mode *int) {
	if *mode == 2 {
		txt := strings.TrimSpace(buf.String())
		if *url != "" {
			txt += " (" + *url + ")"
		}
		if txt != "" {
			b.WriteString(txt)
		}
	}
	buf.Reset()
	*mode = 0
}

// extractURL pulls the first double-quoted URL from a "HYPERLINK \"url\"" field.
func extractURL(s string) string {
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

// normalize trims each line and drops blank lines.
func normalize(s string) string {
	var b strings.Builder
	any := false
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if any {
			b.WriteByte('\n')
		}
		b.WriteString(line)
		any = true
	}
	return b.String() + "\n"
}
