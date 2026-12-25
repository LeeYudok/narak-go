package odp

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildODPZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.odp")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParse_And_WriteMarkdown(t *testing.T) {
	const contentXML = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0">
  <office:body>
    <office:presentation>
      <draw:page draw:name="Intro">
        <draw:frame><draw:text-box><text:p>Hello ODP</text:p></draw:text-box></draw:frame>
        <table:table>
          <table:table-row>
            <table:table-cell><text:p>Col1|A</text:p></table:table-cell>
            <table:table-cell><text:p>Col2</text:p></table:table-cell>
          </table:table-row>
          <table:table-row>
            <table:table-cell><text:p>V1</text:p></table:table-cell>
            <table:table-cell><text:p>V2</text:p></table:table-cell>
          </table:table-row>
        </table:table>
      </draw:page>
      <draw:page draw:name="Second">
        <draw:frame><draw:text-box><text:p>Slide two body</text:p></draw:text-box></draw:frame>
      </draw:page>
    </office:presentation>
  </office:body>
</office:document-content>`

	doc, err := Parse(strings.NewReader(contentXML))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(doc.Slides) != 2 {
		t.Fatalf("slides = %d, want 2", len(doc.Slides))
	}

	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, doc); err != nil {
		t.Fatalf("WriteMarkdown failed: %v", err)
	}
	md := buf.String()
	for _, want := range []string{
		"<!-- Slide 1 -->",
		"# Intro",
		"Hello ODP",
		"|Col1\\|A|Col2|",
		"|---|---|",
		"|V1|V2|",
		"<!-- Slide 2 -->",
		"# Second",
		"Slide two body",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestParse_Errors(t *testing.T) {
	if _, err := Parse(strings.NewReader("")); err == nil {
		t.Error("expected error for empty content.xml")
	}
	if _, err := Parse(strings.NewReader("<broken")); err == nil {
		t.Error("expected error for malformed XML")
	}
}

func TestConvertFile_And_Errors(t *testing.T) {
	const xmlBody = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:presentation>
    <draw:page draw:name="S1"><draw:frame><draw:text-box><text:p>Body</text:p></draw:text-box></draw:frame></draw:page>
  </office:presentation></office:body>
</office:document-content>`

	src := buildODPZip(t, map[string]string{"content.xml": xmlBody})
	outDir := t.TempDir()
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile failed: %v", err)
	}
	outBytes, err := os.ReadFile(filepath.Join(outDir, "sample.odp.md"))
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !strings.Contains(string(outBytes), "Body") {
		t.Errorf("unexpected output: %s", outBytes)
	}

	noContent := buildODPZip(t, map[string]string{"meta.xml": "<meta/>"})
	if _, err := OpenFile(noContent); err == nil {
		t.Error("expected error when content.xml is missing")
	}

	corrupt := filepath.Join(t.TempDir(), "bad.odp")
	if err := os.WriteFile(corrupt, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(corrupt, outDir); err == nil {
		t.Error("expected error for corrupt zip")
	}
}

func TestConvertFileRichODP(t *testing.T) {
	const xmlBody = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">
  <office:body><office:presentation>
    <draw:page draw:name="발표1">
      <draw:frame><draw:text-box>
        <text:list>
          <text:list-item><text:p><text:a xlink:href="https://example.com/odp">참고링크</text:a></text:p>
            <text:list><text:list-item><text:p>세부 항목</text:p></text:list-item></text:list>
          </text:list-item>
        </text:list>
      </draw:text-box></draw:frame>
      <table:table>
        <table:table-row>
          <table:table-cell table:number-columns-spanned="2"><text:p>통합</text:p></table:table-cell>
          <table:covered-table-cell/>
        </table:table-row>
        <table:table-row>
          <table:table-cell><text:p>A</text:p></table:table-cell>
          <table:table-cell><text:p>B</text:p></table:table-cell>
        </table:table-row>
      </table:table>
      <draw:frame draw:name="img1"><draw:image xlink:href="Pictures/s1.png"/><svg:title>슬라이드 그림</svg:title></draw:frame>
      <presentation:notes>
        <draw:frame presentation:class="page"/>
        <draw:frame presentation:class="notes"><draw:text-box><text:p>발표자 메모 내용</text:p></draw:text-box></draw:frame>
      </presentation:notes>
    </draw:page>
  </office:presentation></office:body>
</office:document-content>`

	src := buildODPZip(t, map[string]string{
		"content.xml":     xmlBody,
		"Pictures/s1.png": "\x89PNG\r\n\x1a\nfake",
	})
	outDir := t.TempDir()
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "sample.odp.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{
		"# 발표1",
		"- [참고링크](https://example.com/odp)",
		"  - 세부 항목",
		"|통합|통합|",
		"|A|B|",
		"![슬라이드 그림](sample.odp_assets/image1.png)",
		"### Notes\n발표자 메모 내용",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "sample.odp_assets", "image1.png")); err != nil {
		t.Errorf("extracted media missing: %v", err)
	}
}
