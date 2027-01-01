package cfb

import (
	"bytes"
	"testing"
)

// Some writers leave out the unused end of the last sector.
func TestPAE_CFB_ShortLastSector_Spec(t *testing.T) {
	r := &Reader{src: bytes.NewReader(append(make([]byte, 512), "tail"...)), size: 516, sectorSize: 512}
	got, err := r.sector(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 512 || string(got[:4]) != "tail" || !bytes.Equal(got[4:], make([]byte, 508)) {
		t.Errorf("sector = %d bytes, %q", len(got), got[:8])
	}
	if _, err := r.sector(1); err == nil {
		t.Error("a sector wholly beyond the end was accepted")
	}
}
