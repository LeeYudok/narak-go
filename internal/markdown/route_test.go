package markdown_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/docx"
	"narak/internal/hwp"
	"narak/internal/hwp3"
	"narak/internal/hwpx"
	"narak/internal/markdown"
	"narak/internal/odf"
	"narak/internal/pdf"
	"narak/internal/xlsx"
)

// routeBody is the paragraph every fixture carries; the converted Markdown
// must contain it.
const routeBody = "content probe routing check"

// encoder is the Encode half of a docir.Codec.
type encoder interface {
	Encode(doc *docir.Document) ([]byte, error)
}

// TestConvertFile_RenamedFiles writes real documents under the wrong
// extension and checks that ConvertFile picks the parser by content. Before
// content routing these either failed in the wrong parser or, for the HWPX
// saved as .docx, "succeeded" with an empty Markdown file.
func TestConvertFile_RenamedFiles(t *testing.T) {
	doc := docir.FromMarkdown("# Probe\n\n" + routeBody + "\n")
	sheet := docir.FromMarkdown("| col |\n| --- |\n| " + routeBody + " |\n")
	cases := []struct {
		name  string
		codec encoder
		doc   *docir.Document
		file  string
		want  detect.Format
	}{
		{"hwp saved as xls", hwp.Codec{}, doc, "a.xls", detect.FormatHWP},
		{"hwpx saved as docx", hwpx.Codec{}, doc, "b.docx", detect.FormatHWPX},
		{"docx saved as pdf", docx.Codec{}, doc, "c.pdf", detect.FormatDOCX},
		{"pdf saved as hwp", pdf.Codec{}, doc, "d.hwp", detect.FormatPDF},
		{"odt saved as doc", odf.Codec{}, doc, "e.doc", detect.FormatODT},
		{"xlsx saved as xls", xlsx.Codec{}, sheet, "f.xls", detect.FormatXLSX},
		{"hwpx under its own name", hwpx.Codec{}, doc, "g.hwpx", detect.FormatHWPX},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := c.codec.Encode(c.doc)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			dir := t.TempDir()
			src := filepath.Join(dir, c.file)
			if err := os.WriteFile(src, b, 0o600); err != nil {
				t.Fatal(err)
			}
			r, err := markdown.Probe(src)
			if err != nil {
				t.Fatalf("Probe: %v", err)
			}
			if r.Format != c.want {
				t.Fatalf("Probe format = %v, want %v (%s)", r.Format, c.want, r.Reason)
			}
			if wantMismatch := !c.want.MatchesExt(filepath.Ext(c.file)); r.ExtMismatch != wantMismatch {
				t.Errorf("ExtMismatch = %v, want %v", r.ExtMismatch, wantMismatch)
			}
			if err := markdown.ConvertFile(src, dir); err != nil {
				t.Fatalf("ConvertFile: %v", err)
			}
			out, err := os.ReadFile(filepath.Join(dir, c.file+".md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), routeBody) {
				t.Errorf("output lacks the body text:\n%s", out)
			}
		})
	}
}

// TestConvertToMarkdown_HWPBody checks that the string API keeps the body
// paragraphs of an HWP document, not only its tables.
func TestConvertToMarkdown_HWPBody(t *testing.T) {
	b, err := hwp.Codec{}.Encode(docir.FromMarkdown(routeBody + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "body.hwp")
	if err := os.WriteFile(src, b, 0o600); err != nil {
		t.Fatal(err)
	}
	md, err := markdown.ConvertToMarkdown(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, routeBody) {
		t.Errorf("HWP body paragraph missing: %q", md)
	}
}

func TestPAE_HWP_Markdown_Headings_Spec(t *testing.T) {
	doc := docir.FromMarkdown("정보시스템 관리대장\n\n|구분|값|\n|---|---|\n|항목|내용|")
	second := docir.FromMarkdown("두 번째 섹션")
	doc.Sections = append(doc.Sections, second.Sections...)
	b, err := hwp.Codec{}.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "register.hwp")
	if err := os.WriteFile(src, b, 0o600); err != nil {
		t.Fatal(err)
	}

	const want = "정보시스템 관리대장\n\n|구분|값|\n|---|---|\n|항목|내용|\n\n두 번째 섹션"
	md, err := markdown.ConvertToMarkdown(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if md != want {
		t.Errorf("ConvertToMarkdown = %q, want %q", md, want)
	}

	if err := markdown.ConvertFile(src, dir); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(docir.MarkdownOutPath(src, dir))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != want+"\n\n" {
		t.Errorf("ConvertFile output = %q, want %q", got, want+"\n\n")
	}
}

// TestConvertFile_Refused checks the documents ConvertFile must refuse, and
// that the refusal names the reason.
func TestConvertFile_Refused(t *testing.T) {
	cases := []struct {
		name string
		file string
		data []byte
		want error
	}{
		{"drm wrapper", "a.hwp", []byte("<!-- FasooSecureContainer --> rest"), &detect.Error{Kind: detect.KindProtected}},
		{"hwp 3.0 truncated", "b.hwp", append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 64)...), &hwp3.Error{Kind: hwp3.KindCorrupt}},
		{"hwp 3.0 password", "e.hwp", hwp3Password(), &detect.Error{Kind: detect.KindProtected}},
		{"binary", "c.xyz", []byte{0, 1, 2, 3}, &detect.Error{Kind: detect.KindUnsupported}},
		{"blank text", "d.txt", []byte("  \n\n \t\n"), markdown.ErrEmptyOutput},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, c.file)
			if err := os.WriteFile(src, c.data, 0o600); err != nil {
				t.Fatal(err)
			}
			err := markdown.ConvertFile(src, dir)
			if !errors.Is(err, c.want) {
				t.Fatalf("ConvertFile error = %v, want %v", err, c.want)
			}
			if _, serr := os.Stat(filepath.Join(dir, c.file+".md")); !errors.Is(serr, os.ErrNotExist) {
				t.Errorf("a refused conversion must leave no .md (stat: %v)", serr)
			}
		})
	}
}

// TestConvertFile_HWP3 checks that an HWP 3.0 document converts to Markdown
// through the HWP 3.0 reader (#16).
func TestConvertFile_HWP3(t *testing.T) {
	src := filepath.Join("..", "hwp3", "testdata", "hwp3-empty-cell.hwp")
	out := t.TempDir()
	if err := markdown.ConvertFile(src, out); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	md, err := os.ReadFile(docir.MarkdownOutPath(src, out))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[별표 1]", "|---|", "입   장   권(영수증)", "유/의/사/항"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(string(md), "## section0#table1") {
		t.Errorf("Markdown contains an internal table heading:\n%s", md)
	}
}

// hwp3Password returns an HWP 3.0 header whose 암호 word is set.
func hwp3Password() []byte {
	b := append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 160)...)
	b[126], b[127] = 0x1c, 0xfc
	return b
}
