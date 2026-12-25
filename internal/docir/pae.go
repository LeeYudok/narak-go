package docir

import (
	"bytes"
	"fmt"
)

// Codec encodes and decodes a Document IR in a specific HWP-family format.
type Codec interface {
	Format() string
	Encode(doc *Document) ([]byte, error)
	Decode(b []byte) (*Document, error)
}

// VerifyRoundTrip is the PAE deterministic verification harness for any HWP
// format Codec. It enforces three invariants:
//  1. Determinism: Encode(doc) called twice produces byte-for-byte identical output.
//  2. Lossless round-trip: Decode(Encode(doc)) matches doc structurally.
//  3. Fixed-point idempotency: Encode(Decode(Encode(doc))) == Encode(doc).
func VerifyRoundTrip(codec Codec, doc *Document) error {
	b1, err := codec.Encode(doc)
	if err != nil {
		return fmt.Errorf("%s encode #1: %w", codec.Format(), err)
	}
	b2, err := codec.Encode(doc)
	if err != nil {
		return fmt.Errorf("%s encode #2: %w", codec.Format(), err)
	}
	if !bytes.Equal(b1, b2) {
		return fmt.Errorf("%s non-deterministic encode: len1=%d len2=%d", codec.Format(), len(b1), len(b2))
	}
	got, err := codec.Decode(b1)
	if err != nil {
		return fmt.Errorf("%s decode: %w", codec.Format(), err)
	}
	if ok, reason := Equal(doc, got); !ok {
		return fmt.Errorf("%s round-trip mismatch: %s", codec.Format(), reason)
	}
	b3, err := codec.Encode(got)
	if err != nil {
		return fmt.Errorf("%s re-encode: %w", codec.Format(), err)
	}
	if !bytes.Equal(b1, b3) {
		return fmt.Errorf("%s fixed-point mismatch: re-encoded bytes differ (len1=%d len3=%d)", codec.Format(), len(b1), len(b3))
	}
	return nil
}
