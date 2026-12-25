package detect

import (
	"errors"
	"testing"
)

// TestPAE_ContentFirst_ProbeSpec 는 확장자가 틀리거나 보호된 파일에서도
// 내용 기반 감지가 결정적이고 정확하게 동작하는지 고정한다.
func TestPAE_ContentFirst_ProbeSpec(t *testing.T) {
	cases := []struct {
		name         string
		data         []byte
		ext          string
		wantFormat   Format
		wantMismatch bool
	}{
		{
			name:         "pdf saved as txt",
			data:         []byte("%PDF-1.4\n%%EOF\n"),
			ext:          ".txt",
			wantFormat:   FormatPDF,
			wantMismatch: true,
		},
		{
			name:         "pdf saved as xlsx",
			data:         []byte("%PDF-1.7\n"),
			ext:          ".xlsx",
			wantFormat:   FormatPDF,
			wantMismatch: true,
		},
		{
			name:         "rtf saved as doc",
			data:         []byte(`{\rtf1\ansi hello}`),
			ext:          ".doc",
			wantFormat:   FormatRTF,
			wantMismatch: true,
		},
		{
			name:         "html saved as xls",
			data:         []byte("<!DOCTYPE html><html><body>hi</body></html>"),
			ext:          ".xls",
			wantFormat:   FormatHTML,
			wantMismatch: true,
		},
		{
			name:         "drmone saved as xlsx",
			data:         []byte("DRMONE_HEADER_V1\x00\x00"),
			ext:          ".xlsx",
			wantFormat:   FormatDRM,
			wantMismatch: false,
		},
		{
			name:         "fasoo drm saved as pdf",
			data:         []byte("<!-- FasooSecureContainer\x00"),
			ext:          ".pdf",
			wantFormat:   FormatDRM,
			wantMismatch: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r1 := ProbeBytes(tc.data).WithExt(tc.ext)
			r2 := ProbeBytes(tc.data).WithExt(tc.ext)
			if r1 != r2 {
				t.Fatalf("ProbeBytes non-deterministic: %+v != %+v", r1, r2)
			}
			if r1.Format != tc.wantFormat {
				t.Errorf("Format = %v, want %v", r1.Format, tc.wantFormat)
			}
			if r1.ExtMismatch != tc.wantMismatch {
				t.Errorf("ExtMismatch = %v, want %v", r1.ExtMismatch, tc.wantMismatch)
			}
		})
	}
}

func TestPAE_HWP_ProtectedInputErrorKinds_Spec(t *testing.T) {
	cases := []struct {
		name   string
		ext    string
		data   []byte
		format Format
	}{
		{"Fasoo", ".hwp", []byte("<!-- FasooSecureContainer -->"), FormatDRM},
		{"DRMONE", ".hwpx", []byte("DRMONE wrapper"), FormatDRM},
		{"HWP5 password", ".hwp", buildCFB(t, map[string][]byte{"FileHeader": hwpFileHeader(2)}), FormatHWP},
		{"HWP3 password", ".hwp", hwp3WithPassword(), FormatHWP3},
		{"encrypted HWPX entry", ".hwpx", buildZip(t,
			zipEntry{name: "mimetype", body: "application/hwp+zip"},
			zipEntry{name: "Contents/section0.xml", body: "encrypted", encrypted: true},
		), FormatHWPX},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ProbeBytes(c.data).WithExt(c.ext)
			if r.Format != c.format {
				t.Fatalf("detected %s, want %s", r.Format, c.format)
			}
			err := r.Convertible("sample" + c.ext)
			var protected *Error
			if !errors.Is(err, &Error{Kind: KindProtected}) || !errors.As(err, &protected) || protected.Format != c.format {
				t.Fatalf("Convertible = %v, want protected %s", err, c.format)
			}
		})
	}
}
