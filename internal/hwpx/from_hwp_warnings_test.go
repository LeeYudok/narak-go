package hwpx

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPAE_HWP_to_HWPX_WarningsAndRefs_Spec(t *testing.T) {
	hwpBytes, err := os.ReadFile(filepath.Join("..", "..", "scripts", "go", "pae", "testdata", "hwp-family", "table-001.hwp"))
	if err != nil {
		t.Fatalf("read view-text.hwp: %v", err)
	}
	out, warnings, err := ConvertFromHWPReport(hwpBytes)
	if err != nil {
		t.Fatalf("ConvertFromHWPReport: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected 0 warnings, got %v", warnings)
	}
	if err := ValidatePackageRefs(out); err != nil {
		t.Fatalf("ValidatePackageRefs(valid): %v", err)
	}

	if _, _, err := ConvertFromHWPReport([]byte("not-an-hwp")); err == nil {
		t.Fatalf("expected error for invalid HWP bytes")
	}

	// Build a corrupt HWPX missing Contents/header.xml.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("Contents/content.hpf")
	_, _ = w.Write([]byte(`<opf:package xmlns:opf="http://www.idpf.org/2007/opf"><opf:manifest><opf:item id="header" href="header.xml"/></opf:manifest></opf:package>`))
	w2, _ := zw.Create("Contents/section0.xml")
	_, _ = w2.Write([]byte(`<hs:sec/>`))
	_ = zw.Close()
	if err := ValidatePackageRefs(buf.Bytes()); err == nil {
		t.Fatalf("expected error for HWPX missing Contents/header.xml")
	}
}
