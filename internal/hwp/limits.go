package hwp

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
)

const (
	// MaxEntryDecompressedBytes caps the uncompressed size of a single HWP stream or BinData entry.
	MaxEntryDecompressedBytes int64 = 64 << 20
	// MaxDocDecompressedBytes caps the total uncompressed bytes across a single HWP document.
	MaxDocDecompressedBytes int64 = 256 << 20
	// MaxDecompressedEntries caps the number of decompressed streams in a single HWP document.
	MaxDecompressedEntries = 4096
)

// ErrorKind classifies structured errors returned by package hwp.
type ErrorKind uint8

const (
	KindDecompressLimit ErrorKind = iota + 1
)

// Error is a structured error returned by package hwp.
type Error struct {
	Kind   ErrorKind
	Entry  string
	Limit  int64
	Actual int64
}

func (e *Error) Error() string {
	if e.Entry != "" {
		return fmt.Sprintf("hwp: decompression limit exceeded for %s (limit=%d, actual>=%d)", e.Entry, e.Limit, e.Actual)
	}
	return fmt.Sprintf("hwp: decompression limit exceeded (limit=%d, actual>=%d)", e.Limit, e.Actual)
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

func inflateLimited(raw []byte, entry string, maxBytes int64) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(raw))
	defer fr.Close()

	dec, err := io.ReadAll(io.LimitReader(fr, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(dec)) > maxBytes {
		return nil, &Error{
			Kind:   KindDecompressLimit,
			Entry:  entry,
			Limit:  maxBytes,
			Actual: int64(len(dec)),
		}
	}
	return dec, nil
}
