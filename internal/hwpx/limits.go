package hwpx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
)

const (
	// MaxEntryDecompressedBytes caps the uncompressed size of a single HWPX ZIP entry.
	MaxEntryDecompressedBytes int64 = 64 << 20
	// MaxDocDecompressedBytes caps the total uncompressed bytes across a single HWPX archive.
	MaxDocDecompressedBytes int64 = 256 << 20
	// MaxZipEntries caps the number of entries in a single HWPX ZIP archive.
	MaxZipEntries = 4096
)

// ErrorKind classifies structured errors returned by package hwpx.
type ErrorKind uint8

const (
	KindDecompressLimit ErrorKind = iota + 1
)

// Error is a structured error returned by package hwpx.
type Error struct {
	Kind   ErrorKind
	Entry  string
	Limit  int64
	Actual int64
}

func (e *Error) Error() string {
	if e.Entry != "" {
		return fmt.Sprintf("hwpx: decompression limit exceeded for %s (limit=%d, actual>=%d)", e.Entry, e.Limit, e.Actual)
	}
	return fmt.Sprintf("hwpx: decompression limit exceeded (limit=%d, actual>=%d)", e.Limit, e.Actual)
}

// Is reports whether target matches this Error's Kind.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Kind == t.Kind
}

// ErrDecompressLimit is the sentinel error for decompression limit violations.
var ErrDecompressLimit = &Error{Kind: KindDecompressLimit}

func checkZipEntryCount(zr *zip.Reader, maxEntries int) error {
	if len(zr.File) > maxEntries {
		return &Error{
			Kind:   KindDecompressLimit,
			Limit:  int64(maxEntries),
			Actual: int64(len(zr.File)),
		}
	}
	return nil
}

func readZipEntryLimited(zf *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	// A ZIP header is only a size hint. Bound the initial allocation and
	// enforce the actual decompression limit independently.
	const maxPrealloc = 4 << 20
	r := io.LimitReader(rc, maxBytes+1)
	var data []byte
	if zf.UncompressedSize64 <= maxPrealloc && int64(zf.UncompressedSize64) <= maxBytes {
		var buf bytes.Buffer
		buf.Grow(int(zf.UncompressedSize64) + bytes.MinRead)
		_, err = buf.ReadFrom(r)
		data = buf.Bytes()
	} else {
		data, err = io.ReadAll(r)
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, &Error{
			Kind:   KindDecompressLimit,
			Entry:  zf.Name,
			Limit:  maxBytes,
			Actual: int64(len(data)),
		}
	}
	return data, nil
}
