package docx

import (
	"archive/zip"
	"os"
	"strings"
	"testing"
)

// writeTestDocx builds a minimal .docx archive in a temp dir and returns its
// path. docXML is written as word/document.xml and coreXML as
// docProps/core.xml; both may be empty to omit the file.
func writeTestDocx(t *testing.T, docXML, coreXML string) string {
	t.Helper()
	dir := t.TempDir()
	path := dir + `\test.docx`
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create docx: %v", err)
	}
	zw := zip.NewWriter(f)
	if coreXML != `` {
		w, err := zw.Create(`docProps/core.xml`)
		if err != nil {
			t.Fatalf("create core entry: %v", err)
		}
		_, _ = w.Write([]byte(coreXML))
	}
	if docXML != `` {
		w, err := zw.Create(`word/document.xml`)
		if err != nil {
			t.Fatalf("create document entry: %v", err)
		}
		_, _ = w.Write([]byte(docXML))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return path
}

const ns = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

func TestParseAndRender(t *testing.T) {
	docXML := `<?xml version="1.0"?><w:document` + ns + `><w:body>` +
		`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>제목</w:t></w:r></w:p>` +
		`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>굵게</w:t></w:r><w:r><w:t> 일반</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>항목</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>구분</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>값</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p><w:r><w:t>a|b</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`</w:body></w:document>`
	coreXML := `<?xml version="1.0"?><cp:coreProperties xmlns:dc="http://purl.org/dc/elements/1.1/"` +
		` xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties">` +
		`<dc:title>문서제목</dc:title></cp:coreProperties>`

	path := writeTestDocx(t, docXML, coreXML)
	doc, err := ParseFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if doc.Title != `문서제목` {
		t.Errorf("title = %q, want 문서제목", doc.Title)
	}
	if len(doc.Blocks) != 4 {
		t.Fatalf("block count = %d, want 4", len(doc.Blocks))
	}

	var sb strings.Builder
	if err := WriteMarkdown(&sb, doc); err != nil {
		t.Fatalf("write: %v", err)
	}
	md := sb.String()
	for _, want := range []string{
		`# 문서제목`,
		`# 제목`,
		`**굵게** 일반`,
		`  - 항목`,
		`|구분|값|`,
		`|a\|b|1|`,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q in:\n%s", want, md)
		}
	}
}

func TestHeadingLevel(t *testing.T) {
	cases := []struct {
		style string
		want  int
	}{
		{`Heading1`, 1}, {`Heading 2`, 2}, {`Heading3`, 3}, {`Title`, 1}, {`Subtitle`, 2},
		{`BodyText`, 0}, {`Heading0`, 0}, {`Heading9`, 6}, {``, 0},
	}
	for _, c := range cases {
		if got := headingLevel(c.style); got != c.want {
			t.Errorf("headingLevel(%q) = %d, want %d", c.style, got, c.want)
		}
	}
}

func writeCustomDocx(t *testing.T, parts map[string][]byte) string {
	t.Helper()
	path := t.TempDir() + "/rich.docx"
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create docx: %v", err)
	}
	zw := zip.NewWriter(f)
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return path
}

