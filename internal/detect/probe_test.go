package detect

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"narak/internal/xls/cfb"
)

// buildCFB returns a compound file whose root holds the named streams.
func buildCFB(t *testing.T, streams map[string][]byte) []byte {
	t.Helper()
	w := cfb.NewWriter()
	for name, data := range streams {
		if err := w.AddStream(name, data); err != nil {
			t.Fatalf("AddStream(%q): %v", name, err)
		}
	}
	b, err := w.Bytes()
	if err != nil {
		t.Fatalf("cfb Bytes: %v", err)
	}
	return b
}

// hwpFileHeader returns an HWP 5.0 FileHeader stream with the given
// properties word.
func hwpFileHeader(props uint32) []byte {
	b := make([]byte, hwpFileHeaderSize)
	copy(b, "HWP Document File")
	binary.LittleEndian.PutUint32(b[32:], 0x05000000)
	binary.LittleEndian.PutUint32(b[36:], props)
	return b
}

// zipEntry is one file of a test ZIP package.
type zipEntry struct {
	name      string
	body      string
	encrypted bool
}

// buildZip returns a ZIP package holding entries in order.
func buildZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		fh := &zip.FileHeader{Name: e.name, Method: zip.Store}
		if e.encrypted {
			fh.Flags |= 0x1
		}
		w, err := zw.CreateHeader(fh)
		if err != nil {
			t.Fatalf("zip CreateHeader(%q): %v", e.name, err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatalf("zip Write(%q): %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	return buf.Bytes()
}

// contentTypes returns a [Content_Types].xml declaring the override types.
func contentTypes(types ...string) string {
	s := `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`
	s += `<Default Extension="xml" ContentType="application/xml"/>`
	for _, ct := range types {
		s += `<Override PartName="/p.xml" ContentType="application/vnd.` + ct + `"/>`
	}
	return s + `</Types>`
}

func TestProbe(t *testing.T) {
	cases := []struct {
		name      string
		data      []byte
		want      Format
		encrypted bool
	}{
		{"cfb hwp", buildCFB(t, map[string][]byte{"FileHeader": hwpFileHeader(0x1), "BodyText/Section0": {1}}), FormatHWP, false},
		{"cfb hwp password", buildCFB(t, map[string][]byte{"FileHeader": hwpFileHeader(0x3)}), FormatHWP, true},
		{"cfb xls", buildCFB(t, map[string][]byte{"Workbook": {9, 8}}), FormatXLS, false},
		{"cfb xls biff5", buildCFB(t, map[string][]byte{"Book": {9, 8}}), FormatXLS, false},
		{"cfb doc", buildCFB(t, map[string][]byte{"WordDocument": {1}, "1Table": {1}}), FormatDOC, false},
		{"cfb ppt", buildCFB(t, map[string][]byte{"PowerPoint Document": {1}, "Current User": {1}}), FormatPPT, false},
		{"cfb encrypted ooxml", buildCFB(t, map[string][]byte{"EncryptionInfo": {4}, "EncryptedPackage": {0}}), FormatOOXMLEncrypted, true},
		{"cfb msg", buildCFB(t, map[string][]byte{"__properties_version1.0": {0}}), FormatMSG, false},
		{"cfb other", buildCFB(t, map[string][]byte{"Something": {0}}), FormatUnknown, false},
		{"zip odt", buildZip(t, zipEntry{name: "mimetype", body: "application/vnd.oasis.opendocument.text"}, zipEntry{name: "content.xml", body: "<x/>"}), FormatODT, false},
		{"zip ods", buildZip(t, zipEntry{name: "mimetype", body: "application/vnd.oasis.opendocument.spreadsheet"}), FormatODS, false},
		{"zip odp", buildZip(t, zipEntry{name: "mimetype", body: "application/vnd.oasis.opendocument.presentation"}), FormatODP, false},
		{"zip hwpx mimetype", buildZip(t, zipEntry{name: "mimetype", body: "application/hwp+zip"}), FormatHWPX, false},
		{"zip hwpx part", buildZip(t, zipEntry{name: "Contents/content.hpf", body: "<x/>"}), FormatHWPX, false},
		{"zip docx", buildZip(t, zipEntry{name: "[Content_Types].xml", body: contentTypes("openxmlformats-officedocument.wordprocessingml.document.main+xml")}), FormatDOCX, false},
		{"zip docm", buildZip(t, zipEntry{name: "[Content_Types].xml", body: contentTypes("ms-word.document.macroEnabled.main+xml")}), FormatDOCX, false},
		// An embedded workbook is declared with the plain sheet type; the main part decides.
		{"zip docx with embedded xlsx", buildZip(t, zipEntry{name: "[Content_Types].xml", body: contentTypes("openxmlformats-officedocument.spreadsheetml.sheet", "openxmlformats-officedocument.wordprocessingml.document.main+xml")}), FormatDOCX, false},
		{"zip xlsx", buildZip(t, zipEntry{name: "[Content_Types].xml", body: contentTypes("openxmlformats-officedocument.spreadsheetml.sheet.main+xml")}), FormatXLSX, false},
		{"zip pptx", buildZip(t, zipEntry{name: "[Content_Types].xml", body: contentTypes("openxmlformats-officedocument.presentationml.presentation.main+xml")}), FormatPPTX, false},
		{"zip xlsx by part", buildZip(t, zipEntry{name: "xl/workbook.xml", body: "<x/>"}), FormatXLSX, false},
		{"zip plain archive", buildZip(t, zipEntry{name: "a.txt", body: "a"}), FormatZip, false},
		{"zip encrypted entry", buildZip(t, zipEntry{name: "a.txt", body: "a", encrypted: true}), FormatZip, true},
		{"pdf", []byte("%PDF-1.7\n1 0 obj"), FormatPDF, false},
		{"rtf", []byte(`{\rtf1\ansi hi}`), FormatRTF, false},
		{"html", []byte("<!DOCTYPE html><html><body>x</body></html>"), FormatHTML, false},
		{"hwpml", []byte(`<?xml version="1.0" encoding="UTF-8"?><HWPML Version="2.8">`), FormatHWPML, false},
		{"xml", []byte(`<?xml version="1.0"?><root/>`), FormatXML, false},
		{"hwp3", append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 64)...), FormatHWP3, false},
		{"hwp3 password", hwp3WithPassword(), FormatHWP3, true},
		{"utf-8 text", []byte("이름,금액\n홍길동,100\n"), FormatText, false},
		{"euc-kr text", []byte{0xc7, 0xd1, 0xb1, 0xdb, '\n'}, FormatText, false},
		{"eml standard", []byte("From: sender@example.com\r\nTo: reader@example.org\r\nSubject: Hello\r\n\r\nBody"), FormatEML, false},
		{"eml transport truncated", append([]byte("Delivered-To: reader@example.org\r\nReceived: from mail.example.com\r\n\tby mx.example.org "), bytes.Repeat([]byte("a"), headerBufferSize)...), FormatEML, false},
		{"eml with bom", []byte("\xEF\xBB\xBFFrom: a@example.com\nSubject: Hi\n\nText"), FormatEML, false},
		{"yaml frontmatter stays text", []byte("---\ntitle: Doc\nfrom: a\n---\nBody\n"), FormatText, false},
		{"url line stays text", []byte("http://example.com\nFrom: someone\n"), FormatText, false},
		{"binary", []byte{0, 1, 2, 3, 4, 5}, FormatUnknown, false},
		{"empty", nil, FormatUnknown, false},
		{"fasoo drm", []byte("<!-- FasooSecureContainer --> body"), FormatDRM, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ProbeBytes(c.data)
			if r.Format != c.want {
				t.Fatalf("Format = %v, want %v (reason %q)", r.Format, c.want, r.Reason)
			}
			if r.Encrypted != c.encrypted {
				t.Errorf("Encrypted = %v, want %v (reason %q)", r.Encrypted, c.encrypted, r.Reason)
			}
			if r.Reason == "" && c.want != FormatUnknown {
				t.Errorf("empty Reason")
			}
		})
	}
}

