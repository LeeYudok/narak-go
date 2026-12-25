package narak

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPAE_HWP3_ToHWPX_Route_Spec(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "out.hwpx")
	if err := Convert(filepath.Join("internal", "hwp3", "testdata", "hwp3-empty-cell.hwp"), dst); err != nil {
		t.Fatalf("Convert(hwp3 -> hwpx): %v", err)
	}
	doc, err := Read(dst)
	if err != nil {
		t.Fatalf("Read(out.hwpx): %v", err)
	}
	if len(doc.Sections) == 0 {
		t.Fatalf("expected non-empty sections in converted HWPX")
	}

	// Encrypted HWP 3.0 header (signature + encrypted flag at offset 124)
	encPath := filepath.Join(t.TempDir(), "enc.hwp")
	hdr := make([]byte, 160)
	copy(hdr, "HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05")
	hdr[124] = 1
	if err := os.WriteFile(encPath, hdr, 0o644); err != nil {
		t.Fatalf("write enc.hwp: %v", err)
	}
	if err := Convert(encPath, filepath.Join(t.TempDir(), "enc.hwpx")); err == nil {
		t.Fatalf("expected error for encrypted HWP 3.0 input, got nil")
	}
}
