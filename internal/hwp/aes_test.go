package hwp

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// TestAES128DecryptFIPS197 checks the hand-written inverse cipher against the
// FIPS-197 Appendix C.1 vector.
func TestAES128DecryptFIPS197(t *testing.T) {
	keyB, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	ct, _ := hex.DecodeString("69c4e0d86a7b0430d8cdb78070b4c55a")
	want, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	var key [16]byte
	copy(key[:], keyB)
	got := decryptAES128ECB(append(ct, ct...), key)
	if !bytes.Equal(got, append(want, want...)) {
		t.Fatalf("decrypt = %x, want %x twice", got, want)
	}
}