func TestWithExt(t *testing.T) {
	hwp := ProbeBytes(buildCFB(t, map[string][]byte{"FileHeader": hwpFileHeader(0)}))
	cfbOther := ProbeBytes(buildCFB(t, map[string][]byte{"Something": {0}}))
	noSig := ProbeBytes([]byte{0, 1, 2})
	text := ProbeBytes([]byte("a,b\n1,2\n"))
	emlData := ProbeBytes([]byte("From: sender@example.com\r\nSubject: Hello\r\n\r\nBody"))
	cases := []struct {
		name        string
		in          Result
		ext         string
		want        Format
		byExt       bool
		extMismatch bool
	}{
		{"content wins over ext", hwp, ".xls", FormatHWP, false, true},
		{"matching ext", hwp, ".HWP", FormatHWP, false, false},
		{"template ext matches", hwp, ".hwt", FormatHWP, false, false},
		{"cfb unknown takes cfb ext", cfbOther, ".xls", FormatXLS, true, false},
		{"cfb unknown refuses zip ext", cfbOther, ".docx", FormatUnknown, false, false},
		{"no signature takes ext", noSig, ".csv", FormatText, true, false},
		{"no signature unknown ext", noSig, ".xyz", FormatUnknown, false, false},
		{"text keeps csv", text, ".csv", FormatText, false, false},
		{"text in xls", text, ".xls", FormatText, false, true},
		{"minimal text eml takes eml ext", text, ".eml", FormatEML, true, false},
		{"eml saved as txt", emlData, ".txt", FormatEML, false, true},
		{"eml matching ext", emlData, ".eml", FormatEML, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := c.in.WithExt(c.ext)
			if r.Format != c.want || r.ByExtension != c.byExt || r.ExtMismatch != c.extMismatch {
				t.Fatalf("WithExt(%q) = {Format:%v ByExtension:%v ExtMismatch:%v}, want {%v %v %v}",
					c.ext, r.Format, r.ByExtension, r.ExtMismatch, c.want, c.byExt, c.extMismatch)
			}
		})
	}
}

