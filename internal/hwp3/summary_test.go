package hwp3

import (
	"encoding/binary"
	"testing"
)

func putHChars(dst []byte, chars ...uint16) {
	for i, ch := range chars {
		if i*2+1 < len(dst) {
			binary.LittleEndian.PutUint16(dst[i*2:i*2+2], ch)
		}
	}
}

func TestReadSummary(t *testing.T) {
	raw := make([]byte, signatureSize+docInfoSize+summarySize)
	copy(raw, Signature)
	sum := raw[signatureSize+docInfoSize:]
	// Field 0 (Title): "Report"
	putHChars(sum[0:112], 'R', 'e', 'p', 'o', 'r', 't')
	// Field 1 (Subject): "Q4"
	putHChars(sum[112:224], 'Q', '4')
	// Field 2 (Author): "Kim"
	putHChars(sum[224:336], 'K', 'i', 'm')
	// Field 3 (Date): "2026"
	putHChars(sum[336:448], '2', '0', '2', '6')
	// Field 4 & 5 (Keywords): "go", "hwp"
	putHChars(sum[448:560], 'g', 'o')
	putHChars(sum[560:672], 'h', 'w', 'p')
	// Field 6 (Etc): "note"
	putHChars(sum[672:784], 'n', 'o', 't', 'e')

	got, err := ReadSummary(raw)
	if err != nil {
		t.Fatalf("ReadSummary: %v", err)
	}
	if got.Title != "Report" || got.Subject != "Q4" || got.Author != "Kim" || got.Date != "2026" || got.Keywords != "go, hwp" || got.Etc != "note" {
		t.Fatalf("unexpected summary: %+v", got)
	}

	if _, err := ReadSummary([]byte("not hwp3")); err == nil {
		t.Error("expected error for non-HWP3 input")
	}
	if _, err := ReadSummary(raw[:signatureSize+docInfoSize+10]); err == nil {
		t.Error("expected error for truncated summary")
	}
}
