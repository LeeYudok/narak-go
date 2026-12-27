// Package hwp3 reads HWP 3.0 (한글 3.x, 96, 97) documents into the common
// docir IR. It reads paragraph text, tables with their cell spans, text
// boxes, captions, footnotes, the running header and footer, and the page
// setup. Drawing objects, OLE objects, pictures and equations are skipped.
// Writing stays HWP 5.0 only (package hwp).
//
// The format reference is the HWP 3.0 file structure document published by
// Hancom and the MIT-licensed rhwp parser (github.com/edwardkim/rhwp).
package hwp3

import (
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"strings"

	"narak/internal/docir"
)

// Signature opens every HWP 3.0 file.
const Signature = "HWP Document File V3.00"

// File layout sizes (HWP 3.0 표 1).
const (
	signatureSize = 30   // 파일 인식 정보
	docInfoSize   = 128  // 문서 정보
	summarySize   = 1008 // 문서 요약
	fontNameSize  = 40
	styleSize     = 238 // name 20 + char shape 31 + paragraph shape 187
	langCount     = 7   // font name lists, one per script
)

// maxBodySize caps the decompressed body so a crafted stream cannot exhaust
// memory.
const maxBodySize = 256 << 20

// ErrorKind classifies why a document could not be read.
type ErrorKind int

const (
	// KindNotHWP3 means the data does not carry the HWP 3.0 signature.
	KindNotHWP3 ErrorKind = iota + 1
	// KindEncrypted means the document is password-protected.
	KindEncrypted
	// KindCorrupt means a structure is truncated or out of range.
	KindCorrupt
	// KindLimit means a resource limit (nesting depth, body size) was hit.
	KindLimit
)

func (k ErrorKind) String() string {
	switch k {
	case KindNotHWP3:
		return "not hwp3"
	case KindEncrypted:
		return "encrypted"
	case KindCorrupt:
		return "corrupt"
	case KindLimit:
		return "limit"
	default:
		return "unknown"
	}
}

// Error reports a failure to read an HWP 3.0 document. Match it by Kind with
// errors.Is(err, &hwp3.Error{Kind: hwp3.KindEncrypted}).
type Error struct {
	Kind   ErrorKind
	Offset int    // byte offset in the stream being read, -1 when unknown
	Msg    string // what was being read
	Err    error  // underlying cause, if any
}

