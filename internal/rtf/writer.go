package rtf

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf16"

	"narak/internal/docir"
)

// Codec implements docir.Codec for Rich Text Format (.rtf) documents.
type Codec struct{}

func (Codec) Format() string { return "rtf" }

// Encode serializes a Document IR into a deterministic RTF 1.x byte slice.
// Non-ASCII characters (including Korean) are encoded with \uN? escapes so the
// file is pure 7-bit ASCII and lossless across code pages.
func (Codec) Encode(doc *docir.Document) ([]byte, error) {
	md := docir.ToMarkdown(doc)
	lines := strings.Split(strings.TrimRight(md, "\n"), "\n")

	var b strings.Builder
	b.WriteString(`{\rtf1\ansi\ansicpg65001\deff0\uc1` + "\n")
	for _, line := range lines {
		writeRTFText(&b, line)
		b.WriteString(`\par` + "\n")
	}
	b.WriteString("}\n")
	return []byte(b.String()), nil
}

// Decode parses an RTF byte slice into a normalized docir.Document.
func (Codec) Decode(b []byte) (*docir.Document, error) {
	text := normalize(extract(string(b)))
	return docir.FromMarkdown(text), nil
}

// WriteFile encodes doc as .rtf and writes it to path.
func WriteFile(path string, doc *docir.Document) error {
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteMarkdownFile converts Markdown to IR and writes an .rtf file.
func WriteMarkdownFile(path, md string) error {
	return WriteFile(path, docir.FromMarkdown(md))
}

func writeRTFText(b *strings.Builder, s string) {
	for _, r := range s {
		switch {
		case r == '\\' || r == '{' || r == '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r <= 0x7E:
			b.WriteRune(r)
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				signed := int16(u)
				fmt.Fprintf(b, `\u%d?`, signed)
			}
		}
	}
}