func TestConvertible(t *testing.T) {
	cases := []struct {
		name string
		r    Result
		kind ErrorKind // 0 = convertible
	}{
		{"hwp", Result{Format: FormatHWP}, 0},
		{"text", Result{Format: FormatText}, 0},
		{"drm", Result{Format: FormatDRM}, KindProtected},
		{"hwp password", Result{Format: FormatHWP, Encrypted: true}, KindProtected},
		{"encrypted ooxml", Result{Format: FormatOOXMLEncrypted, Encrypted: true}, KindProtected},
		{"hwp3", Result{Format: FormatHWP3}, 0},
		{"hwp3 password", Result{Format: FormatHWP3, Encrypted: true}, KindProtected},
		{"msg", Result{Format: FormatMSG}, KindUnsupported},
		{"eml", Result{Format: FormatEML}, 0},
		{"unknown", Result{}, KindUnsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.r.Convertible("f")
			if c.kind == 0 {
				if err != nil {
					t.Fatalf("Convertible = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, &Error{Kind: c.kind}) {
				t.Fatalf("Convertible = %v, want kind %v", err, c.kind)
			}
			var de *Error
			if !errors.As(err, &de) || de.Format != c.r.Format {
				t.Fatalf("Convertible error does not carry the format: %v", err)
			}
		})
	}
}

func TestProbeFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "renamed.xls")
	if err := os.WriteFile(p, buildCFB(t, map[string][]byte{"FileHeader": hwpFileHeader(0)}), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := ProbeFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != FormatHWP || !r.ExtMismatch {
		t.Fatalf("ProbeFile = %+v, want hwp with ExtMismatch", r)
	}
	if _, err := ProbeFile(filepath.Join(dir, "missing.hwp")); !errors.Is(err, &Error{Kind: KindRead}) {
		t.Fatalf("missing file error = %v, want KindRead", err)
	}
}

func TestFormatTableComplete(t *testing.T) {
	for f := FormatUnknown; int(f) < len(formatTable); f++ {
		if f.String() == "" {
			t.Errorf("format %d has no name", int(f))
		}
	}
	if Format(-1).String() != "unknown" || Format(len(formatTable)).String() != "unknown" {
		t.Errorf("out-of-range formats must read as unknown")
	}
	if FormatXLSX.Ext() != ".xlsx" || FormatDRM.Ext() != "" {
		t.Errorf("Ext: got %q %q", FormatXLSX.Ext(), FormatDRM.Ext())
	}
}

// hwp3WithPassword returns an HWP 3.0 header whose document info block has
// a non-zero 암호 word (offset 96 of the block, 126 of the file).
func hwp3WithPassword() []byte {
	b := append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 160)...)
	b[126], b[127] = 0x1c, 0xfc
	return b
}
