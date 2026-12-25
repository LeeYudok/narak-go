package hwp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// encryptBlockForTest is the forward AES-128 cipher, test-only: the package
// never encrypts, but a fixture needs ciphertext.
func encryptBlockForTest(rk *aes128Key, s *[16]byte) {
	addRoundKey(s, &rk[0])
	for r := 1; r <= 10; r++ {
		for i := range s {
			s[i] = aesSbox[s[i]]
		}
		var t [16]byte
		for c := 0; c < 4; c++ {
			for row := 0; row < 4; row++ {
				t[4*c+row] = s[4*((c+row)%4)+row]
			}
		}
		*s = t
		if r < 10 {
			for c := 0; c < 4; c++ {
				a0, a1, a2, a3 := s[4*c], s[4*c+1], s[4*c+2], s[4*c+3]
				s[4*c] = gmul(a0, 2) ^ gmul(a1, 3) ^ a2 ^ a3
				s[4*c+1] = a0 ^ gmul(a1, 2) ^ gmul(a2, 3) ^ a3
				s[4*c+2] = a0 ^ a1 ^ gmul(a2, 2) ^ gmul(a3, 3)
				s[4*c+3] = gmul(a0, 3) ^ a1 ^ a2 ^ gmul(a3, 2)
			}
		}
		addRoundKey(s, &rk[r])
	}
}

// viewTextForTest wraps a section stream the way 한글 writes a 배포용
// ViewText stream: a DISTRIBUTE_DOC_DATA record, then the section encrypted
// with AES-128-ECB under the key hidden in that record.
func viewTextForTest(section []byte, key [16]byte) []byte {
	var plain [distributeDocDataSize]byte
	for i := range plain {
		plain[i] = byte(i*7 + 3)
	}
	start := 4 + int(plain[0]&0x0F)
	copy(plain[start:], key[:])
	stored := scrambleDocData(plain[:])

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(TagDistributeDocData)|uint32(distributeDocDataSize)<<20)
	out.Write(stored[:])
	rk := expandAES128(key)
	for off := 0; off < len(section); off += 16 {
		var blk [16]byte
		copy(blk[:], section[off:])
		encryptBlockForTest(&rk, &blk)
		out.Write(blk[:])
	}
	return out.Bytes()
}

// TestPAE_HWP_Distribution_Spec pins 배포용 decryption: three real
// documents failed narak.Read with "decryption not implemented". The section
// stream must come back byte for byte, and a ViewText stream that does not
// start with DISTRIBUTE_DOC_DATA must fail with ErrDistribution.
func TestPAE_HWP_Distribution_Spec(t *testing.T) {
	section := append(testRecordBytes(TagParaHeader, 0, make([]byte, 22)), testRecordBytes(TagParaText, 1, []byte{'A', 0, 'B', 0})...)
	key := [16]byte{0x2b, 0x7e, 0x15, 0x16, 0x28, 0xae, 0xd2, 0xa6, 0xab, 0xf7, 0x15, 0x88, 0x09, 0xcf, 0x4f, 0x3c}
	var plain [distributeDocDataSize]byte
	plain[0] = 0x05 // key at 4 + 5
	copy(plain[9:], key[:])
	stored := scrambleDocData(plain[:])
	if stored == plain {
		t.Fatalf("scrambleDocData left the payload unchanged")
	}
	if got := distributionKey(stored[:]); got != key {
		t.Fatalf("distributionKey = %x, want %x", got, key)
	}

	got, err := decryptViewText(viewTextForTest(section, key))
	if err != nil {
		t.Fatalf("decryptViewText: %v", err)
	}
	if !bytes.HasPrefix(got, section) || len(got)-len(section) >= 16 {
		t.Fatalf("decrypted %x, want %x plus < 16 pad bytes", got, section)
	}
	recs, err := ReadRecords(got[:len(section)])
	if err != nil || len(recs) != 1 || len(recs[0].Children) != 1 {
		t.Fatalf("records = %v, %v", recs, err)
	}

	if _, err := decryptViewText(section); !errors.Is(err, ErrDistribution) {
		t.Fatalf("plain section: err = %v, want ErrDistribution", err)
	}
}

func testRecordBytes(tag, level uint16, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(tag)|uint32(level)<<10|uint32(len(data))<<20)
	b.Write(data)
	return b.Bytes()
}
