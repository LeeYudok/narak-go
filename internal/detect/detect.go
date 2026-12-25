// Package detect identifies the binary container or text-file type of an
// input file from its leading magic bytes, independent of the file extension.
// It is the single source of truth used by the router to pick a parser before
// (and falling back to) extension-based dispatch. A leading UTF-8 BOM
// (EF BB BF) is tolerated for text-based formats so files saved from Windows
// editors (which often add a BOM) are still recognised.
package detect

import (
	"bytes"
	"io"
	"os"
)

// headerBufferSize is how many leading bytes are read for detection. It must
// be large enough to cover the longest magic marker (Fasoo DRM wrapper).
const headerBufferSize = 512

// Type is the detected container/text-file kind.
type Type int

const (
	// Unknown means no recognizable signature was found.
	Unknown Type = iota
	// Zip is an OOXML/OpenDocument zip archive (PK\x03\x04).
	Zip
	// CFB is an OLE2 Compound File (xls/hwp/ppt/doc).
	CFB
	// PDF is an Adobe PDF document (%PDF).
	PDF
	// Gzip is a gzip stream (1F 8B 08).
	Gzip
	// FasooDRM is a Fasoo SecureContainer-wrapped document.
	FasooDRM
	// DRMONE is a DRMONE-encrypted document marker.
	DRMONE
	// RTF is a Rich Text Format document ({\\rtf).
	RTF
	// HTML is an HTML document (<!DOCTYPE html or <html).
	HTML
	// XML is an XML document (<?xml declaration). Used for HML and similar
	// XML-based single-file formats.
	XML
	// Image is a bitmap image (PNG/JPEG/GIF/BMP/WebP/TIFF).
	Image
)

func (t Type) String() string {
	switch t {
	case Zip:
		return "zip"
	case CFB:
		return "cfb"
	case PDF:
		return "pdf"
	case Gzip:
		return "gzip"
	case FasooDRM:
		return "fasoo-drm"
	case DRMONE:
		return "drmone"
	case RTF:
		return "rtf"
	case HTML:
		return "html"
	case XML:
		return "xml"
	case Image:
		return "image"
	default:
		return "unknown"
	}
}

// utf8BOM is the UTF-8 byte order mark (EF BB BF).
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// stripBOM returns the byte slice with a leading UTF-8 BOM removed, and
// reports whether a BOM was present. This lets FromBytes/FromFile recognise
// text formats (RTF/HTML/XML) even when the file was saved with a BOM.
func stripBOM(head []byte) ([]byte, bool) {
	if len(head) >= 3 && bytes.Equal(head[:3], utf8BOM) {
		return head[3:], true
	}
	return head, false
}

// magic byte sequences. Longer, more specific markers (DRM wrappers) are
// tested before generic container types.
var (
	fasooMagic  = []byte(`<!-- FasooSecureContainer`)
	drmoneMagic = []byte(`DRMONE`)
	rtfMagic    = []byte(`{\rtf`)
	// htmlMagic prefixes are tested case-insensitively.
	htmlDoctypeMagic = []byte(`<!doctype html`)
	htmlRootMagic    = []byte(`<html`)
	// xmlMagic is the XML declaration (<?xml). HML files begin with this too.
	xmlMagic = []byte(`<?xml`)
	// drmoneScanLimit bounds the DRMONE search window to the first head bytes
	// after the BOM, so an incidental "DRMONE" string in a document body does
	// not produce a false positive.
	drmoneScanLimit = 64

	cfbSig = [8]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	pdfSig = [4]byte{0x25, 0x50, 0x44, 0x46}
	gzip1  = byte(0x1F)
	gzip2  = byte(0x8B)
	gzip3  = byte(0x08)
	pk0    = byte(0x50)
	pk1    = byte(0x4B)

	// pngMagic is the PNG 8-byte signature: \x89PNG\r\n\x1a\n
	pngMagic = [8]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
)

// embeddedSigs are the real-document signatures FindEmbedded looks for after a
// DRM wrapper header. Longer, more specific ones come first.
var embeddedSigs = []struct {
	kind  Type
	magic []byte
}{
	{Zip, []byte{0x50, 0x4B, 0x03, 0x04}},
	{Zip, []byte{0x50, 0x4B, 0x05, 0x06}},
	{Zip, []byte{0x50, 0x4B, 0x07, 0x08}},
	{CFB, cfbSig[:]},
	{PDF, pdfSig[:]},
	{Image, []byte{0xFF, 0xD8, 0xFF}}, // JPEG
	{Image, pngMagic[:]},
	{RTF, rtfMagic},
	{XML, xmlMagic},
}

