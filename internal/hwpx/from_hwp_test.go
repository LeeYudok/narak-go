package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/hwp"
)

// TestPAE_HWPToHWPX_Direct_Spec pins direct HWP 5.0 -> HWPX conversion:
// valid OWPML XML, preserved table/cell geometry, and clean Decode round-trip.
func TestPAE_HWPToHWPX_Direct_Spec(t *testing.T) {
	src := &docir.Document{
		Sections: []docir.Section{{
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "직접 변환 테스트", CharStyle: &docir.CharStyle{Bold: true, SizePt: 14}}},
				{Table: &docir.Table{
					Rows: 2,
					Cols: 2,
					Cells: []docir.Cell{
						{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목", BgColor: "#D9E1F2"},
						{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "내용"},
						{Row: 1, Col: 0, RowSpan: 1, ColSpan: 2, Text: "병합 셀"},
					},
				}},
			},
		}, {
			PageDef: &docir.PageDef{Width: 59528, Height: 84188, MarginLeft: 5385, MarginRight: 5385, MarginTop: 5669, MarginBottom: 2834},
			Blocks:  []docir.Block{{Paragraph: &docir.Paragraph{Text: "둘째 구역"}}},
		}},
	}
	hwpBytes, err := (hwp.Codec{}).Encode(src)
	if err != nil {
		t.Fatalf("hwp encode: %v", err)
	}
	hwpxBytes, err := ConvertFromHWP(hwpBytes)
	if err != nil {
		t.Fatalf("ConvertFromHWP: %v", err)
	}
	if header := zipEntry(t, hwpxBytes, "Contents/header.xml"); !strings.Contains(header, `secCnt="2"`) {
		t.Error("header does not declare two sections")
	}
	section := zipEntry(t, hwpxBytes, "Contents/section1.xml")
	if !strings.Contains(section, `<hp:margin header="0" footer="0" gutter="0" left="5385" right="5385" top="5669" bottom="2834"/>`) {
		t.Error("section 1 did not retain its explicit page margins")
	}
	if preview := zipEntry(t, hwpxBytes, "Preview/PrvText.txt"); preview != "직접 변환 테스트\r\n항목\r\n내용\r\n병합 셀\r\n둘째 구역\r\n" {
		t.Errorf("unexpected preview %q", preview)
	}

	zr, err := zip.NewReader(bytes.NewReader(hwpxBytes), int64(len(hwpxBytes)))
	if err != nil {
		t.Fatalf("open hwpx zip: %v", err)
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".xml") {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open %s: %v", f.Name, err)
			}
			var v any
			err = xml.NewDecoder(rc).Decode(&v)
			rc.Close()
			if err != nil && err.Error() != "EOF" {
				t.Fatalf("invalid XML in %s: %v", f.Name, err)
			}
		}
	}

	got, err := (Codec{}).Decode(hwpxBytes)
	if err != nil {
		t.Fatalf("hwpx decode: %v", err)
	}
	md := docir.ToMarkdown(got)
	if !strings.Contains(md, "직접 변환 테스트") || !strings.Contains(md, "병합 셀") {
		t.Fatalf("missing content after ConvertFromHWP:\n%s", md)
	}
}

// TestPAE_HWPX_CharParaBorderFillNone_Spec pins that custom charPr and paraPr
// use borderFillIDRef="1" (none) so styled runs/paragraphs do not draw boxes.
func TestPAE_HWPX_CharParaBorderFillNone_Spec(t *testing.T) {
	doc := &docir.Document{Sections: []docir.Section{{
		Blocks: []docir.Block{{
			Paragraph: &docir.Paragraph{
				Text:      "제목",
				CharStyle: &docir.CharStyle{Bold: true, SizePt: 14},
				ParaStyle: &docir.ParaStyle{Align: "center"},
			},
		}},
	}}}
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	hdr := zipEntry(t, b, "Contents/header.xml")
	custom := `<hh:charPr id="` + strconv.Itoa(newStyleRegistry().charBase) + `"`
	if !strings.Contains(hdr, custom) || !strings.Contains(hdr, `borderFillIDRef="1">`) {
		t.Fatalf("custom charPr missing borderFillIDRef=\"1\":\n%s", hdr)
	}
	if !strings.Contains(hdr, `<hh:border borderFillIDRef="1"`) {
		t.Fatalf("custom paraPr missing borderFillIDRef=\"1\":\n%s", hdr)
	}
}
