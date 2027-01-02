package detect

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/xls/cfb"
)

// Format is a concrete document format, one level below the container Type.
// Several formats share a container: hwp, xls, doc and ppt are all CFB, and
// hwpx, xlsx, docx, pptx and the ODF formats are all ZIP. Probe tells them
// apart by looking inside the container.
type Format int

const (
	// FormatUnknown means the content did not identify a format.
	FormatUnknown        Format = iota
	FormatHWP                   // HWP 5.0 (CFB)
	FormatHWP3                  // HWP 3.0 (own binary layout, read only)
	FormatHWPX                  // HWPX (ZIP, OWPML)
	FormatHWPML                 // HWPML (single XML file)
	FormatXLS                   // Excel BIFF (CFB)
	FormatXLSX                  // Excel OOXML (ZIP)
	FormatDOC                   // Word binary (CFB)
	FormatDOCX                  // Word OOXML (ZIP)
	FormatPPT                   // PowerPoint binary (CFB)
	FormatPPTX                  // PowerPoint OOXML (ZIP)
	FormatODT                   // OpenDocument text (ZIP)
	FormatODS                   // OpenDocument spreadsheet (ZIP)
	FormatODP                   // OpenDocument presentation (ZIP)
	FormatPDF                   // PDF
	FormatRTF                   // RTF
	FormatHTML                  // HTML
	FormatXML                   // XML that is not HWPML
	FormatText                  // plain text (txt, csv, shell script)
	FormatOOXMLEncrypted        // password-protected OOXML (CFB EncryptedPackage)
	FormatMSG                   // Outlook message (CFB)
	FormatZip                   // ZIP archive that is not a known document
	FormatDRM                   // DRM-wrapped document (Fasoo, DRMONE)
	FormatImage                 // raster image
	FormatGzip                  // gzip stream
	FormatEML                   // RFC 5322 / MIME email message
)

// formatInfo is the static description of one Format: its display name and
// the file extensions that legitimately carry it. The first extension is the
// canonical one.
type formatInfo struct {
	name string
	exts []string
}

// formatTable is an immutable lookup table indexed by Format.
var formatTable = [...]formatInfo{
	FormatUnknown:        {"unknown", nil},
	FormatHWP:            {"hwp", []string{".hwp", ".hwt"}},
	FormatHWP3:           {"hwp3", []string{".hwp"}},
	FormatHWPX:           {"hwpx", []string{".hwpx", ".hwtx"}},
	FormatHWPML:          {"hwpml", []string{".hml", ".hwpml"}},
	FormatXLS:            {"xls", []string{".xls", ".xlt"}},
	FormatXLSX:           {"xlsx", []string{".xlsx", ".xlsm", ".xltx", ".xltm"}},
	FormatDOC:            {"doc", []string{".doc", ".dot"}},
	FormatDOCX:           {"docx", []string{".docx", ".docm", ".dotx", ".dotm"}},
	FormatPPT:            {"ppt", []string{".ppt", ".pot", ".pps"}},
	FormatPPTX:           {"pptx", []string{".pptx", ".pptm", ".potx", ".ppsx", ".ppsm"}},
	FormatODT:            {"odt", []string{".odt", ".ott"}},
	FormatODS:            {"ods", []string{".ods", ".ots"}},
	FormatODP:            {"odp", []string{".odp", ".otp"}},
	FormatPDF:            {"pdf", []string{".pdf"}},
	FormatRTF:            {"rtf", []string{".rtf"}},
	FormatHTML:           {"html", []string{".html", ".htm"}},
	FormatXML:            {"xml", []string{".xml"}},
	FormatText:           {"text", []string{".txt", ".csv", ".tsv", ".sh", ".log", ".md"}},
	FormatOOXMLEncrypted: {"ooxml-encrypted", []string{".docx", ".xlsx", ".pptx", ".docm", ".xlsm", ".pptm"}},
	FormatMSG:            {"msg", []string{".msg"}},
	FormatZip:            {"zip", []string{".zip"}},
	FormatDRM:            {"drm", nil},
	FormatImage:          {"image", []string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".tif", ".tiff"}},
	FormatGzip:           {"gzip", []string{".gz", ".tgz"}},
	FormatEML:            {"eml", []string{".eml"}},
}

