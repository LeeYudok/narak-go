package markdown

import (
	"os"
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

// TestPAE_Sheet_SharedStringAmplification_Spec 는 같은 공유 문자열을 가리키는
// 셀이 많은 통합 문서가 메모리와 출력을 무한히 키우지 않는지 고정한다.
// 100 KB 짜리 poc-shared-strings.xlsx(1 MB 문자열 × 12,000 셀)는 4 GB 를 할당하다
// 메모리 부족으로 죽었다. 통합 문서의 셀 글 합이 예산을 넘으면 나머지 셀을 빼고
// 경고를 남긴다. 예산 안의 셀은 Excel 상한(32,767자)보다 길어도 자르지 않는다.
func TestPAE_Sheet_SharedStringAmplification_Spec(t *testing.T) {
	long := strings.Repeat("가", 40000)
	var rows []model.Row
	for r := 0; r < 50; r++ {
		rows = append(rows, model.Row{{Col: 0, Text: long}, {Col: 1, Text: "x"}})
	}
	budget := &textBudget{left: 1 << 20}
	var out strings.Builder
	if err := writeSheetWithin(&out, model.Sheet{Name: "S", Rows: rows}, nil, budget); err != nil {
		t.Fatalf("writeSheetWithin: %v", err)
	}
	md := out.String()
	if len(md) > 1<<20+64<<10 {
		t.Fatalf("output %d bytes, want about the 1 MiB budget", len(md))
	}
	first := strings.SplitN(md, "\n", 3)[1]
	if got := strings.Count(first, "가"); got != 40000 {
		t.Fatalf("header cell has %d runes, want all 40000", got)
	}
	warnings := strings.Join(budget.warnings(), "\n")
	if !strings.Contains(warnings, "cells left out past the") {
		t.Fatalf("warnings %q lack the left-out count", warnings)
	}
}

// 예산 안의 셀은 그대로 둔다.
func TestPAE_Sheet_TextBudgetKeepsNormalCells_Spec(t *testing.T) {
	b := newTextBudget()
	for _, s := range []string{"", "a", "한글 셀", strings.Repeat("x", 40000)} {
		if got := b.take(s); got != s {
			t.Fatalf("take(%d bytes) changed the text", len(s))
		}
	}
	if w := b.warnings(); len(w) != 0 {
		t.Fatalf("warnings = %v, want none", w)
	}
}

// blankFile 은 큰 출력도 통째로 읽지 않고 공백만 있는지 판단한다.
func TestPAE_BlankOutputCheckStreams_Spec(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name  string
		body  string
		blank bool
	}{
		{"empty", "", true},
		{"spaces", strings.Repeat(" \n\t", 50000), true},
		{"text after a long blank run", strings.Repeat("\n", 100000) + "x", false},
		{"text first", "x" + strings.Repeat(" ", 100000), false},
	}
	for _, tc := range cases {
		path := dir + "/" + strings.ReplaceAll(tc.name, " ", "_") + ".md"
		if err := writeTestFile(path, tc.body); err != nil {
			t.Fatal(err)
		}
		got, err := blankFile(path)
		if err != nil || got != tc.blank {
			t.Fatalf("%s: blankFile = %v, %v; want %v", tc.name, got, err, tc.blank)
		}
	}
}

func writeTestFile(path, body string) error {
	return os.WriteFile(path, []byte(body), 0o644)
}