func (e *Error) Error() string {
	var b bytes.Buffer
	b.WriteString("hwp3: ")
	switch e.Kind {
	case KindNotHWP3:
		b.WriteString("not an HWP 3.0 document")
	case KindEncrypted:
		b.WriteString("document is password-encrypted; not supported")
	default:
		b.WriteString(e.Kind.String())
	}
	if e.Msg != "" {
		b.WriteString(": ")
		b.WriteString(e.Msg)
	}
	if e.Offset >= 0 {
		fmt.Fprintf(&b, " at offset %d", e.Offset)
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() error { return e.Err }

// Is lets errors.Is match on Kind alone.
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	return t.Kind == e.Kind
}

// IsHWP3 reports whether b starts with the HWP 3.0 signature.
func IsHWP3(b []byte) bool {
	return bytes.HasPrefix(b, []byte(Signature))
}

// DocInfo is the part of the 128-byte 문서 정보 block this package uses.
// Lengths are in HWP 3.0 units of 1/1800 inch.
type DocInfo struct {
	PaperDirection uint8 // 0 portrait, otherwise landscape
	PaperLength    uint16
	PaperWidth     uint16
	TopMargin      uint16
	BottomMargin   uint16
	LeftMargin     uint16
	RightMargin    uint16
	HeaderLength   uint16
	FooterLength   uint16
	BindingMargin  uint16
	Encrypted      uint16 // non-zero when a password protects the body
	Compressed     uint8  // non-zero when the body is raw-DEFLATE compressed
	InfoBlockLen   uint16 // length of the 정보 블록 after the summary
}

// parseDocInfo decodes the 문서 정보 block (HWP 3.0 표 3).
func parseDocInfo(b []byte) DocInfo {
	var d DocInfo
	u16 := func(off int) uint16 { return le16(b, off) }
	d.PaperDirection = b[5]
	d.PaperLength = u16(6)
	d.PaperWidth = u16(8)
	d.TopMargin = u16(10)
	d.BottomMargin = u16(12)
	d.LeftMargin = u16(14)
	d.RightMargin = u16(16)
	d.HeaderLength = u16(18)
	d.FooterLength = u16(20)
	d.BindingMargin = u16(22)
	d.Encrypted = u16(96)
	d.Compressed = b[124]
	d.InfoBlockLen = u16(126)
	return d
}

// ReadDocInfo returns the 문서 정보 block of an HWP 3.0 file.
func ReadDocInfo(b []byte) (DocInfo, error) {
	if !IsHWP3(b) {
		return DocInfo{}, &Error{Kind: KindNotHWP3, Offset: -1}
	}
	if len(b) < signatureSize+docInfoSize {
		return DocInfo{}, &Error{Kind: KindCorrupt, Offset: len(b), Msg: "document info block truncated"}
	}
	return parseDocInfo(b[signatureSize : signatureSize+docInfoSize]), nil
}

// Summary holds the 1008-byte 문서 요약 (document summary) block (HWP 3.0 표 4):
// 9 fields of 56 hchar (112 bytes each) encoded in Johab.
type Summary struct {
	Title    string
	Subject  string
	Author   string
	Date     string
	Keywords string
	Etc      string
}

func decodeSummaryField(b []byte) string {
	var runes []rune
	for i := 0; i+1 < len(b); i += 2 {
		ch := uint16(b[i]) | uint16(b[i+1])<<8
		if ch == 0 {
			break
		}
		if ch >= 32 {
			runes = appendHChar(runes, ch)
		}
	}
	return strings.TrimSpace(string(runes))
}

func parseSummary(b []byte) Summary {
	const fieldBytes = 112 // 56 hchar * 2 bytes
	field := func(idx int) string {
		off := idx * fieldBytes
		if off+fieldBytes > len(b) {
			return ""
		}
		return decodeSummaryField(b[off : off+fieldBytes])
	}
	joinNonEmpty := func(parts ...string) string {
		var out []string
		for _, p := range parts {
			if p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, ", ")
	}
	return Summary{
		Title:    field(0),
		Subject:  field(1),
		Author:   field(2),
		Date:     field(3),
		Keywords: joinNonEmpty(field(4), field(5)),
		Etc:      joinNonEmpty(field(6), field(7), field(8)),
	}
}

// ReadSummary reads the 1008-byte 문서 요약 block of an HWP 3.0 file.
func ReadSummary(b []byte) (Summary, error) {
	if !IsHWP3(b) {
		return Summary{}, &Error{Kind: KindNotHWP3, Offset: -1}
	}
	start := signatureSize + docInfoSize
	end := start + summarySize
	if len(b) < end {
		return Summary{}, &Error{Kind: KindCorrupt, Offset: len(b), Msg: "document summary block truncated"}
	}
	return parseSummary(b[start:end]), nil
}

// File is a parsed HWP 3.0 document.
type File struct {
	Info       DocInfo
	Summary    Summary
	Paragraphs []Paragraph
	// Warnings names the text Parse or Document leaves out, one English line
	// per kind.
	Warnings []string
}

// Parse reads an HWP 3.0 document.
func Parse(b []byte) (File, error) {
	info, err := ReadDocInfo(b)
	if err != nil {
		return File{}, err
	}
	if info.Encrypted != 0 {
		return File{}, &Error{Kind: KindEncrypted, Offset: -1}
	}
	bodyStart := signatureSize + docInfoSize + summarySize + int(info.InfoBlockLen)
	if bodyStart > len(b) {
		return File{}, &Error{Kind: KindCorrupt, Offset: len(b), Msg: "information block runs past the end of the file"}
	}
	summary := parseSummary(b[signatureSize+docInfoSize : signatureSize+docInfoSize+summarySize])
	body := b[bodyStart:]
	if info.Compressed != 0 {
		if body, err = inflate(body); err != nil {
			return File{}, err
		}
	}
	paras, warnings, err := parseBody(body)
	if err != nil {
		return File{}, err
	}
	return File{Info: info, Summary: summary, Paragraphs: paras, Warnings: warnings}, nil
}

// inflate decompresses the raw-DEFLATE body, refusing output above
// maxBodySize.
func inflate(b []byte) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(b))
	defer fr.Close()
	out, err := io.ReadAll(io.LimitReader(fr, maxBodySize+1))
	if err != nil {
		return nil, &Error{Kind: KindCorrupt, Offset: -1, Msg: "decompressing body", Err: err}
	}
	if len(out) > maxBodySize {
		return nil, &Error{Kind: KindLimit, Offset: -1, Msg: fmt.Sprintf("decompressed body exceeds %d bytes", maxBodySize)}
	}
	return out, nil
}

// parseBody reads the font name lists and styles, which are skipped, and the
// top-level paragraph list. The second result names what was left out. What follows it (추가 정보 블록: embedded
// pictures and other extras) is not needed for text and is ignored.
func parseBody(b []byte) ([]Paragraph, []string, error) {
	r := &reader{b: b}
	for i := 0; i < langCount; i++ {
		n, err := r.u16("font name count")
		if err != nil {
			return nil, []string{}, err
		}
		if err := r.skip(int(n)*fontNameSize, "font names"); err != nil {
			return nil, []string{}, err
		}
	}
	n, err := r.u16("style count")
	if err != nil {
		return nil, []string{}, err
	}
	if err := r.skip(int(n)*styleSize, "styles"); err != nil {
		return nil, []string{}, err
	}
	p := parser{r: r}
	paras, err := p.paragraphList(0)
	if err != nil {
		return nil, []string{}, err
	}
	warnings := []string{}
	if w := docir.UnreadableWarning("hwp3", p.unmapped+unreadable(paras)); w != "" {
		warnings = append(warnings, w)
	}
	if p.badDrawings > 0 {
		warnings = append(warnings, fmt.Sprintf("hwp3: could not read all text of %d drawings", p.badDrawings))
	}
	return paras, warnings, nil
}