func (f Format) info() formatInfo {
	if f < 0 || int(f) >= len(formatTable) {
		return formatTable[FormatUnknown]
	}
	return formatTable[f]
}

// String returns the short lower-case name of the format.
func (f Format) String() string { return f.info().name }

// Ext returns the canonical file extension of the format (".hwp"), or "" when
// the format has none.
func (f Format) Ext() string {
	exts := f.info().exts
	if len(exts) == 0 {
		return ""
	}
	return exts[0]
}

// MatchesExt reports whether ext (".XLSX" or ".xlsx") is a usual extension
// for the format.
func (f Format) MatchesExt(ext string) bool {
	ext = strings.ToLower(ext)
	for _, e := range f.info().exts {
		if e == ext {
			return true
		}
	}
	return false
}

// container returns the container Type a format is stored in. It is used to
// accept the extension as a tie-break only when it agrees with the content.
func (f Format) container() Type {
	switch f {
	case FormatHWP, FormatXLS, FormatDOC, FormatPPT, FormatOOXMLEncrypted, FormatMSG:
		return CFB
	case FormatHWPX, FormatXLSX, FormatDOCX, FormatPPTX, FormatODT, FormatODS, FormatODP, FormatZip:
		return Zip
	case FormatPDF:
		return PDF
	case FormatRTF:
		return RTF
	case FormatHTML:
		return HTML
	case FormatXML, FormatHWPML:
		return XML
	default:
		return Unknown
	}
}

// formatForExt maps a file extension to the format it normally carries. The
// HWP 3.0 entry is skipped because ".hwp" means HWP 5.0 unless the content
// says otherwise.
func formatForExt(ext string) (Format, bool) {
	for f := FormatHWP; int(f) < len(formatTable); f++ {
		if f == FormatHWP3 || f == FormatOOXMLEncrypted {
			continue
		}
		if f.MatchesExt(ext) {
			return f, true
		}
	}
	return FormatUnknown, false
}

// Result is the outcome of a content probe.
type Result struct {
	// Container is the outer signature (CFB, Zip, PDF, ...).
	Container Type
	// Format is the concrete document format.
	Format Format
	// Encrypted is set when the document is password protected.
	Encrypted bool
	// ByExtension is set when the content could not tell the format and the
	// file extension decided it.
	ByExtension bool
	// ExtMismatch is set when the content decided a format that the file
	// extension does not name (an .xls file holding an HWP document).
	ExtMismatch bool
	// Reason is a short human-readable account of the decision.
	Reason string
}

// ErrorKind classifies why a probed document cannot be converted.
type ErrorKind int

const (
	// KindRead means the file could not be read.
	KindRead ErrorKind = iota + 1
	// KindProtected means the document is DRM-wrapped or password protected.
	KindProtected
	// KindUnsupported means the format is recognized but has no converter,
	// or is not recognized at all.
	KindUnsupported
)

func (k ErrorKind) String() string {
	switch k {
	case KindRead:
		return "read"
	case KindProtected:
		return "protected"
	case KindUnsupported:
		return "unsupported"
	default:
		return "unknown"
	}
}

// Error reports a probe failure or an unconvertible document.
type Error struct {
	Kind   ErrorKind
	Path   string
	Format Format
	Err    error
}

func (e *Error) Error() string {
	switch e.Kind {
	case KindProtected:
		return fmt.Sprintf("%s: 보호된 문서(%s)는 해제 후 변환해야 합니다", e.Path, e.Format)
	case KindUnsupported:
		return fmt.Sprintf("%s: 지원하지 않는 형식(%s)입니다", e.Path, e.Format)
	default:
		return fmt.Sprintf("%s: 형식 감지 실패: %v", e.Path, e.Err)
	}
}

func (e *Error) Unwrap() error { return e.Err }

// Is lets errors.Is match on Kind alone: errors.Is(err, &detect.Error{Kind: detect.KindProtected}).
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	return t.Kind == e.Kind
}

