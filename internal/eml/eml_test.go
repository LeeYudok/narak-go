package eml

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePlainUTF8(t *testing.T) {
	raw := "\xEF\xBB\xBFFrom: sender@example.com\r\n" +
		"To: reader@example.org\r\n" +
		"To: copy@example.org\r\n" +
		"Cc: manager@example.com\r\n" +
		"Date: Mon, 02 Jan 2027 09:00:00 +0900\r\n" +
		"Message-ID: <msg-1@example.com>\r\n" +
		"Subject: Weekly\r\n" +
		" Status Report\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Hello team.\r\n\r\n\r\nSecond paragraph.\r\n"

	msg, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if msg.From != "sender@example.com" || msg.To != "reader@example.org, copy@example.org" {
		t.Fatalf("unexpected addresses: from=%q to=%q", msg.From, msg.To)
	}
	if msg.Cc != "manager@example.com" || msg.MessageID != "<msg-1@example.com>" {
		t.Fatalf("unexpected cc/id: cc=%q id=%q", msg.Cc, msg.MessageID)
	}
	if msg.Subject != "Weekly Status Report" {
		t.Fatalf("Subject = %q, want %q", msg.Subject, "Weekly Status Report")
	}
	md := msg.Markdown()
	for _, want := range []string{"# Weekly Status Report", "- **From**: sender@example.com", "- **Cc**: manager@example.com", "---", "Hello team.\n\nSecond paragraph."} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown missing %q:\n%s", want, md)
		}
	}
	doc, err := Decode([]byte(raw))
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if doc.Title != "Weekly Status Report" {
		t.Fatalf("unexpected doc title: %q", doc.Title)
	}
	if len(doc.Sections) == 0 || len(doc.Sections[0].Blocks) < 6 {
		t.Fatalf("expected structured IR blocks, got %+v", doc.Sections)
	}
}

