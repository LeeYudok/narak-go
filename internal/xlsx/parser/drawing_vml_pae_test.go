package parser

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// TestPAE_XLSX_DrawingBesideVMLDeterministic_Spec 는 시트가 DrawingML 그림과
// 옛 VML 그림(메모·양식 컨트롤)을 함께 가리킬 때 그림을 매번 찾는지 고정한다.
// 전에는 관계 맵을 도는 순서에 따라 VML 을 골라 그림과 차트가 실행마다 빠졌다
// (Apache POI 45540_form_Header.xlsx).
func TestPAE_XLSX_DrawingBesideVMLDeterministic_Spec(t *testing.T) {
	src := filepath.Join(t.TempDir(), "vml.xlsx")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	parts := []struct{ name, body string }{
		{"xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c></row></sheetData></worksheet>`},
		{"xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing2.VML"/>` +
			`</Relationships>`},
		{"xl/drawings/vmlDrawing1.vml", `<xml/>`},
		{"xl/drawings/_rels/vmlDrawing1.vml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="../media/image2.emf"/></Relationships>`},
		{"xl/drawings/drawing1.xml", `<?xml version="1.0"?><xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"><xdr:oneCellAnchor><xdr:pic><xdr:blipFill><a:blip r:embed="rId1" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"/></xdr:blipFill></xdr:pic></xdr:oneCellAnchor></xdr:wsDr>`},
		{"xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="../media/image1.jpeg"/></Relationships>`},
		{"xl/media/image1.jpeg", "jpeg"},
		{"xl/media/image2.emf", "emf"},
	}
	for _, p := range parts {
		w, err := zw.Create(p.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(p.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 30; run++ {
		wb, err := Open(src)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		imgs := wb.Sheets[0].Images
		if len(imgs) != 1 || imgs[0].Path != "xl/media/image1.jpeg" {
			t.Fatalf("run %d: images = %+v, want the DrawingML picture", run, imgs)
		}
	}
}
