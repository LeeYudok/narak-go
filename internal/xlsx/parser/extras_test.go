package parser

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRichXLSXFeatures(t *testing.T) {
	src := filepath.Join(t.TempDir(), "rich.xlsx")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	parts := []struct{ name, body string }{
		// Intentionally put sheet2 before sheet1 in ZIP, while workbook.xml lists sheet1 then sheet2
		{"xl/worksheets/sheet2.xml", `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>두번째</t></is></c></row></sheetData></worksheet>`},
		{"xl/worksheets/sheet1.xml", `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="b"><v>1</v></c><c r="C1"><f>SUM(A2:A5)</f></c></row>` +
			`</sheetData><hyperlinks><hyperlink ref="A1" r:id="rIdLink"/></hyperlinks></worksheet>`},
		{"xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="요약" sheetId="1" r:id="rId1"/><sheet name="상세" sheetId="2" r:id="rId2"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`},
		{"xl/sharedStrings.xml", `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><r><t>공식</t></r><r><t>링크</t></r><rPh sb="0" eb="2"><t>후리가나</t></rPh></si></sst>`},
		{"xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rIdLink" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/xlsx" TargetMode="External"/>` +
			`<Relationship Id="rIdCom" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"/>` +
			`<Relationship Id="rIdDrw" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>` +
			`</Relationships>`},
		{"xl/comments1.xml", `<?xml version="1.0"?><comments xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><authors><author>담당자</author></authors><commentList><comment ref="B1" authorId="0"><text><r><t>검토 완료</t></r></text></comment></commentList></comments>`},
		{"xl/drawings/drawing1.xml", `<?xml version="1.0"?><xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"/>`},
		{"xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rIdChart" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/></Relationships>`},
		{"xl/charts/chart1.xml", `<?xml version="1.0"?><c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><c:chart><c:title><c:tx><c:rich><a:p><a:r><a:t>실적 차트</a:t></a:r></a:p></c:rich></c:tx></c:title><c:plotArea><c:barChart><c:ser><c:tx><c:v>매출</c:v></c:tx><c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>1월</c:v></c:pt><c:pt idx="1"><c:v>2월</c:v></c:pt></c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>50</c:v></c:pt><c:pt idx="1"><c:v>80</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>`},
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

	wb, err := Open(src)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[0].Name != "요약" || wb.Sheets[1].Name != "상세" {
		t.Fatalf("sheet order wrong: %+v", wb.Sheets)
	}
	row := wb.Sheets[0].Rows[0]
	if row[0].Text != "[공식링크](https://example.com/xlsx)" {
		t.Errorf("A1 = %q, want hyperlink without rPh", row[0].Text)
	}
	if strings.Contains(row[0].Text, "후리가나") {
		t.Errorf("rPh leaked into A1: %q", row[0].Text)
	}
	if row[1].Type != 2 || row[1].Text != "1" {
		t.Errorf("B1 = %+v, want TypeBool 1", row[1])
	}
	if row[2].Text != "=SUM(A2:A5)" {
		t.Errorf("C1 = %q, want =SUM(A2:A5)", row[2].Text)
	}
	if len(wb.Sheets[0].Comments) != 1 || wb.Sheets[0].Comments[0].Author != "담당자" || wb.Sheets[0].Comments[0].Text != "검토 완료" {
		t.Errorf("comments = %+v", wb.Sheets[0].Comments)
	}
	if len(wb.Sheets[0].Charts) != 1 || wb.Sheets[0].Charts[0].Title != "실적 차트" || len(wb.Sheets[0].Charts[0].Rows) != 3 {
		t.Errorf("charts = %+v", wb.Sheets[0].Charts)
	}
}
