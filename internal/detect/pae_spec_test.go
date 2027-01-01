package detect

import (
	"encoding/binary"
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

// TestPAE_BinaryOfficeEncrypted_Spec 는 암호가 걸린 PPT(암호화된 CurrentUserAtom)와
// XLS(FILEPASS 레코드)를 보호된 문서로 감지하는지 고정한다. 감지하지 못하면
// 암호화된 바이트를 레코드로 읽어 빈 결과를 내거나 수 GB를 할당한다.
func TestPAE_BinaryOfficeEncrypted_Spec(t *testing.T) {
	currentUser := func(token uint32) []byte {
		b := make([]byte, 20)
		binary.LittleEndian.PutUint32(b[4:8], 20)
		binary.LittleEndian.PutUint32(b[12:16], token)
		return b
	}
	biff := func(types ...uint16) []byte {
		var b []byte
		for _, typ := range types {
			rec := make([]byte, 4+2)
			binary.LittleEndian.PutUint16(rec[0:2], typ)
			binary.LittleEndian.PutUint16(rec[2:4], 2)
			b = append(b, rec...)
		}
		return b
	}
	const bof, codepage = 0x0809, 0x0042
	cases := []struct {
		name      string
		streams   map[string][]byte
		format    Format
		encrypted bool
	}{
		{"ppt plain", map[string][]byte{"PowerPoint Document": {0}, "Current User": currentUser(0xE391C05F)}, FormatPPT, false},
		{"ppt encrypted", map[string][]byte{"PowerPoint Document": {0}, "Current User": currentUser(pptEncryptedToken)}, FormatPPT, true},
		{"ppt short current user", map[string][]byte{"PowerPoint Document": {0}, "Current User": {1, 2}}, FormatPPT, false},
		{"xls plain", map[string][]byte{"Workbook": biff(bof, codepage, biffEOF, biffFilePass)}, FormatXLS, false},
		{"xls FILEPASS", map[string][]byte{"Workbook": biff(bof, biffFilePass, codepage, biffEOF)}, FormatXLS, true},
		{"biff5 FILEPASS", map[string][]byte{"Book": biff(bof, biffFilePass, biffEOF)}, FormatXLS, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ProbeBytes(buildCFB(t, tc.streams))
			if r.Format != tc.format || r.Encrypted != tc.encrypted {
				t.Fatalf("Probe = %v encrypted=%v (%s), want %v encrypted=%v", r.Format, r.Encrypted, r.Reason, tc.format, tc.encrypted)
			}
			err := r.Convertible("x")
			if got := errors.Is(err, &Error{Kind: KindProtected}); got != tc.encrypted {
				t.Fatalf("Convertible = %v, want protected=%v", err, tc.encrypted)
			}
		})
	}
}