func TestDecodeRFC2047AndCharsets(t *testing.T) {
	// "한글" in EUC-KR is: C7 D1 B1 DB
	euckrBytes := []byte{0xC7, 0xD1, 0xB1, 0xDB}
	euckrB64 := base64.StdEncoding.EncodeToString(euckrBytes)

	// Split UTF-8 bytes for "가나다" across two adjacent encoded words.
	// 가=EA B0 80, 나=EB 82 98, 다=EB 8B A4
	splitWord := "=?UTF-8?Q?=EA=B0?= =?UTF-8?Q?=80=EB=82=98=EB=8B=A4?="

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "Hello World", "Hello World"},
		{"utf8 base64", "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte("주간 보고")) + "?=", "주간 보고"},
		{"utf8 q underscore", "=?UTF-8?Q?Hello_World?=", "Hello World"},
		{"euckr base64", "=?EUC-KR?B?" + euckrB64 + "?=", "한글"},
		{"euckr q with lang", "=?EUC-KR*ko?Q?=C7=D1=B1=DB?=", "한글"},
		{"split multibyte adjacent", splitWord, "가나다"},
		{"invalid encoded word preserved", "prefix =?UTF-8?X?bad?= =?broken suffix", "prefix =?UTF-8?X?bad?= =?broken suffix"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := decodeRFC2047(c.in); got != c.want {
				t.Errorf("decodeRFC2047(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestDecodeBase64AndQP(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte("narak email test"))
	// Insert whitespace and strip padding to test tolerance.
	unpadded := strings.TrimRight(b64[:6]+"\r\n"+b64[6:], "=")
	got, ok := decodeBase64([]byte(unpadded))
	if !ok || string(got) != "narak email test" {
		t.Fatalf("decodeBase64 unpadded = %q (ok=%v)", string(got), ok)
	}
	gotBad, okBad := decodeBase64([]byte("YWJj$ZGVm"))
	if okBad || string(gotBad) != "abcdef" {
		t.Fatalf("decodeBase64 invalid = %q (ok=%v), want abcdef (ok=false)", string(gotBad), okBad)
	}
	if _, okShort := decodeBase64([]byte("A")); okShort {
		t.Fatalf("expected ok=false for trailing single base64 char")
	}

	qp := "Line=\r\none and =\n=EC=95=88=EB=85=95 =ZZ end"
	gotQP := string(decodeQuotedPrintable([]byte(qp), false))
	wantQP := "Lineone and 안녕 =ZZ end"
	if gotQP != wantQP {
		t.Fatalf("decodeQuotedPrintable = %q, want %q", gotQP, wantQP)
	}
}

func TestParseMediaTypeRFC2231(t *testing.T) {
	mt, params := parseMediaType(`attachment; filename*=UTF-8''%EB%B3%B4%EA%B3%A0%EC%84%9C.txt; name*0*="utf-8'ko'"; name*1*="%ED%85%8C%EC%8A%A4%ED%8A%B8.txt"; note="a; \"b\""`)
	if mt != "attachment" {
		t.Fatalf("mediaType = %q, want attachment", mt)
	}
	if params["filename"] != "보고서.txt" {
		t.Errorf("filename = %q, want 보고서.txt", params["filename"])
	}
	if params["name"] != "테스트.txt" {
		t.Errorf("name = %q, want 테스트.txt", params["name"])
	}
	if params["note"] != `a; "b"` {
		t.Errorf("note = %q, want %q", params["note"], `a; "b"`)
	}
}

func TestMultipartAlternativeAndHTMLPreference(t *testing.T) {
	raw := "From: sender@example.com\r\n" +
		"Subject: Quarterly Summary\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/alternative; boundary=\"alt-bound\"\r\n" +
		"\r\n" +
		"preamble\r\n" +
		"--alt-bound\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Fallback plain summary.\r\n" +
		"--alt-bound\r\n" +
		"Content-Type: text/html; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n" +
		"\r\n" +
		"<h2>Summary</h2><table><tr><th>Item</th><th>Value</th></tr><tr><td>A</td><td>100</td></tr></table>\r\n" +
		"--alt-bound--\r\n" +
		"epilogue\r\n"

	md, warnings, err := ToMarkdown([]byte(raw))
	if err != nil {
		t.Fatalf("ToMarkdown failed: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	for _, want := range []string{"## Summary", "|Item|Value|", "|A|100|"} {
		if !strings.Contains(md, want) {
			t.Errorf("expected HTML table markdown %q in:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Fallback plain summary.") {
		t.Errorf("should prefer rich HTML over plain alternative:\n%s", md)
	}

	doc, err := Decode([]byte(raw))
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	hasTable := false
	for _, blk := range doc.Sections[0].Blocks {
		if blk.Table != nil {
			hasTable = true
		}
	}
	if !hasTable {
		t.Fatalf("expected Table block in IR from HTML email body")
	}
}

func TestMultipartMixedWithAttachmentsAndInlineImage(t *testing.T) {
	// Minimal 1x1 PNG header bytes (valid PNG signature for IR image block).
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)
	txtB64 := base64.StdEncoding.EncodeToString([]byte("memo data"))

	raw := "From: sender@example.com\r\n" +
		"To: team@example.org\r\n" +
		"Subject: With Attachments\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"mix\"\r\n" +
		"\r\n" +
		"--mix\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"See attached files.\r\n" +
		"--mix\r\n" +
		"Content-Type: image/png; name=\"logo.png\"\r\n" +
		"Content-Disposition: inline; filename=\"logo.png\"\r\n" +
		"Content-ID: <logo1>\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		pngB64 + "\r\n" +
		"--mix\r\n" +
		"Content-Type: application/octet-stream\r\n" +
		"Content-Disposition: attachment; filename*=UTF-8''%EB%A9%94%EB%AA%A8.txt\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		txtB64 + "\r\n" +
		"--mix--\r\n"

	msg, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(msg.Attachments) != 2 {
		t.Fatalf("Attachments len = %d, want 2", len(msg.Attachments))
	}
	if !msg.Attachments[0].Inline || msg.Attachments[0].ContentID != "logo1" || !bytes.Equal(msg.Attachments[0].Data, pngBytes) {
		t.Fatalf("unexpected inline image: %+v", msg.Attachments[0])
	}
	if msg.Attachments[1].Filename != "메모.txt" || msg.Attachments[1].Size != len("memo data") {
		t.Fatalf("unexpected attachment: %+v", msg.Attachments[1])
	}

	doc, err := msg.ToDocument()
	if err != nil {
		t.Fatalf("ToDocument failed: %v", err)
	}
	hasImage := false
	for _, blk := range doc.Sections[0].Blocks {
		if blk.Image != nil && blk.Image.Format == "png" && blk.Image.ID == "logo.png" {
			hasImage = true
		}
	}
	if !hasImage {
		t.Fatalf("expected inline PNG image block in IR")
	}

	md := msg.Markdown()
	if !strings.Contains(md, "## Attachments") || !strings.Contains(md, "메모.txt") {
		t.Errorf("Markdown missing attachment list:\n%s", md)
	}
}

func TestNestedMessageRFC822AndConvertFile(t *testing.T) {
	inner := "From: alice@example.com\r\nSubject: Original\r\n\r\nInner body.\r\n"
	raw := "From: bob@example.org\r\n" +
		"Subject: Fwd: Original\r\n" +
		"Content-Type: multipart/mixed; boundary=\"fwd\"\r\n" +
		"\r\n" +
		"--fwd\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Forwarding below.\r\n" +
		"--fwd\r\n" +
		"Content-Type: message/rfc822\r\n\r\n" +
		inner + "\r\n" +
		"--fwd--\r\n"

	dir := t.TempDir()
	src := filepath.Join(dir, "fwd.eml")
	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	warnings, err := ConvertFile(src, outDir)
	if err != nil {
		t.Fatalf("ConvertFile failed: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	got, err := os.ReadFile(filepath.Join(outDir, "fwd.eml.md"))
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	for _, want := range []string{"# Fwd: Original", "Forwarding below.", "## Forwarded Message", "Inner body."} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in:\n%s", want, string(got))
		}
	}
	doc, err := Decode([]byte(raw))
	if err != nil {
		t.Fatalf("Decode nested failed: %v", err)
	}
	if len(doc.Sections) == 0 || len(doc.Sections[0].Blocks) < 5 {
		t.Fatalf("expected nested forwarded blocks in IR")
	}
}

func TestEdgeCasesErrorsAndWarnings(t *testing.T) {
	if _, err := Parse([]byte("   \r\n ")); !errors.Is(err, &Error{Kind: KindEmpty}) {
		t.Fatalf("empty Parse err = %v, want KindEmpty", err)
	}
	if _, err := OpenFile(filepath.Join(t.TempDir(), "missing.eml")); !errors.Is(err, &Error{Kind: KindRead}) {
		t.Fatalf("missing OpenFile err = %v, want KindRead", err)
	}
	if got := (&Message{}).Markdown(); got != "" {
		t.Fatalf("empty Markdown = %q, want empty", got)
	}
	if _, err := (&Message{}).ToDocument(); !errors.Is(err, &Error{Kind: KindEmpty}) {
		t.Fatalf("empty ToDocument err = %v, want KindEmpty", err)
	}

	// Missing MIME boundary and unknown transfer encoding produce warnings.
	badMIME := "From: a@example.com\r\nContent-Type: multipart/mixed; boundary=\"missing\"\r\n\r\nno boundary here\r\n"
	msg, err := Parse([]byte(badMIME))
	if err != nil {
		t.Fatalf("Parse badMIME err: %v", err)
	}
	if len(msg.Warnings) == 0 {
		t.Fatalf("expected warning for missing MIME boundary")
	}

	badCTE := "From: a@example.com\r\nContent-Transfer-Encoding: x-unknown\r\n\r\nbody\r\n"
	msgCTE, err := Parse([]byte(badCTE))
	if err != nil {
		t.Fatalf("Parse badCTE err: %v", err)
	}
	if len(msgCTE.Warnings) == 0 {
		t.Fatalf("expected warning for unknown transfer encoding")
	}

	badB64 := "From: a@example.com\r\nContent-Transfer-Encoding: base64\r\n\r\nYWJj$ZGVm\r\n"
	msgB64, err := Parse([]byte(badB64))
	if err != nil {
		t.Fatalf("Parse badB64 err: %v", err)
	}
	if len(msgB64.Warnings) == 0 {
		t.Fatalf("expected warning for invalid base64")
	}

	// Deep nesting stops at maxMIMEDepth with a warning.
	var deep strings.Builder
	deep.WriteString("From: a@example.com\r\n")
	for i := 0; i <= maxMIMEDepth+1; i++ {
		b := fmt.Sprintf("b%d", i)
		fmt.Fprintf(&deep, "Content-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n--%s\r\n", b, b)
	}
	deep.WriteString("Content-Type: text/plain\r\n\r\ntoo deep\r\n")
	msgDeep, err := Parse([]byte(deep.String()))
	if err != nil {
		t.Fatalf("Parse deep err: %v", err)
	}
	foundDepth := false
	for _, w := range msgDeep.Warnings {
		if strings.Contains(w, "max MIME depth") {
			foundDepth = true
		}
	}
	if !foundDepth {
		t.Fatalf("expected max MIME depth warning, got %v", msgDeep.Warnings)
	}

	if got := formatBytes(500); got != "500 B" {
		t.Errorf("formatBytes(500) = %q", got)
	}
	if got := formatBytes(2048); got != "2.0 KB" {
		t.Errorf("formatBytes(2048) = %q", got)
	}
	if got := formatBytes(2 << 20); got != "2.0 MB" {
		t.Errorf("formatBytes(2MB) = %q", got)
	}
	if KindInvalidHeader.String() == "" || KindInvalidMIME.String() == "" || KindLimitExceeded.String() == "" {
		t.Errorf("ErrorKind strings should not be empty")
	}
}