// Probe identifies the document format of size bytes readable from ra. It
// looks at the signature first and then inside CFB and ZIP containers, so it
// never trusts a file name. Use WithExt to apply an extension tie-break.
func Probe(ra io.ReaderAt, size int64) Result {
	head := make([]byte, min(size, headerBufferSize))
	n, err := ra.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Result{Reason: "read failed: " + err.Error()}
	}
	head = head[:n]
	if bytes.HasPrefix(head, hwp3Magic) {
		r := Result{Format: FormatHWP3, Reason: "HWP 3.0 signature"}
		if len(head) >= hwp3EncryptedOffset+2 && binary.LittleEndian.Uint16(head[hwp3EncryptedOffset:]) != 0 {
			r.Encrypted, r.Reason = true, "HWP 3.0 signature; password"
		}
		return r
	}
	if looksLikeOldExcel(head) {
		return Result{Format: FormatXLS, Reason: "Excel 3.0/4.0 BOF record"}
	}
	t := FromBytes(head, size)
	r := Result{Container: t}
	switch t {
	case FasooDRM, DRMONE:
		r.Format, r.Reason = FormatDRM, t.String()+" wrapper"
	case CFB:
		probeCFB(ra, size, &r)
	case Zip:
		probeZip(ra, size, &r)
	case PDF:
		r.Format, r.Reason = FormatPDF, "%PDF signature"
	case RTF:
		r.Format, r.Reason = FormatRTF, "{\\rtf signature"
	case HTML:
		r.Format, r.Reason = FormatHTML, "HTML markup"
	case XML:
		body, _ := stripBOM(head)
		if bytes.Contains(body, hwpmlRoot) {
			r.Format, r.Reason = FormatHWPML, "<HWPML root"
		} else {
			r.Format, r.Reason = FormatXML, "XML declaration"
		}
	case Image:
		r.Format, r.Reason = FormatImage, "image signature"
	case Gzip:
		r.Format, r.Reason = FormatGzip, "gzip signature"
	default:
		if looksLikeEML(head) {
			r.Format, r.Reason = FormatEML, "RFC 5322 email headers"
		} else if looksLikeText(head) {
			r.Format, r.Reason = FormatText, "text bytes"
		} else {
			r.Reason = "no known signature"
		}
	}
	return r
}

// looksLikeOldExcel recognises an Excel 3.0 or 4.0 worksheet, a bare record
// stream that opens with a BOF record.
func looksLikeOldExcel(head []byte) bool {
	return len(head) >= 8 && head[0] == 0x09 && (head[1] == 0x02 || head[1] == 0x04) &&
		head[2] >= 6 && head[2] <= 8 && head[3] == 0 && head[6] == 0x10 && head[7] == 0
}

// WithExt applies the file extension ext as a tie-break and fills
// ExtMismatch. The extension decides only when the content did not: the
// format is unknown, or the container is known but its inner layout was not
// recognized and the extension names a format of that same container. Plain
// text keeps the extension's format when it is a text-like one, so a .csv
// stays a CSV.
func (r Result) WithExt(ext string) Result {
	ext = strings.ToLower(ext)
	extFormat, ok := formatForExt(ext)
	switch {
	case r.Format == FormatUnknown && ok && (r.Container == Unknown || extFormat.container() == r.Container):
		r.Format, r.ByExtension = extFormat, true
		r.Reason = strings.TrimPrefix(r.Reason+"; extension "+ext, "; ")
	case r.Format == FormatText && ok && extFormat == FormatEML:
		r.Format, r.ByExtension = FormatEML, true
		r.Reason = strings.TrimPrefix(r.Reason+"; extension "+ext, "; ")
	case r.Format == FormatUnknown, r.Format == FormatDRM:
		// Nothing to compare against.
	default:
		r.ExtMismatch = !r.Format.MatchesExt(ext)
	}
	return r
}

// Convertible returns a *Error when the document cannot be converted because
// it is protected or its format has no converter.
func (r Result) Convertible(path string) error {
	if r.Format == FormatDRM || r.Encrypted || r.Format == FormatOOXMLEncrypted {
		return &Error{Kind: KindProtected, Path: path, Format: r.Format}
	}
	switch r.Format {
	case FormatUnknown, FormatMSG, FormatZip, FormatImage, FormatGzip:
		return &Error{Kind: KindUnsupported, Path: path, Format: r.Format}
	default:
		return nil
	}
}