func TestRichDocxFeatures(t *testing.T) {
	const rNS = ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	docXML := `<?xml version="1.0"?><w:document` + ns + rNS + `><w:body>` +
		`<w:p><w:pPr><w:pStyle w:val="CustomH2"/></w:pPr><w:r><w:t>개요 제목</w:t></w:r></w:p>` +
		`<w:p><w:r><w:rPr><w:b w:val="0"/><w:strike/></w:rPr><w:t>취소선</w:t></w:r>` +
		`<w:del><w:r><w:delText>삭제된글</w:delText></w:r></w:del>` +
		`<w:ins><w:r><w:t> 추가글</w:t></w:r></w:ins>` +
		`<w:r><w:footnoteReference w:id="1"/></w:r></w:p>` +
		`<w:p><w:hyperlink r:id="rIdLink"><w:r><w:t>공식 </w:t></w:r><w:r><w:t>사이트</w:t></w:r></w:hyperlink></w:p>` +
		`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>번호항목</w:t></w:r></w:p>` +
		`<w:p><mc:AlternateContent><mc:Choice><w:drawing><wp:docPr descr="아키텍처"/><a:blip r:embed="rIdImg"/><w:txbxContent><w:p><w:r><w:t>글상자내용</w:t></w:r></w:p></w:txbxContent></w:drawing></mc:Choice><mc:Fallback><w:p><w:r><w:t>중복폴백</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent></w:p>` +
		`<w:tbl>` +
		`<w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/><w:vMerge w:val="restart"/></w:tcPr><w:p><w:r><w:t>병합</w:t></w:r><w:r><w:t>셀</w:t></w:r></w:p><w:p><w:r><w:t>둘째줄</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>비고</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/><w:vMerge w:val="continue"/></w:tcPr><w:p/></w:tc><w:tc><w:tbl><w:tr><w:tc><w:p><w:r><w:t>중첩표</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:tc></w:tr>` +
		`</w:tbl>` +
		`</w:body></w:document>`

	relsXML := `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rIdLink" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>` +
		`<Relationship Id="rIdImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>` +
		`</Relationships>`
	stylesXML := `<?xml version="1.0"?><w:styles` + ns + `>` +
		`<w:style w:type="paragraph" w:styleId="CustomH2"><w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>` +
		`</w:styles>`
	numberingXML := `<?xml version="1.0"?><w:numbering` + ns + `>` +
		`<w:abstractNum w:abstractNumId="10"><w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum>` +
		`<w:num w:numId="2"><w:abstractNumId w:val="10"/></w:num>` +
		`</w:numbering>`
	footnotesXML := `<?xml version="1.0"?><w:footnotes` + ns + `>` +
		`<w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:t>---</w:t></w:r></w:p></w:footnote>` +
		`<w:footnote w:id="1"><w:p><w:r><w:t>각주 설명</w:t></w:r></w:p></w:footnote>` +
		`</w:footnotes>`
	commentsXML := `<?xml version="1.0"?><w:comments` + ns + `>` +
		`<w:comment w:id="1" w:author="검토자"><w:p><w:r><w:t>확인 완료</w:t></w:r></w:p></w:comment>` +
		`</w:comments>`
	headerXML := `<?xml version="1.0"?><w:hdr` + ns + `><w:p><w:r><w:t>문서 머리말</w:t></w:r></w:p></w:hdr>`
	footerXML := `<?xml version="1.0"?><w:ftr` + ns + `><w:p><w:r><w:t>문서 꼬리말</w:t></w:r></w:p></w:ftr>`

	src := writeCustomDocx(t, map[string][]byte{
		"word/document.xml":            []byte(docXML),
		"word/_rels/document.xml.rels": []byte(relsXML),
		"word/styles.xml":              []byte(stylesXML),
		"word/numbering.xml":           []byte(numberingXML),
		"word/footnotes.xml":           []byte(footnotesXML),
		"word/comments.xml":            []byte(commentsXML),
		"word/header1.xml":             []byte(headerXML),
		"word/footer1.xml":             []byte(footerXML),
		"word/media/image1.png":        []byte("\x89PNG\r\n\x1a\nfake"),
	})

	outDir := t.TempDir()
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	mdBytes, err := os.ReadFile(outDir + "/rich.docx.md")
	if err != nil {
		t.Fatalf("read md: %v", err)
	}
	md := string(mdBytes)

	wants := []string{
		"> 문서 머리말",
		"## 개요 제목",
		"~~취소선~~ 추가글[^1]",
		"[공식 사이트](https://example.com)",
		"1. 번호항목",
		"![아키텍처](rich.docx_assets/image1.png)",
		"글상자내용",
		"|병합셀<br>둘째줄|병합셀<br>둘째줄|비고|",
		"|병합셀<br>둘째줄|병합셀<br>둘째줄|중첩표|",
		"[^1]: 각주 설명",
		"## Comments",
		"- **검토자**: 확인 완료",
		"> 문서 꼬리말",
	}
	for _, w := range wants {
		if !strings.Contains(md, w) {
			t.Errorf("missing %q in:\n%s", w, md)
		}
	}
	for _, forbid := range []string{"삭제된글", "중복폴백", "**취소선**"} {
		if strings.Contains(md, forbid) {
			t.Errorf("leaked %q in:\n%s", forbid, md)
		}
	}
	if _, err := os.Stat(outDir + "/rich.docx_assets/image1.png"); err != nil {
		t.Errorf("extracted image missing: %v", err)
	}
}