// FromBytes sniffs a container/text-file type from the leading bytes of a
// file. A leading UTF-8 BOM is skipped before matching, so BOM-prefixed text
// formats are still recognised.
func FromBytes(head []byte, size int64) Type {
	head, _ = stripBOM(head)

	// DRM wrappers first: they wrap whole documents, so longer markers.
	if size >= int64(len(fasooMagic)) && bytes.HasPrefix(head, fasooMagic) {
		return FasooDRM
	}
	// DRMONE marker is only looked for in the first few bytes after the BOM to
	// avoid false positives from the string appearing in document content.
	if len(head) > 0 && bytes.Contains(head[:min(len(head), drmoneScanLimit)], drmoneMagic) {
		return DRMONE
	}
	if len(head) >= len(cfbSig) && bytes.Equal(head[:len(cfbSig)], cfbSig[:]) {
		return CFB
	}
	if len(head) >= len(pdfSig) && bytes.Equal(head[:len(pdfSig)], pdfSig[:]) {
		return PDF
	}
	if len(head) >= 3 && head[0] == gzip1 && head[1] == gzip2 && head[2] == gzip3 {
		return Gzip
	}
	if len(head) >= 4 && head[0] == pk0 && head[1] == pk1 && (head[2] == 0x03 || head[2] == 0x05 || head[2] == 0x07) {
		return Zip
	}
	// Image signatures. These are binary formats and do not collide with the
	// text/container magics above, so they are checked after the containers.
	if len(head) >= 8 && bytes.Equal(head[:8], pngMagic[:]) {
		return Image
	}
	if len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF {
		return Image // JPEG
	}
	if len(head) >= 6 && (bytes.Equal(head[:6], []byte("GIF87a")) || bytes.Equal(head[:6], []byte("GIF89a"))) {
		return Image // GIF
	}
	if len(head) >= 2 && head[0] == 'B' && head[1] == 'M' {
		return Image // BMP
	}
	if len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")) {
		return Image // WebP
	}
	if len(head) >= 4 && ((head[0] == 0x49 && head[1] == 0x49 && head[2] == 0x2A && head[3] == 0x00) ||
		(head[0] == 0x4D && head[1] == 0x4D && head[2] == 0x00 && head[3] == 0x2A)) {
		return Image // TIFF (LE II* / BE MM\0*)
	}
	if len(head) >= len(rtfMagic) && bytes.Equal(head[:len(rtfMagic)], rtfMagic) {
		return RTF
	}
	if len(head) >= len(htmlDoctypeMagic) && bytes.EqualFold(head[:len(htmlDoctypeMagic)], htmlDoctypeMagic) {
		return HTML
	}
	if len(head) >= len(htmlRootMagic) && bytes.EqualFold(head[:len(htmlRootMagic)], htmlRootMagic) {
		return HTML
	}
	if len(head) >= len(xmlMagic) && bytes.Equal(head[:len(xmlMagic)], xmlMagic) {
		return XML
	}
	return Unknown
}

// FromFile sniffs a container/text-file type from a file on disk, reading
// only the header bytes needed for detection (the leading 512 bytes).
func FromFile(path string) (Type, error) {
	f, err := os.Open(path)
	if err != nil {
		return Unknown, err
	}
	defer f.Close()
	head := make([]byte, headerBufferSize)
	n, err := f.Read(head)
	if err != nil && err != io.EOF {
		return Unknown, err
	}
	head = head[:n]
	st, serr := f.Stat()
	var size int64
	if serr == nil {
		size = st.Size()
	}
	return FromBytes(head, size), nil
}

// drmWrapperEnd returns the byte offset just past a DRM wrapper header
// (Fasoo "-->"  terminator, or the end of the DRMONE marker), and whether a
// wrapper was detected. Fasoo markers are long; DRMONE is only searched in the
// first drmoneScanLimit bytes after the BOM, matching FromBytes.
func drmWrapperEnd(data []byte) (int, bool) {
	head, _ := stripBOM(data)
	if len(head) >= len(fasooMagic) && bytes.HasPrefix(head, fasooMagic) {
		if i := bytes.Index(head, []byte("-->")); i >= 0 {
			return i + 3, true
		}
		return len(fasooMagic), true
	}
	if len(head) > 0 {
		window := head[:min(len(head), drmoneScanLimit)]
		if i := bytes.Index(window, drmoneMagic); i >= 0 {
			return i + len(drmoneMagic), true
		}
	}
	return 0, false
}

// FindEmbedded returns the byte offset and kind of the first real document
// signature found after a DRM wrapper header (Fasoo SecureContainer or
// DRMONE). This models the case where a DRM-wrapped file still carries its
// original body after the wrapper (e.g. after decryption): the body begins at
// offset rather than at 0. If the input is not wrapped by a DRM container, ok
// is false. Only the provided data is scanned, so a caller reading just a
// header window will not see signatures beyond that window.
func FindEmbedded(data []byte) (offset int, kind Type, ok bool) {
	from, wrapped := drmWrapperEnd(data)
	if !wrapped {
		return 0, Unknown, false
	}
	for i := from; i < len(data); i++ {
		for _, s := range embeddedSigs {
			if bytes.HasPrefix(data[i:], s.magic) {
				return i, s.kind, true
			}
		}
	}
	return 0, Unknown, false
}
