package docir

import (
	"errors"
	"testing"
)

func TestToggleCheckboxInText(t *testing.T) {
	cases := []struct {
		in, label string
		checked   bool
		want      string
		ok        bool
	}{
		{"□ 동의", "동의", true, "■ 동의", true},
		{"■ 동의", "동의", false, "□ 동의", true},
		{"☐ 신청", "신청", true, "☑ 신청", true},
		{"☑ 신청", "신청", false, "☐ 신청", true},
		{"○ 예  ○ 아니오", "아니오", true, "○ 예  ● 아니오", true},
		{"[ ] 확인", "확인", true, "[x] 확인", true},
		{"( ) 선택", "선택", true, "(O) 선택", true},
		{"일반 문구", "선택", true, "일반 문구", false},
	}
	for _, tc := range cases {
		got, ok := ToggleCheckboxInText(tc.in, tc.label, tc.checked)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ToggleCheckboxInText(%q, %q, %v) = (%q, %v), want (%q, %v)",
				tc.in, tc.label, tc.checked, got, ok, tc.want, tc.ok)
		}
	}
}

func TestApplyFormEditsToDocument(t *testing.T) {
	pngData := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	doc := &Document{
		Sections: []Section{{
			Name: "section0",
			Blocks: []Block{
				{Paragraph: &Paragraph{Text: "동의 여부: □ 동의  □ 미동의"}},
				{Paragraph: &Paragraph{Text: "서명: {{SEAL}}"}},
				{Paragraph: &Paragraph{Text: "담당: 기존"}},
				{Table: &Table{
					Rows: 3,
					Cols: 2,
					Cells: []Cell{
						{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Text: "성명"},
						{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: ""},
						{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "항목"},
						{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "내용"},
						{Row: 2, Col: 0, RowSpan: 1, ColSpan: 1, Text: "1"},
						{Row: 2, Col: 1, RowSpan: 1, ColSpan: 1, Text: "삭제대상"},
					},
				}},
			},
		}},
	}

	plan := FormEditPlan{
		Replacements: []TextReplacement{{Find: "기존", With: "홍길동"}},
		LabelCells:   []LabelCellEdit{{Label: "성명", Value: "김철수"}},
		Checkboxes:   []CheckboxEdit{{Label: "동의", Checked: true}},
		TableRows: []TableRowEdit{{
			TableIndex: 0,
			DeleteRows: []int{2},
			AppendRows: [][]string{{"2", "신규항목"}},
		}},
		Images: []ImageInsertEdit{{Marker: "{{SEAL}}", Format: "png", Data: pngData, WidthMM: 25, HeightMM: 25}},
	}
	summary, err := ApplyFormEditsToDocument(doc, plan)
	if err != nil {
		t.Fatalf("ApplyFormEditsToDocument: %v", err)
	}
	if summary.Replacements != 1 || summary.LabelCells != 1 || summary.Checkboxes != 1 || summary.RowsDeleted != 1 || summary.RowsAppended != 1 || summary.ImagesInserted != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if doc.Sections[0].Blocks[0].Paragraph.Text != "동의 여부: ■ 동의  □ 미동의" {
		t.Errorf("checkbox not updated: %q", doc.Sections[0].Blocks[0].Paragraph.Text)
	}
}

func TestApplyFormEditsValidationAndUnsafeDelete(t *testing.T) {
	if err := ValidateFormEditPlan(FormEditPlan{}); err == nil {
		t.Fatal("empty plan accepted")
	}
	doc := &Document{Sections: []Section{{Blocks: []Block{{Table: &Table{
		Rows: 2, Cols: 2,
		Cells: []Cell{
			{Row: 0, Col: 0, RowSpan: 2, ColSpan: 1, Text: "병합"},
			{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Text: "A"},
			{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "B"},
		},
	}}}}}}
	_, err := ApplyFormEditsToDocument(doc, FormEditPlan{
		TableRows: []TableRowEdit{{TableIndex: 0, DeleteRows: []int{1}}},
	})
	var fe *FormEditError
	if !errors.As(err, &fe) || fe.Kind != FormEditErrUnsafeRowDelete {
		t.Fatalf("expected FormEditErrUnsafeRowDelete, got %v", err)
	}
}

func TestApplyFormEditsPageControls(t *testing.T) {
	hdr := "새 머리말"
	ftr := "새 꼬리말"
	pn := true
	side := "-"
	doc := &Document{Sections: []Section{{Name: "section0", Blocks: []Block{{Paragraph: &Paragraph{Text: "본문"}}}}}}
	summary, err := ApplyFormEditsToDocument(doc, FormEditPlan{
		PageControls: &PageControlEdit{
			Header: &hdr, Footer: &ftr, PageNum: &pn,
			PageNumPos: "top_right", PageNumFormat: "roman_capital", PageNumSideChar: &side,
		},
	})
	if err != nil {
		t.Fatalf("ApplyFormEditsToDocument: %v", err)
	}
	if summary.PageControlsUpdated != 3 {
		t.Fatalf("updated = %d, want 3", summary.PageControlsUpdated)
	}
	sec := doc.Sections[0]
	if sec.Header != hdr || sec.Footer != ftr || !sec.PageNum || sec.PageNumDef == nil || sec.PageNumDef.Pos != "top_right" {
		t.Fatalf("unexpected section controls: %+v", sec)
	}
}
