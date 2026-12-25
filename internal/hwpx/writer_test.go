package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
)

func TestPAERoundTrip_HWPX(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "narak-go HWPX 라운드트립 테스트"}},
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
								{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "값"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "상태"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "정상"},
							},
						},
					},
					{Paragraph: &docir.Paragraph{Text: "특수문자 테스트: <tag> & \"quotes\""}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE round-trip failed: %v", err)
	}
}

func TestPAERoundTrip_HWPX_MergedCells(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{
						Table: &docir.Table{
							Rows: 2,
							Cols: 2,
							Cells: []docir.Cell{
								{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Text: "병합 헤더"},
								{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "좌"},
								{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "우"},
							},
						},
					},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE merged-cell round-trip failed: %v", err)
	}
}

func TestPAE_Phase4_PageDefImageHeaderFooterPageNum(t *testing.T) {
	// Minimal 1x1 PNG bytes.
	pngData := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE,
	}
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				PageDef: &docir.PageDef{
					Width:        84188,
					Height:       59528,
					MarginLeft:   5668,
					MarginRight:  5668,
					MarginTop:    4252,
					MarginBottom: 4252,
					HeaderMargin: 2834,
					FooterMargin: 2834,
					Landscape:    true,
				},
				Header:  "narak-go Phase 4 머리글",
				Footer:  "narak-go Phase 4 바닥글",
				PageNum: true,
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "본문 첫 문단"}},
					{Image: &docir.Image{ID: "image1", Format: "png", Data: pngData, Width: 14173, Height: 10000}},
					{Paragraph: &docir.Paragraph{Text: "이미지 다음 문단"}},
				},
			},
		},
	}

	if err := docir.VerifyRoundTrip(Codec{}, doc); err != nil {
		t.Fatalf("PAE Phase 4 round-trip failed: %v", err)
	}

	raw, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	foundBin := false
	foundHPFRef := false
	for _, f := range zr.File {
		if f.Name == "BinData/image1.png" {
			foundBin = true
		}
		if f.Name == "Contents/content.hpf" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if strings.Contains(string(b), `href="BinData/image1.png"`) {
				foundHPFRef = true
			}
		}
	}
	if !foundBin || !foundHPFRef {
		t.Fatalf("expected BinData/image1.png in zip (%v) and content.hpf (%v)", foundBin, foundHPFRef)
	}
}

func TestPAE_Phase5_MultiRunsAndCellParagraphs(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{
						Paragraph: &docir.Paragraph{
							Runs: []docir.TextRun{
								{Text: "핵심: ", CharStyle: &docir.CharStyle{Bold: true, Color: "#FF0000"}},
								{Text: "일반 설명 텍스트", CharStyle: &docir.CharStyle{SizePt: 11}},
							},
						},
					},
					{
						Table: &docir.Table{
							Rows: 1,
							Cols: 2,
							Cells: []docir.Cell{
								{
									Row: 0, Col: 0, Width: 15000, BgColor: "#D9E2F3",
									Paragraphs: []docir.Paragraph{
										{Text: "헤더 1줄", CharStyle: &docir.CharStyle{Bold: true}, ParaStyle: &docir.ParaStyle{Align: "center"}},
										{Text: "헤더 2줄", ParaStyle: &docir.ParaStyle{Align: "center"}},
									},
								},
								{
									Row: 0, Col: 1, Width: 25000,
									Paragraphs: []docir.Paragraph{
										{Text: "본문 셀", ParaStyle: &docir.ParaStyle{Align: "left"}},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	raw, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	var secXML string
	for _, f := range zr.File {
		if f.Name == "Contents/section0.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			secXML = string(b)
		}
	}
	if !strings.Contains(secXML, "<hp:t>핵심: </hp:t></hp:run><hp:run ") {
		t.Fatalf("expected multi-run XML in section0.xml, got:\n%s", secXML)
	}
	if !strings.Contains(secXML, `width="40000"`) {
		t.Fatalf("expected summed table width 40000 in section0.xml")
	}
	if !strings.Contains(secXML, "헤더 1줄") || !strings.Contains(secXML, "헤더 2줄") {
		t.Fatalf("expected multi-paragraph cell content in section0.xml")
	}
}

func TestWriteMarkdownFile(t *testing.T) {
	md := "# 제목\n\n본문 문단입니다.\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	out := filepath.Join(t.TempDir(), "out.hwpx")
	if err := WriteMarkdownFile(out, md); err != nil {
		t.Fatalf("WriteMarkdownFile: %v", err)
	}
	blocks, err := ParseBlocks(out)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}
	if len(blocks) != 3 {
		t.Fatalf("blocks len = %d, want 3", len(blocks))
	}
}

// TestPAE_HWPX_HancomSpec verifies that encoded .hwpx archives satisfy the
// structural invariants required by Hancom Office HWP (OCF mimetype, well-formed
// XML for every entry, header refList, section secPr, and table layout tags).
func TestPAE_HWPX_HancomSpec(t *testing.T) {
	doc := docir.FromMarkdown("# 제목\n\n본문\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n")
	raw, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	if len(zr.File) == 0 || zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatalf("first zip entry must be uncompressed mimetype, got %+v", zr.File[0].Name)
	}

	entries := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		entries[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".hpf") {
			dec := xml.NewDecoder(bytes.NewReader(b))
			for {
				if _, err := dec.Token(); err != nil {
					if err == io.EOF {
						break
					}
					t.Fatalf("malformed XML in %s: %v", f.Name, err)
				}
			}
		}
	}

	if entries["mimetype"] != "application/hwp+zip" {
		t.Fatalf("mimetype = %q", entries["mimetype"])
	}
	if len(zr.File) < 2 || zr.File[1].Name != "version.xml" || zr.File[1].Method != zip.Store {
		t.Fatalf("second zip entry must be uncompressed version.xml")
	}
	for _, req := range []string{"version.xml", "META-INF/container.xml", "META-INF/manifest.xml", "settings.xml", "Preview/PrvText.txt", "Contents/content.hpf", "Contents/header.xml", "Contents/section0.xml"} {
		if _, ok := entries[req]; !ok {
			t.Fatalf("missing required OWPML entry %s", req)
		}
	}
	hdr := entries["Contents/header.xml"]
	for _, tag := range []string{"refList", "fontfaces", "typeInfo", "borderFills", "charProperties", "paraProperties", "styles"} {
		if !strings.Contains(hdr, tag) {
			t.Errorf("Contents/header.xml missing required %s", tag)
		}
	}
	sec := entries["Contents/section0.xml"]
	for _, tag := range []string{`outlineShapeIDRef="0"`, `type="BOTH"`, `type="EVEN"`, `type="ODD"`, "secPr", "pagePr", "hp:tbl", "cellSz"} {
		if !strings.Contains(sec, tag) {
			t.Errorf("Contents/section0.xml missing required %s", tag)
		}
	}
	if strings.Contains(sec, "<hp:ctrl><hp:tbl") {
		t.Errorf("hp:tbl must be directly under hp:run, not wrapped in hp:ctrl")
	}
}
