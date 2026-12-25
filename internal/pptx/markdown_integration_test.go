package pptx

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
)

func TestConvertFileRichSlide(t *testing.T) {
	src := filepath.Join(t.TempDir(), "deck.pptx")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	parts := []struct{ path, body string }{
		{"ppt/presentation.xml", `<presentation><sldIdLst><sldId id="rId1"/></sldIdLst></presentation>`},
		{"ppt/_rels/presentation.xml.rels", `<Relationships><Relationship Id="rId1" Target="slides/slide1.xml"/></Relationships>`},
		{"ppt/slides/slide1.xml", `<sld><cSld><spTree>
			<sp><nvSpPr><nvPr><ph type="title"/></nvPr></nvSpPr><txBody><p><r><t>Quarterly results</t></r></p></txBody></sp>
			<pic><nvPicPr><cNvPr descr="[Chart]"/></nvPicPr></pic>
			<pic><nvPicPr><cNvPr/></nvPicPr></pic>
			<graphicFrame><graphic><graphicData><tbl>
				<tr><tc><txBody><p><r><t>Team | region</t></r></p></txBody></tc><tc/></tr>
				<tr><tc><txBody><p><r><t>North</t></r></p><p><r><t>West</t></r></p></txBody></tc><tc><txBody><p><r><t>12</t></r></p></txBody></tc></tr>
			</tbl></graphicData></graphic></graphicFrame>
		</spTree></cSld></sld>`},
		{"ppt/slides/_rels/slide1.xml.rels", `<Relationships><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="/ppt/notesSlides/notesSlide1.xml"/></Relationships>`},
		{"ppt/notesSlides/notesSlide1.xml", `<notes><sp><txBody><p><r><t>Follow up Friday</t></r></p></txBody></sp><sp><txBody><p><r><t>Follow up Friday</t></r></p></txBody></sp></notes>`},
	}
	for _, part := range parts {
		if err := docir.AddZipEntry(zw, part.path, zip.Deflate, []byte(part.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if err := ConvertFile(src, ""); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(src + ".md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<!-- Slide 1 -->", "# Quarterly results", "![Chart](image)", `|Team \| region||`, "|North West|12|", "### Notes\nFollow up Friday"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("missing %q in %q", want, md)
		}
	}
	if strings.Count(string(md), "Follow up Friday") != 1 {
		t.Fatalf("duplicated notes in %q", md)
	}
	if err := ConvertFile(src, filepath.Join(filepath.Dir(src), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing output directory = %v, want ErrNotExist", err)
	}
}

func TestConvertFileAdvancedFeatures(t *testing.T) {
	src := filepath.Join(t.TempDir(), "advanced.pptx")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	parts := []struct{ path, body string }{
		{"ppt/presentation.xml", `<presentation><sldIdLst><sldId id="rId1"/></sldIdLst></presentation>`},
		{"ppt/_rels/presentation.xml.rels", `<Relationships><Relationship Id="rId1" Target="slides/slide1.xml"/></Relationships>`},
		{"ppt/slides/slide1.xml", `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram"><p:cSld><p:spTree>
			<p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="10"/></a:xfrm></p:spPr><p:txBody><a:p><a:r><a:t>Hello </a:t></a:r><a:r><a:t>World</a:t></a:r></a:p></p:txBody></p:sp>
			<p:grpSp><p:grpSpPr><a:xfrm><a:off x="0" y="100"/></a:xfrm></p:grpSpPr>
				<p:sp><p:spPr><a:xfrm><a:off x="10" y="20"/></a:xfrm></p:spPr><p:txBody>
					<a:p><a:pPr lvl="0"><a:buChar char="•"/></a:pPr><a:r><a:rPr><a:hlinkClick r:id="rIdLink"/></a:rPr><a:t>공식링크</a:t></a:r></a:p>
					<a:p><a:pPr lvl="1"><a:buAutoNum/></a:pPr><a:r><a:t>하위항목</a:t></a:r></a:p>
				</p:txBody></p:sp>
			</p:grpSp>
			<p:graphicFrame><p:xfrm><a:off x="10" y="200"/></p:xfrm><a:graphic><a:graphicData><a:tbl>
				<a:tr><a:tc gridSpan="2"><a:txBody><a:p><a:r><a:t>통합헤더</a:t></a:r></a:p></a:txBody></a:tc><a:tc hMerge="1"/></a:tr>
				<a:tr><a:tc rowSpan="2"><a:txBody><a:p><a:r><a:t>좌측</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>상</a:t></a:r></a:p></a:txBody></a:tc></a:tr>
				<a:tr><a:tc vMerge="1"/><a:tc><a:txBody><a:p><a:r><a:t>하</a:t></a:r></a:p></a:txBody></a:tc></a:tr>
			</a:tbl></a:graphicData></a:graphic></p:graphicFrame>
			<p:graphicFrame><p:xfrm><a:off x="10" y="300"/></p:xfrm><a:graphic><a:graphicData><c:chart r:id="rIdChart"/></a:graphicData></a:graphic></p:graphicFrame>
			<p:graphicFrame><p:xfrm><a:off x="10" y="400"/></p:xfrm><a:graphic><a:graphicData><dgm:relIds r:dm="rIdDgm"/></a:graphicData></a:graphic></p:graphicFrame>
			<p:pic><p:nvPicPr><p:cNvPr descr="시스템도"/></p:nvPicPr><p:blipFill><a:blip r:embed="rIdImg"/></p:blipFill><p:spPr><a:xfrm><a:off x="10" y="500"/></a:xfrm></p:spPr></p:pic>
		</p:spTree></p:cSld></p:sld>`},
		{"ppt/slides/_rels/slide1.xml.rels", `<Relationships>
			<Relationship Id="rIdNotes" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="../notesSlides/notesSlide1.xml"/>
			<Relationship Id="rIdLink" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/pptx" TargetMode="External"/>
			<Relationship Id="rIdChart" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/>
			<Relationship Id="rIdDgm" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/data1.xml"/>
			<Relationship Id="rIdImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"/>
		</Relationships>`},
		{"ppt/notesSlides/notesSlide1.xml", `<notes><sp><txBody><p><r><t>상대경로 노트</t></r></p></txBody></sp></notes>`},
		{"ppt/charts/chart1.xml", `<c:chartSpace><c:chart><c:title><c:tx><c:rich><a:p><a:r><a:t>매출 추이</a:t></a:r></a:p></c:rich></c:tx></c:title><c:plotArea><c:barChart><c:ser><c:tx><c:v>2026</c:v></c:tx><c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>Q1</c:v></c:pt><c:pt idx="1"><c:v>Q2</c:v></c:pt></c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>100</c:v></c:pt><c:pt idx="1"><c:v>150</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>`},
		{"ppt/diagrams/data1.xml", `<dgm:dataModel><dgm:ptLst><dgm:pt type="doc"/><dgm:pt type="node"><dgm:t><a:p><a:r><a:t>1단계 분석</a:t></a:r></a:p></dgm:t></dgm:pt><dgm:pt type="node"><dgm:t><a:p><a:r><a:t>2단계 구축</a:t></a:r></a:p></dgm:t></dgm:pt></dgm:ptLst></dgm:dataModel>`},
		{"ppt/media/image1.png", "\x89PNG\r\n\x1a\nfake"},
	}
	for _, part := range parts {
		if err := docir.AddZipEntry(zw, part.path, zip.Deflate, []byte(part.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	if err := ConvertFile(src, outDir); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "advanced.pptx.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	wants := []string{
		"# Hello World",
		"- [공식링크](https://example.com/pptx)",
		"  1. 하위항목",
		"|통합헤더|통합헤더|",
		"|좌측|상|",
		"|좌측|하|",
		"### 매출 추이",
		"|Category|2026|",
		"|Q1|100|",
		"|Q2|150|",
		"- 1단계 분석",
		"- 2단계 구축",
		"![시스템도](advanced.pptx_assets/image1.png)",
		"### Notes\n상대경로 노트",
	}
	for _, want := range wants {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "advanced.pptx_assets", "image1.png")); err != nil {
		t.Errorf("extracted media missing: %v", err)
	}
}