// ProbeFile probes the file at path and applies its extension as a
// tie-break. Only the header and the container directory are read.
func ProbeFile(path string) (Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, &Error{Kind: KindRead, Path: path, Err: err}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Result{}, &Error{Kind: KindRead, Path: path, Err: err}
	}
	return Probe(f, st.Size()).WithExt(filepath.Ext(path)), nil
}

// ProbeBytes probes an in-memory document without an extension tie-break.
func ProbeBytes(data []byte) Result {
	return Probe(bytes.NewReader(data), int64(len(data)))
}

var (
	// hwp3Magic opens HWP 3.0 and older files. HWP 5.0 is a CFB file and
	// never starts with it.
	hwp3Magic = []byte("HWP Document File")
	// hwpmlRoot is the root element of an HWPML document.
	hwpmlRoot = []byte("<HWPML")
)

// hwp3EncryptedOffset is the 암호 word of an HWP 3.0 file: 30 bytes of
// signature plus offset 96 of the document info block. Non-zero means a
// password protects the body.
const hwp3EncryptedOffset = 30 + 96

// hwpFileHeaderSize is the fixed size of the HWP 5.0 FileHeader stream.
const hwpFileHeaderSize = 256

// hwpFlagPassword is bit 1 of the FileHeader properties word: the document
// body is encrypted with a password.
const hwpFlagPassword = 1 << 1

// probeCFB names the CFB document by the streams in its root storage.
func probeCFB(ra io.ReaderAt, size int64, r *Result) {
	doc, err := cfb.Open(ra, size)
	if err != nil {
		r.Reason = "cfb directory unreadable: " + err.Error()
		return
	}
	root := doc.Root
	has := func(name string) bool { return root.Find(name) != nil }
	switch {
	case has("FileHeader"):
		r.Format, r.Reason = FormatHWP, "cfb stream FileHeader"
		if b, err := root.Find("FileHeader").Bytes(); err == nil && len(b) >= 40 && len(b) <= hwpFileHeaderSize {
			if binary.LittleEndian.Uint32(b[36:40])&hwpFlagPassword != 0 {
				r.Encrypted = true
				r.Reason += " (password flag)"
			}
		}
	case has("EncryptionInfo") && has("EncryptedPackage"):
		r.Format, r.Encrypted, r.Reason = FormatOOXMLEncrypted, true, "cfb streams EncryptionInfo+EncryptedPackage"
	case has("WordDocument"):
		r.Format, r.Reason = FormatDOC, "cfb stream WordDocument"
	case has("PowerPoint Document"):
		r.Format, r.Reason = FormatPPT, "cfb stream PowerPoint Document"
		if pptEncrypted(root.Find("Current User")) {
			r.Encrypted = true
			r.Reason += " (encrypted CurrentUserAtom)"
		}
	case has("Workbook"):
		r.Format, r.Reason = FormatXLS, "cfb stream Workbook"
		if xlsEncrypted(root.Find("Workbook")) {
			r.Encrypted = true
			r.Reason += " (FILEPASS record)"
		}
	case has("Book"):
		r.Format, r.Reason = FormatXLS, "cfb stream Book (BIFF5)"
		if xlsEncrypted(root.Find("Book")) {
			r.Encrypted = true
			r.Reason += " (FILEPASS record)"
		}
	case has("__properties_version1.0"):
		r.Format, r.Reason = FormatMSG, "cfb stream __properties_version1.0"
	default:
		r.Reason = "cfb without a known document stream"
	}
}

// pptEncryptedToken is the CurrentUserAtom headerToken of a PowerPoint file
// encrypted with RC4 CryptoAPI ([MS-PPT] 2.3.2); plain files use 0xE391C05F.
const pptEncryptedToken = 0xF3D1C4DF

