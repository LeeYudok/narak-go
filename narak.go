// Package narak provides the public, zero-dependency Go API for reading,
// writing, and cross-converting office documents (.hwp, .hwpx, .hml, .docx,
// .rtf, .odt, and Markdown).
package narak

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/docx"
	"narak/internal/eml"
	"narak/internal/html"
	"narak/internal/hwp"
	"narak/internal/hwp3"
	"narak/internal/hwpml"
	"narak/internal/hwpx"
	"narak/internal/odf"
	"narak/internal/pdf"
	"narak/internal/pptx"
	"narak/internal/rtf"
	"narak/internal/xlsx"
	"narak/narakconvert"
)

// Document is the format-agnostic intermediate representation shared by all
// bidirectional codecs.
type Document = docir.Document

// PageDef is the page size and margins of a Section, in HWPUNIT (1/7200 inch).
type PageDef = docir.PageDef

// Image is an embedded raster image block.
type Image = docir.Image

// Section, Block, Paragraph, Table, and Cell are re-exported IR types.
type (
	Section   = docir.Section
	Block     = docir.Block
	Paragraph = docir.Paragraph
	Table     = docir.Table
	Cell      = docir.Cell
)

// Codec encodes and decodes a Document in a specific file format.
type Codec = docir.Codec

// CodecFor returns the bidirectional Codec for a file path or extension
// (e.g. ".hwpx", "out.hwp", ".docx").
func CodecFor(pathOrExt string) (Codec, error) {
	ext := strings.ToLower(filepath.Ext(pathOrExt))
	if ext == "" && strings.HasPrefix(pathOrExt, ".") {
		ext = strings.ToLower(pathOrExt)
	}
	switch ext {
	case ".hwpx", ".hwtx":
		return hwpx.Codec{}, nil
	case ".hml", ".hwpml":
		return hwpml.Codec{}, nil
	case ".hwp", ".hwt":
		return hwp.Codec{}, nil
	case ".docx":
		return docx.Codec{}, nil
	case ".rtf":
		return rtf.Codec{}, nil
	case ".odt":
		return odf.Codec{}, nil
	case ".xlsx", ".xlsm":
		return xlsx.Codec{}, nil
	case ".pptx", ".pptm":
		return pptx.Codec{}, nil
	case ".pdf":
		return pdf.Codec{}, nil
	default:
		return nil, fmt.Errorf("narak: unsupported bidirectional format %q", pathOrExt)
	}
}

// ToMarkdown converts any supported document at path into Markdown text.
func ToMarkdown(path string) (string, error) {
	res, err := narakconvert.ConvertToMarkdown(path, "")
	if err != nil {
		return "", err
	}
	return res.Markdown, nil
}

// Read parses a document file into the common IR.
func Read(path string) (*Document, error) {
	ext := strings.ToLower(filepath.Ext(path))
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if ext == ".md" || ext == ".markdown" {
		return docir.FromMarkdown(string(b)), nil
	}
	r := detect.ProbeBytes(b).WithExt(ext)
	if r.Format == detect.FormatDRM || r.Encrypted || r.Format == detect.FormatOOXMLEncrypted {
		return nil, r.Convertible(filepath.Base(path))
	}
	// HWP 3.0 은 읽기 전용이라 Codec 이 없다. 내용으로 가려 전용 리더로 읽는다.
	if r.Format == detect.FormatHWP3 {
		return hwp3.Decode(b)
	}
	// HTML 도 읽기 전용이다(슬라이드 덱·보고서 페이지). class="slide" 마다 구역 하나.
	if r.Format == detect.FormatHTML || ((ext == ".html" || ext == ".htm") && (r.Format == detect.FormatUnknown || r.Format == detect.FormatText)) {
		return html.Decode(b)
	}
	// EML 도 읽기 전용이다(RFC 5322 / MIME 이메일).
	if r.Format == detect.FormatEML || (ext == ".eml" && (r.Format == detect.FormatUnknown || r.Format == detect.FormatText)) {
		return eml.Decode(b)
	}
	// 내용이 형식을 정하면 그 형식의 코덱을 쓴다. 이름만 바뀐 파일(.xls 로 저장한
	// HWP 등)도 맞는 코덱으로 읽는다. 내용으로 못 가르면 확장자를 쓴다.
	codecExt := ext
	if r.Format != detect.FormatUnknown && !r.ByExtension && r.Format.Ext() != "" {
		codecExt = r.Format.Ext()
	}
	codec, err := CodecFor(codecExt)
	if err != nil {
		return nil, err
	}
	return codec.Decode(b)
}

// Write encodes doc and writes it to dst according to dst's extension.
func Write(dst string, doc *Document) error {
	ext := strings.ToLower(filepath.Ext(dst))
	if ext == ".md" || ext == ".markdown" {
		return os.WriteFile(dst, []byte(docir.ToMarkdown(doc)), 0o644)
	}
	codec, err := CodecFor(ext)
	if err != nil {
		return err
	}
	b, err := codec.Encode(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// WriteMarkdown parses Markdown text and writes it to dst in the format
// determined by dst's extension (.hwp, .hwpx, .hml, .docx, .rtf, .odt, .md).
func WriteMarkdown(dst, md string) error {
	if isHWPOutput(dst) {
		return Write(dst, docir.FromStyledMarkdown(md))
	}
	return Write(dst, docir.FromMarkdown(md))
}

func isHWPOutput(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".hwp", ".hwt", ".hwpx", ".hwtx":
		return true
	default:
		return false
	}
}

// WriteMarkdownWithTemplate parses Markdown text and merges it into the HWPX
// template at tplPath, writing the combined .hwpx to dst.
func WriteMarkdownWithTemplate(dst, tplPath, md string, vars map[string]string) error {
	if strings.ToLower(filepath.Ext(dst)) != ".hwpx" {
		return fmt.Errorf("narak: -template only supports .hwpx output, got %s", dst)
	}
	tplBytes, err := os.ReadFile(tplPath)
	if err != nil {
		return fmt.Errorf("read template %s: %w", tplPath, err)
	}
	out, err := hwpx.MergeTemplate(tplBytes, docir.FromStyledMarkdown(md), vars)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, out, 0o644)
}

// Convert reads src and writes it to dst in dst's target format.
func Convert(src, dst string) error {
	ext := strings.ToLower(filepath.Ext(src))
	if isHWPOutput(dst) && (ext == ".md" || ext == ".markdown") {
		b, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}
		return WriteMarkdown(dst, string(b))
	}
	if strings.EqualFold(filepath.Ext(src), ".hwp") && strings.EqualFold(filepath.Ext(dst), ".hwpx") {
		b, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}
		if detect.ProbeBytes(b).Format == detect.FormatHWP {
			out, err := hwpx.ConvertFromHWP(b)
			if err != nil {
				return fmt.Errorf("convert %s: %w", src, err)
			}
			return os.WriteFile(dst, out, 0o644)
		}
	}
	doc, err := Read(src)
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}
	if err := Write(dst, doc); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}
