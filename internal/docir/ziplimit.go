package docir

import (
	"archive/zip"
	"fmt"
	"path"
	"strings"
)

const (
	// MaxZipXMLEntryBytes caps the uncompressed size of one XML part of an
	// OOXML or ODF package.
	MaxZipXMLEntryBytes uint64 = 512 << 20
	// MaxZipXMLTotalBytes caps the uncompressed size of all XML parts together.
	MaxZipXMLTotalBytes uint64 = 1 << 30
	// MaxZipDocEntries caps the number of entries in one document package.
	MaxZipDocEntries = 65536

	// A media part this large is refused only when it is also compressed far
	// better than real media, so a deck with a long video still opens.
	bombMediaBytes uint64 = 64 << 20
	bombMediaRatio uint64 = 100
)

// ZipLimitKind classifies a ZipLimitError.
type ZipLimitKind uint8

const (
	ZipLimitEntries ZipLimitKind = iota + 1
	ZipLimitEntrySize
	ZipLimitTotalSize
)

// ZipLimitError reports a document package that would unpack past the limits.
type ZipLimitError struct {
	Kind   ZipLimitKind
	Entry  string
	Limit  uint64
	Actual uint64
}

func (e *ZipLimitError) Error() string {
	if e.Entry != "" {
		return fmt.Sprintf("zip: %s unpacks past the limit (limit=%d, actual=%d)", e.Entry, e.Limit, e.Actual)
	}
	return fmt.Sprintf("zip: package is past the limit (limit=%d, actual=%d)", e.Limit, e.Actual)
}

// CheckZipLimits fails with a *ZipLimitError when a document package would
// unpack to more than a real document needs. Call it right after opening the
// archive: the declared sizes can be trusted because archive/zip fails a read
// that passes the declared size.
func CheckZipLimits(zr *zip.Reader) error {
	if n := len(zr.File); n > MaxZipDocEntries {
		return &ZipLimitError{Kind: ZipLimitEntries, Limit: MaxZipDocEntries, Actual: uint64(n)}
	}
	var total uint64
	for _, f := range zr.File {
		size := f.UncompressedSize64
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".xml", ".rels":
			if size > MaxZipXMLEntryBytes {
				return &ZipLimitError{Kind: ZipLimitEntrySize, Entry: f.Name, Limit: MaxZipXMLEntryBytes, Actual: size}
			}
			total += size
			if total > MaxZipXMLTotalBytes {
				return &ZipLimitError{Kind: ZipLimitTotalSize, Limit: MaxZipXMLTotalBytes, Actual: total}
			}
		default:
			if size > bombMediaBytes && size/bombMediaRatio > f.CompressedSize64 {
				return &ZipLimitError{Kind: ZipLimitEntrySize, Entry: f.Name, Limit: bombMediaBytes, Actual: size}
			}
		}
	}
	return nil
}
