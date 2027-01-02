package hwpx

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"narak/internal/docir"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 200, G: 20, B: 20, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPAE_HWPX_AdvancedFormEdits_Spec(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "동의: □ 개인정보  ☐ 마케팅"}},
				{Paragraph: &docir.Paragraph{Text: "직인: {{SEAL}}"}},
				{Table: &docir.Table{
					Rows: 3,
					Cols: 2,
					Cells: []docir.Cell{
						{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "신청인"},
						{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: ""},
						{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "부서"},
						{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: ""},
						{Row: 2, Col: 0, RowSpan: 1, ColSpan: 1, Text: "기존항목"},
						{Row: 2, Col: 1, RowSpan: 1, ColSpan: 1, Text: "삭제예정"},
					},
				}},
			},
		}},
	}
	orig, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}

	plan := docir.FormEditPlan{
		Checkboxes: []docir.CheckboxEdit{
			{Label: "개인정보", Checked: true},
			{Label: "마케팅", Checked: true},
		},
		LabelCells: []docir.LabelCellEdit{
			{Label: "신청인", Value: "홍길동", Direction: "right"},
			{Label: "부서", Value: "연구 & 개발팀", Direction: "right"},
		},
		TableRows: []docir.TableRowEdit{{
			TableIndex: 0,
			DeleteRows: []int{2},
			AppendRows: [][]string{{"항목A", "신규값A"}},
		}},
		Images: []docir.ImageInsertEdit{{
			Marker: "{{SEAL}}", Format: "png", Data: tinyPNG(t), WidthMM: 18, HeightMM: 18,
		}},
		Replacements: []docir.TextReplacement{{Find: "동의:", With: "확인:"}},
	}

	edited, summary, err := ApplyFormEdits(orig, plan)
	if err != nil {
		t.Fatalf("ApplyFormEdits: %v", err)
	}
	if summary.Checkboxes != 2 || summary.LabelCells != 2 || summary.RowsDeleted != 1 || summary.RowsAppended != 1 || summary.ImagesInserted != 1 || summary.Replacements != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if err := ValidateStructure(edited); err != nil {
		t.Fatalf("ValidateStructure: %v", err)
	}

	// Verify untouched ZIP entries stay byte-identical.
	inZIP, err := zip.NewReader(bytes.NewReader(orig), int64(len(orig)))
	if err != nil {
		t.Fatal(err)
	}
	outZIP, err := zip.NewReader(bytes.NewReader(edited), int64(len(edited)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range inZIP.File {
		if f.Name == "Contents/section0.xml" || f.Name == "Contents/content.hpf" || strings.HasPrefix(f.Name, "Preview/") {
			continue
		}
		after := findTestEntry(t, outZIP, f.Name)
		if after.Method != f.Method || !bytes.Equal(readTestRaw(t, after), readTestRaw(t, f)) {
			t.Fatalf("untouched ZIP entry %s was modified", f.Name)
		}
	}

	decoded, err := (Codec{}).Decode(edited)
	if err != nil {
		t.Fatalf("Decode edited: %v", err)
	}
	foundCB, foundImg, foundLabel, foundRow := false, false, false, false
	for _, b := range decoded.Sections[0].Blocks {
		if b.Paragraph != nil && strings.Contains(b.Paragraph.Text, "확인: ■ 개인정보  ☑ 마케팅") {
			foundCB = true
		}
		if b.Image != nil && len(b.Image.Data) > 0 {
			foundImg = true
		}
		if b.Table != nil {
			for _, c := range b.Table.Cells {
				if c.Text == "연구 & 개발팀" {
					foundLabel = true
				}
				if c.Text == "신규값A" {
					foundRow = true
				}
			}
		}
	}
	if !foundCB || !foundImg || !foundLabel || !foundRow {
		t.Fatalf("missing edited content: cb=%v img=%v label=%v row=%v", foundCB, foundImg, foundLabel, foundRow)
	}
}

func TestPAE_HWPX_UnsafeRowDeleteRejected_Spec(t *testing.T) {
	doc := &docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{{Table: &docir.Table{
				Rows: 2, Cols: 2,
				Cells: []docir.Cell{
					{Row: 0, Col: 0, RowSpan: 2, ColSpan: 1, Text: "병합"},
					{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "A"},
					{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "B"},
				},
			}}},
		}},
	}
	orig, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = ApplyFormEdits(orig, docir.FormEditPlan{
		TableRows: []docir.TableRowEdit{{TableIndex: 0, DeleteRows: []int{1}}},
	})
	var fe *docir.FormEditError
	if !errors.As(err, &fe) || fe.Kind != docir.FormEditErrUnsafeRowDelete {
		t.Fatalf("expected FormEditErrUnsafeRowDelete, got %v", err)
	}
}