// pptEncrypted reports whether the "Current User" stream marks the
// presentation as encrypted. Only its first 16 bytes are read.
func pptEncrypted(cur *cfb.Entry) bool {
	if cur == nil {
		return false
	}
	s, err := cur.Open()
	if err != nil {
		return false
	}
	var b [16]byte
	if n, _ := s.ReadAt(b[:], 0); n < len(b) {
		return false
	}
	return binary.LittleEndian.Uint32(b[12:16]) == pptEncryptedToken
}

// xlsProbeLimit caps how much of the workbook stream the probe scans for a
// FILEPASS record, which follows the globals BOF within the first records.
const xlsProbeLimit = 8 << 10

const (
	biffEOF      = 0x000A
	biffFilePass = 0x002F
)

// xlsEncrypted reports whether the workbook globals carry a FILEPASS record
// before their EOF record. Only the first xlsProbeLimit bytes are read.
func xlsEncrypted(book *cfb.Entry) bool {
	if book == nil {
		return false
	}
	s, err := book.Open()
	if err != nil {
		return false
	}
	buf := make([]byte, min(s.Size(), xlsProbeLimit))
	n, _ := s.ReadAt(buf, 0)
	buf = buf[:n]
	for off := 0; off+4 <= len(buf); {
		typ := binary.LittleEndian.Uint16(buf[off:])
		length := int(binary.LittleEndian.Uint16(buf[off+2:]))
		switch typ {
		case biffFilePass:
			return true
		case biffEOF:
			return false
		}
		off += 4 + length
	}
	return false
}

// zipProbeLimit caps how much of one ZIP entry the probe reads.
const zipProbeLimit = 64 << 10

// zipMainTypes maps the main-part content types in [Content_Types].xml to
// formats. Only main parts are listed: an embedded workbook inside a DOCX is
// declared with a plain spreadsheetml type, never a ".main+xml" one.
var zipMainTypes = [...]struct {
	contentType string
	format      Format
}{
	{"wordprocessingml.document.main+xml", FormatDOCX},
	{"wordprocessingml.template.main+xml", FormatDOCX},
	{"ms-word.document.macroEnabled.main+xml", FormatDOCX},
	{"ms-word.template.macroEnabledTemplate.main+xml", FormatDOCX},
	{"spreadsheetml.sheet.main+xml", FormatXLSX},
	{"spreadsheetml.template.main+xml", FormatXLSX},
	{"ms-excel.sheet.macroEnabled.main+xml", FormatXLSX},
	{"ms-excel.template.macroEnabled.main+xml", FormatXLSX},
	{"presentationml.presentation.main+xml", FormatPPTX},
	{"presentationml.slideshow.main+xml", FormatPPTX},
	{"presentationml.template.main+xml", FormatPPTX},
	{"ms-powerpoint.presentation.macroEnabled.main+xml", FormatPPTX},
	{"ms-powerpoint.slideshow.macroEnabled.main+xml", FormatPPTX},
}

// zipMimeTypes maps the ODF/OWPML "mimetype" entry to formats.
var zipMimeTypes = [...]struct {
	mime   string
	format Format
}{
	{"application/vnd.oasis.opendocument.text", FormatODT},
	{"application/vnd.oasis.opendocument.spreadsheet", FormatODS},
	{"application/vnd.oasis.opendocument.presentation", FormatODP},
	{"application/hwp+zip", FormatHWPX},
	{"application/haansofthwpx", FormatHWPX},
}

// zipMainParts names a format by a well-known main part, for packages whose
// [Content_Types].xml is missing or unusual.
var zipMainParts = [...]struct {
	name   string
	format Format
}{
	{"Contents/content.hpf", FormatHWPX},
	{"Contents/section0.xml", FormatHWPX},
	{"word/document.xml", FormatDOCX},
	{"xl/workbook.xml", FormatXLSX},
	{"ppt/presentation.xml", FormatPPTX},
}

