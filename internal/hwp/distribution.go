package hwp

import (
	"encoding/binary"
	"fmt"
)

// A 배포용 (distribution) document keeps its body in ViewText/SectionN instead
// of BodyText/SectionN. Each such stream starts with an unencrypted
// DISTRIBUTE_DOC_DATA record whose 256-byte payload, once unscrambled, holds
// the AES-128 key; the rest of the stream is the section, AES-128-ECB
// encrypted and then compressed as usual. Spec 3.2.11 (배포용 문서).

const distributeDocDataSize = 256

// decryptViewText returns the section stream inside a ViewText stream,
// decrypted but still compressed when the document is.
func decryptViewText(b []byte) ([]byte, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("%w: ViewText stream is %d bytes", ErrDistribution, len(b))
	}
	h := binary.LittleEndian.Uint32(b)
	off := 4
	size := int(h >> 20)
	if size == 0xFFF {
		if len(b) < 8 {
			return nil, fmt.Errorf("%w: truncated DISTRIBUTE_DOC_DATA size", ErrDistribution)
		}
		size = int(binary.LittleEndian.Uint32(b[4:]))
		off = 8
	}
	if tag := uint16(h & 0x3FF); tag != TagDistributeDocData {
		return nil, fmt.Errorf("%w: ViewText starts with tag %d, want DISTRIBUTE_DOC_DATA", ErrDistribution, tag)
	}
	if size < distributeDocDataSize || size > len(b)-off {
		return nil, fmt.Errorf("%w: DISTRIBUTE_DOC_DATA is %d bytes, want %d", ErrDistribution, size, distributeDocDataSize)
	}
	key := distributionKey(b[off : off+distributeDocDataSize])
	return decryptAES128ECB(b[off+size:], key), nil
}

// distributionKey returns the AES key in a DISTRIBUTE_DOC_DATA payload: it
// starts at 4 + (low nibble of the first byte) of the unscrambled payload.
func distributionKey(data []byte) [16]byte {
	buf := scrambleDocData(data)
	var key [16]byte
	start := 4 + int(buf[0]&0x0F)
	copy(key[:], buf[start:start+16])
	return key
}

// scrambleDocData XORs a DISTRIBUTE_DOC_DATA payload with its key stream.
// The first four bytes seed the Microsoft C runtime rand(); the generator
// yields a key byte and a run length (1-16), and the payload from byte 4 on
// is XORed with that byte for that many positions. XOR makes the operation
// its own inverse, so it both scrambles and unscrambles.
func scrambleDocData(data []byte) [distributeDocDataSize]byte {
	var buf [distributeDocDataSize]byte
	copy(buf[:], data)
	seed := binary.LittleEndian.Uint32(buf[:])
	rand := func() uint32 {
		seed = seed*214013 + 2531011
		return seed >> 16 & 0x7FFF
	}
	var x byte
	run := uint32(0)
	for i := range buf {
		if run == 0 {
			x = byte(rand())
			run = rand()&0x0F + 1
		}
		if i >= 4 {
			buf[i] ^= x
		}
		run--
	}
	return buf
}
