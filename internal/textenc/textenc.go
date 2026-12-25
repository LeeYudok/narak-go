// Package textenc detects and decodes legacy text encodings to UTF-8 using
// only the Go standard library. It recognizes UTF-8 (and its BOM), UTF-16
// LE/BE, and EUC-KR / Code Page 949 (via an internally vendored decode
// table) so that plain-text documents with Korean legacy encodings do not
// come out garbled.
package textenc

import (
	"bytes"
	"unicode/utf16"
	"unicode/utf8"
)

// detectKind is the resolved character encoding of a byte slice.
type detectKind int

const (
	kindUTF8 detectKind = iota
	kindUTF16LE
	kindUTF16BE
	kindEUCKR
)

// ToUTF8 decodes data, which is assumed to be a text stream in an unknown
// legacy or modern encoding, into UTF-8 bytes. It sniffs the encoding from
// the BOM and byte patterns first, falling back to UTF-8 passthrough.
func ToUTF8(data []byte) []byte {
	switch detect(data) {
	case kindUTF16LE:
		return utf16ToUTF8(data)
	case kindUTF16BE:
		return utf16BEToUTF8(data)
	case kindEUCKR:
		return eucKRToUTF8(data)
	default:
		// UTF-8 already, or single-byte ASCII-compatible text.
		return data
	}
}

// detect infers the text encoding from BOM order and validity heuristics.
func detect(b []byte) detectKind {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return kindUTF8
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return kindUTF16LE
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return kindUTF16BE
	}
	if utf8.Valid(b) {
		return kindUTF8
	}
	if looksEUCKR(b) {
		return kindEUCKR
	}
	return kindUTF8
}

// looksEUCKR reports whether b looks like EUC-KR: it contains lead/trail byte
// pairs in the EUC-KR range and decodes without replacement characters. A
// sample of the input is checked so very large files stay cheap.
func looksEUCKR(b []byte) bool {
	n := len(b)
	if n > 4096 {
		n = 4096
	}
	sample := b[:n]
	if !utf8.Valid(sample) && utf8.Valid(b) {
		return false
	}
	// Every byte must be a valid ASCII or EUC-KR pair.
	leadOK := false
	i := 0
	for i < len(sample) {
		c := sample[i]
		if c < 0x80 {
			i++
			continue
		}
		if c < 0x81 || c >= 0xFE || i+1 >= len(sample) {
			return false
		}
		trail := sample[i+1]
		if !validTrail(c, trail) {
			return false
		}
		leadOK = true
		i += 2
	}
	return leadOK
}

// validTrail reports whether the second byte of a pair is plausible for the
// given lead byte under EUC-KR, mirroring the code index mapping used here.
func validTrail(lead, trail byte) bool {
	if lead < 0xC7 {
		return (0x41 <= trail && trail < 0x5b) ||
			(0x61 <= trail && trail < 0x7b) ||
			(0x81 <= trail && trail < 0xff)
	}
	return 0xa1 <= trail && trail < 0xff
}

// utf16ToUTF8 decodes a little-endian UTF-16 BOM-prefixed stream to UTF-8.
func utf16ToUTF8(b []byte) []byte {
	u := make([]uint16, 0, (len(b)-2)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return []byte(string(utf16.Decode(u)))
}

// utf16BEToUTF8 decodes a big-endian UTF-16 BOM-prefixed stream to UTF-8.
func utf16BEToUTF8(b []byte) []byte {
	u := make([]uint16, 0, (len(b)-2)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return []byte(string(utf16.Decode(u)))
}

// eucKRToUTF8 decodes an EUC-KR (CP949) byte stream to UTF-8 using the
// vendored decode table.
func eucKRToUTF8(b []byte) []byte {
	out := make([]byte, 0, len(b))
	i := 0
	for i < len(b) {
		c0 := b[i]
		if c0 < 0x80 {
			out = append(out, c0)
			i++
			continue
		}
		if c0 < 0x81 || c0 >= 0xFE || i+1 >= len(b) {
			out = appendRuneError(out)
			i++
			continue
		}
		c1 := b[i+1]
		r := eucKRCode(c0, c1)
		if int(r) < len(decode) && decode[r] != 0 {
			ru := rune(decode[r])
			var tmp [4]byte
			n := utf8.EncodeRune(tmp[:], ru)
			out = append(out, tmp[:n]...)
			i += 2
			continue
		}
		// Unmapped pair: keep the lead byte so the next byte can pair again.
		out = appendRuneError(out)
		i++
	}
	return out
}

// eucKRCode computes the EUC-KR code index for a lead/trail pair, mirroring
// the mapping used by the x/text decoder.
func eucKRCode(c0, c1 byte) uint16 {
	var r uint16
	if c0 < 0xc7 {
		r = 178 * uint16(c0-0x81)
		switch {
		case 0x41 <= c1 && c1 < 0x5b:
			r += uint16(c1) - (0x41 - 0*26)
		case 0x61 <= c1 && c1 < 0x7b:
			r += uint16(c1) - (0x61 - 1*26)
		case 0x81 <= c1 && c1 < 0xff:
			r += uint16(c1) - (0x81 - 2*26)
		default:
			return 0xFFFF
		}
	} else if 0xa1 <= c1 && c1 < 0xff {
		r = 178*(0xc7-0x81) + uint16(c0-0xc7)*94 + uint16(c1-0xa1)
	} else {
		return 0xFFFF
	}
	return r
}

// appendRuneError appends the UTF-8 encoding of the replacement rune.
func appendRuneError(out []byte) []byte {
	var tmp [4]byte
	n := utf8.EncodeRune(tmp[:], utf8.RuneError)
	return append(out, tmp[:n]...)
}

// DecodeEUCKRPair decodes one two-byte EUC-KR (Code Page 949) character.
// ok is false when the pair is not a mapped character.
func DecodeEUCKRPair(c0, c1 byte) (r rune, ok bool) {
	if c0 < 0x81 || c0 >= 0xFE {
		return 0, false
	}
	code := eucKRCode(c0, c1)
	if int(code) >= len(decode) || decode[code] == 0 {
		return 0, false
	}
	return rune(decode[code]), true
}
