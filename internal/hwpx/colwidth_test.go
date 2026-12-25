package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

func tableOf(rows ...[]string) *docir.Table {
	t := &docir.Table{Rows: len(rows), Cols: len(rows[0])}
	for r, row := range rows {
		for c, text := range row {
			t.Cells = append(t.Cells, docir.Cell{Row: r, Col: c, Text: text, RowSpan: 1, ColSpan: 1})
		}
	}
	return t
}

func sumOf(ws []int) int {
	s := 0
	for _, w := range ws {
		s += w
	}
	return s
}

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"1", 1},
		{"편", 2},
		{"Go 1.26", 7},
		{"가나\nabcde", 5},
		{"（１）", 6},
	}
	for _, tt := range tests {
		if got := displayWidth(tt.in); got != tt.want {
			t.Errorf("displayWidth(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestAutoColumnWidths(t *testing.T) {
	const total = 42520
	long := "모듈과 패키지, internal, 대문자 공개 규칙, go vet, 교차 컴파일과 CGO_ENABLED"
	tests := []struct {
		name  string
		table *docir.Table
		check func(t *testing.T, w []int)
	}{
		{"short column stays narrow", tableOf([]string{"편", "다루는 면접 주제"}, []string{"1", long + long}, []string{"24", long}),
			func(t *testing.T, w []int) {
				if w[0] != minColWidth || w[1] != total-minColWidth {
					t.Fatalf("widths %v", w)
				}
			}},
		{"equal content gives equal columns", tableOf([]string{"가", "나", "다"}),
			func(t *testing.T, w []int) {
				if w[0]-w[2] > 2 || w[1] != w[2] {
					t.Fatalf("widths %v", w)
				}
			}},
		{"two long columns share by length", tableOf([]string{"1", long, long + long}),
			func(t *testing.T, w []int) {
				if w[0] != minColWidth || w[1] >= w[2] {
					t.Fatalf("widths %v", w)
				}
			}},
		{"spanning cell does not size a column", &docir.Table{Rows: 2, Cols: 2, Cells: []docir.Cell{
			{Row: 0, Col: 0, ColSpan: 2, Text: long + long}, {Row: 1, Col: 0, Text: "a"}, {Row: 1, Col: 1, Text: "b"}}},
			func(t *testing.T, w []int) {
				if w[0] != w[1] {
					t.Fatalf("widths %v", w)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := autoColumnWidths(tt.table, total)
			if len(w) != tt.table.Cols || sumOf(w) != total {
				t.Fatalf("widths %v sum %d, want %d columns summing to %d", w, sumOf(w), tt.table.Cols, total)
			}
			tt.check(t, w)
		})
	}
}

func TestWriteTable_ContentWidths(t *testing.T) {
	doc := &docir.Document{Sections: []docir.Section{{Blocks: []docir.Block{{Table: tableOf([]string{"편", "주제"}, []string{"1", "모듈과 패키지, internal, 대문자 공개 규칙, go vet"})}}}}}
	out, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	sec := zipEntry(t, out, "Contents/section0.xml")
	// Everything fits, so both columns grow in proportion to their content.
	if !strings.Contains(sec, `<hp:cellSz width="4410" height="2000"/>`) || !strings.Contains(sec, `<hp:cellSz width="38110" height="2000"/>`) {
		t.Fatalf("content-sized widths not written:\n%s", sec)
	}
}
