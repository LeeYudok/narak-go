package markdown

import (
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

func cellRow(cells ...string) model.Row {
	var row model.Row
	for i, s := range cells {
		if s != "" {
			row = append(row, model.Cell{Col: i, Text: s})
		}
	}
	return row
}

// 글이 있는 마지막 열을 넘는 병합도 병합으로 나오고, 글을 되풀이하지 않는다.
func TestPAE_Markdown_MergePastLastText_Spec(t *testing.T) {
	sheet := model.Sheet{
		Rows:   []model.Row{cellRow("제목"), cellRow("가", "나")},
		Merges: []model.MergeRange{{R0: 0, C0: 0, R1: 0, C1: 3}},
	}
	for name, write := range map[string]func(*strings.Builder) error{
		"본문 표": func(b *strings.Builder) error { return writeTableBlock(b, sheet) },
		"시트":   func(b *strings.Builder) error { return writeSheet(b, sheet, nil) },
	} {
		var b strings.Builder
		if err := write(&b); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(b.String(), "제목"); n != 1 || !strings.Contains(b.String(), "colspan") {
			t.Errorf("%s: 제목 %d번\n%s", name, n, b.String())
		}
	}
}

// 문서의 표는 빈 칸이 많아도 하나이고, 글이 없는 표는 쓰지 않는다.
func TestPAE_Markdown_DocumentTableStaysWhole_Spec(t *testing.T) {
	var b strings.Builder
	sheet := model.Sheet{Name: "section0#table1", Rows: []model.Row{cellRow("가", "", "나"), cellRow("", "", ""), cellRow("", "다\n라", "")}}
	if err := writeTableBlock(&b, sheet); err != nil {
		t.Fatal(err)
	}
	if want := "|가||나|\n|---|---|---|\n||||\n||다 라||\n\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
	b.Reset()
	if err := writeTableBlock(&b, model.Sheet{Rows: []model.Row{nil, nil}}); err != nil || b.Len() != 0 {
		t.Errorf("empty table = %q, %v", b.String(), err)
	}
}
