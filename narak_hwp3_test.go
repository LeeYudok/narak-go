package narak

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"narak/internal/detect"
)

// TestPAE_HWP3_Dispatch_Spec pins #16: Read routes an HWP 3.0 file by its
// content to the HWP 3.0 reader, and a password-protected one fails as a
// protected document instead of reaching the HWP 5.0 parser.
func TestPAE_HWP3_Dispatch_Spec(t *testing.T) {
	src := filepath.Join("internal", "hwp3", "testdata", "hwp3-empty-cell.hwp")
	doc, err := Read(src)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	tables := 0
	for _, b := range doc.Sections[0].Blocks {
		if b.Table != nil {
			tables++
		}
	}
	if tables != 2 {
		t.Errorf("tables = %d, want 2", tables)
	}

	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	b[30+96], b[30+97] = 0x1c, 0xfc
	locked := filepath.Join(t.TempDir(), "locked.hwp")
	if err := os.WriteFile(locked, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(locked); !errors.Is(err, &detect.Error{Kind: detect.KindProtected}) {
		t.Fatalf("Read(locked) = %v, want KindProtected", err)
	}
}
