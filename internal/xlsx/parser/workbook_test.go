package parser

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"narak/internal/xlsx/model"
)

func writeWorkbookParts(t *testing.T, parts map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workbook.xlsx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range parts {
		entry, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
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

func TestOpenWorkbook(t *testing.T) {
	path := writeWorkbookParts(t, map[string]string{
		"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>
			<sheet name="실적" sheetId="1" r:id="rId1"/>
			<sheet name="Summary" sheetId="2" r:id="rId2"/>
		</sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships>
			<Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
			<Relationship Id="rId2" Target="/xl/worksheets/sheet2.xml"/>
		</Relationships>`,
		"xl/sharedStrings.xml": `<sst><si><r><t>분기</t></r><r><t> 실적</t></r></si></sst>`,
		"xl/styles.xml": `<styleSheet>
			<numFmts><numFmt numFmtId="164" formatCode="0.00%"/><numFmt numFmtId="165" formatCode="yyyy-mm-dd"/></numFmts>
			<cellStyleXfs><xf numFmtId="14"/></cellStyleXfs>
			<cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="165"/></cellXfs>
		</styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
			<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="inlineStr"><is><t>0</t></is></c></row>
			<row r="2"/>
			<row r="3"><c r="A3" s="1"><v>0.125</v></c><c r="B3" s="2"><v>45292</v></c>
				<c r="C3" t="b"><v>1</v></c><c r="D3" t="e"><v>#DIV/0!</v></c></row>
		</sheetData><mergeCells><mergeCell ref="B1:A1"/></mergeCells></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData/></worksheet>`,
	})
	wb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 2 {
		t.Fatalf("sheet count = %d", len(wb.Sheets))
	}
	for _, sh := range wb.Sheets {
		switch sh.Name {
		case "실적":
			wantRows := []model.Row{
				{{Col: 1, Text: "분기 실적", Type: model.TypeString}, {Col: 3, Text: "0", Type: model.TypeString}},
				{{Col: 1, Text: "12.5%", Type: model.TypeNumber, Style: 1}, {Col: 2, Text: "2024-01-01", Type: model.TypeNumber, Style: 2},
					{Col: 3, Text: "1", Type: model.TypeBool}, {Col: 4, Text: "#DIV/0!", Type: model.TypeError}},
			}
			if !reflect.DeepEqual(sh.Rows, wantRows) {
				t.Errorf("rows = %#v, want %#v", sh.Rows, wantRows)
			}
			if want := []model.MergeRange{{R0: 0, C0: 0, R1: 0, C1: 1}}; !reflect.DeepEqual(sh.Merges, want) {
				t.Errorf("merges = %v, want %v", sh.Merges, want)
			}
		case "Summary":
			if len(sh.Rows) != 0 {
				t.Errorf("empty sheet has rows: %v", sh.Rows)
			}
		default:
			t.Errorf("unexpected sheet %q", sh.Name)
		}
	}
}

func TestOpenMinimalWorkbook(t *testing.T) {
	path := writeWorkbookParts(t, map[string]string{
		"xl/worksheets/sheet9.xml": `<worksheet><sheetData><row><c r="B1"><v>12.5</v></c></row></sheetData></worksheet>`,
	})
	wb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "sheet9" {
		t.Fatalf("workbook without optional parts = %+v", wb)
	}
	want := []model.Row{{{Col: 2, Text: "12.5", Type: model.TypeNumber}}}
	if got := wb.Sheets[0].Rows; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func TestOpenRejectsMalformedWorksheet(t *testing.T) {
	path := writeWorkbookParts(t, map[string]string{
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData></worksheet>`,
	})
	_, err := Open(path)
	var syntax *xml.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("error = %v, want XML syntax error", err)
	}
}

func TestOpenRejectsMissingWorksheet(t *testing.T) {
	path := writeWorkbookParts(t, map[string]string{
		"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>
			<sheet name="Results" sheetId="1" r:id="rId1"/>
		</sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships>
			<Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
		</Relationships>`,
	})
	if _, err := Open(path); !errors.Is(err, ErrMissingWorksheet) {
		t.Fatalf("error = %v, want ErrMissingWorksheet", err)
	}
}