// probeZip names the ZIP document by its mimetype entry, its main content
// type, or a well-known main part, in that order.
func probeZip(ra io.ReaderAt, size int64, r *Result) {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		r.Reason = "zip directory unreadable: " + err.Error()
		return
	}
	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		byName[f.Name] = f
		if f.Flags&0x1 != 0 {
			r.Encrypted = true
		}
	}
	if f, ok := byName["mimetype"]; ok {
		if b, err := readZipEntry(f); err == nil {
			mime := strings.TrimSpace(string(b))
			for _, m := range zipMimeTypes {
				if mime == m.mime {
					r.Format, r.Reason = m.format, "zip mimetype "+mime
					return
				}
			}
		}
	}
	if f, ok := byName["[Content_Types].xml"]; ok {
		if b, err := readZipEntry(f); err == nil {
			for _, m := range zipMainTypes {
				if bytes.Contains(b, []byte(m.contentType)) {
					r.Format, r.Reason = m.format, "zip main part "+m.contentType
					return
				}
			}
		}
	}
	for _, p := range zipMainParts {
		if _, ok := byName[p.name]; ok {
			r.Format, r.Reason = p.format, "zip part "+p.name
			return
		}
	}
	r.Format, r.Reason = FormatZip, "zip without a known document part"
}

// readZipEntry reads at most zipProbeLimit bytes of f.
func readZipEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, zipProbeLimit))
}

// looksLikeText reports whether head reads as text: no NUL byte and almost
// no C0 control characters other than tab, CR, LF and form feed. Bytes at or
// above 0x80 count as text so UTF-8 and EUC-KR both pass.
func looksLikeText(head []byte) bool {
	if len(head) == 0 {
		return false
	}
	ctrl := 0
	for _, b := range head {
		switch {
		case b == 0:
			return false
		case b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f' && b != 0x1b:
			ctrl++
		}
	}
	return ctrl*20 <= len(head)
}

// emlStrongHeaders are RFC 5322 / MIME transport and message headers that
// rarely appear in ordinary plain-text documents.
var emlStrongHeaders = map[string]bool{
	"return-path":                true,
	"delivered-to":               true,
	"received":                   true,
	"x-received":                 true,
	"dkim-signature":             true,
	"arc-seal":                   true,
	"arc-message-signature":      true,
	"arc-authentication-results": true,
	"authentication-results":     true,
	"received-spf":               true,
	"message-id":                 true,
	"mime-version":               true,
	"in-reply-to":                true,
	"references":                 true,
	"x-mailer":                   true,
	"thread-topic":               true,
	"thread-index":               true,
	"x-ms-has-attach":            true,
	"content-transfer-encoding":  true,
}

// emlCoreHeaders are common email headers that identify a message when two or
// more recognized mail headers open the file.
var emlCoreHeaders = map[string]bool{
	"from":         true,
	"to":           true,
	"cc":           true,
	"bcc":          true,
	"reply-to":     true,
	"sender":       true,
	"date":         true,
	"subject":      true,
	"content-type": true,
}

// looksLikeEML reports whether head begins with an RFC 5322 header block
// carrying enough recognized email headers to distinguish it from ordinary
// plain text, Markdown, or YAML frontmatter.
func looksLikeEML(head []byte) bool {
	body, _ := stripBOM(head)
	if !looksLikeText(body) {
		return false
	}
	truncated := len(head) >= headerBufferSize
	seen := make(map[string]bool)
	strong := 0
	core := 0
	headers := 0

	for off := 0; off < len(body); {
		end := bytes.IndexByte(body[off:], '\n')
		hasNL := end >= 0
		var line []byte
		if hasNL {
			line = body[off : off+end]
			off += end + 1
		} else {
			line = body[off:]
			off = len(body)
		}
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(line) == 0 {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if headers == 0 {
				return false
			}
			continue
		}
		colon := bytes.IndexByte(line, ':')
		if colon < 1 || colon > 64 {
			if !hasNL && truncated && headers > 0 {
				break
			}
			return false
		}
		nameBytes := line[:colon]
		for _, c := range nameBytes {
			if c < 0x21 || c > 0x7E || c == ':' {
				return false
			}
		}
		if colon+1 < len(line) {
			next := line[colon+1]
			if next != ' ' && next != '\t' {
				return false
			}
		}
		headers++
		name := strings.ToLower(string(nameBytes))
		if !seen[name] {
			seen[name] = true
			if emlStrongHeaders[name] {
				strong++
			} else if emlCoreHeaders[name] {
				core++
			}
		}
	}
	return strong+core >= 2 || (strong >= 1 && truncated)
}
