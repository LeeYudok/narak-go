package pdf

import (
	"fmt"
	"strings"
	"testing"
)

// ruled 는 xs·ys 자리에 격자를 선으로 그린다.
func ruled(xs, ys []int) string {
	var sb strings.Builder
	for _, x := range xs {
		fmt.Fprintf(&sb, "%d %d m %d %d l S\n", x, ys[0], x, ys[len(ys)-1])
	}
	for _, y := range ys {
		fmt.Fprintf(&sb, "%d %d m %d %d l S\n", xs[0], y, xs[len(xs)-1], y)
	}
	return sb.String()
}

func TestPAE_PDF_RuledTable_Spec(t *testing.T) {
	xs, ys := []int{100, 200, 300}, []int{700, 670, 640}
	words := show("Name", 105, 680) + show("Count", 205, 680) + show("Apple", 105, 650) + show("3", 205, 650)
	simple := "|Name|Count|\n|---|---|\n|Apple|3|\n"
	rects := ""
	for _, y := range []int{640, 670} {
		for _, x := range []int{100, 200} {
			rects += fmt.Sprintf("%d %d 100 30 re ", x, y)
		}
	}
	cases := []struct{ name, content, want string }{
		{"lines", ruled(xs, ys) + words, simple},
		{"stroked rectangles", rects + "S\n" + words, simple},
		{"filled cells", rects + "f\n" + words, simple},
		{"thin filled bars", "100 700 200 0.5 re 100 670 200 0.5 re 100 640 200 0.5 re 100 640 0.5 60 re 200 640 0.5 60 re 300 640 0.5 60 re f\n" + words, simple},
		{"no outer verticals", "100 700 m 300 700 l S 100 670 m 300 670 l S 100 640 m 300 640 l S 200 640 m 200 700 l S\n" + words, simple},
		{"clip path draws nothing", rects + "W n\n" + show("only text", 105, 680), "only text\n"},
		{"wrapped cell", ruled(xs, ys) + show("Name", 105, 680) + show("Count", 205, 680) + show("Green", 105, 658) + show("apple", 105, 646) + show("3", 205, 650), "|Name|Count|\n|---|---|\n|Green apple|3|\n"},
		{"pipe is escaped", ruled(xs, ys) + show("a|b", 105, 680) + show("c", 205, 680) + show("d", 105, 650) + show("e", 205, 650), "|a\\|b|c|\n|---|---|\n|d|e|\n"},
		{"text around the table", ruled(xs, ys) + words + show("before", 100, 730) + show("after", 100, 610), "before\n" + simple + "after\n"},
		{"single box is not a table", ruled([]int{100, 300}, []int{700, 640}) + show("note", 105, 680) + show("text", 105, 650), "note\ntext\n"},
		{"empty grid is not a table", ruled(xs, ys) + show("alone", 105, 680), "alone\n"},
		{"single column list", ruled([]int{100, 300}, []int{700, 670, 640, 610}) + show("one", 105, 680) + show("two", 105, 650) + show("three", 105, 620), "|one|\n|---|\n|two|\n|three|\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantText(t, pageOf(drawn(tc.content, nil)), tc.want) })
	}
}

// 괘선이 없는 쪽은 병합된 칸이다. 글은 첫 칸에 두고 나머지는 비운다.
func TestPAE_PDF_RuledMerge_Spec(t *testing.T) {
	frame := ruled([]int{100, 400}, []int{700, 610}) +
		"200 670 m 400 670 l S 100 640 m 400 640 l S 200 610 m 200 700 l S 300 610 m 300 670 l S\n"
	content := frame + show("Item", 105, 665) + show("Result", 205, 680) + show("Before", 205, 650) + show("After", 305, 650) +
		show("Rate", 105, 620) + show("10", 205, 620) + show("20", 305, 620)
	wantText(t, pageOf(drawn(content, nil)), "|Item|Result||\n|---|---|---|\n||Before|After|\n|Rate|10|20|\n")
}

// 가로선 없이 쌓아 둔 행은 줄의 높이가 맞을 때 나눈다.
func TestPAE_PDF_StackedRows_Spec(t *testing.T) {
	frame := ruled([]int{100, 200, 300, 400}, []int{700, 670, 590})
	head := show("No", 105, 680) + show("Party", 205, 680) + show("Votes", 305, 680)
	column := func(x int, texts ...string) string {
		s := ""
		for i, text := range texts {
			if text != "" {
				s += show(text, x, 655-i*20)
			}
		}
		return s
	}
	header := "|No|Party|Votes|\n|---|---|---|\n"
	t.Run("rows", func(t *testing.T) {
		got := pageOf(drawn(frame+head+column(105, "1", "2", "3")+column(205, "A", "B", "C")+column(305, "10", "20", "30"), nil))
		wantText(t, got, header+"|1|A|10|\n|2|B|20|\n|3|C|30|\n")
	})
	t.Run("wrapped text stays one row", func(t *testing.T) {
		wrapped := ""
		for i := range 3 {
			for c, w := range []string{"a", "b", "c"} {
				wrapped += show(fmt.Sprintf("%s%d", w, i), 105+c*100, 655-i*12)
			}
		}
		wantText(t, pageOf(drawn(frame+head+wrapped, nil)), header+"|a0 a1 a2|b0 b1 b2|c0 c1 c2|\n")
	})
}

// 한 줄 걸러 칠한 표는 칠하지 않은 행까지 한 표다. 선 바로 위의 열 제목도 표에 넣는다.
func TestPAE_PDF_OpenRows_Spec(t *testing.T) {
	row := func(y int, a, b, c string) string { return show(a, 105, y) + show(b, 205, y) + show(c, 305, y) }
	t.Run("banded fills", func(t *testing.T) {
		fills := ""
		for _, y := range []int{675, 655, 615} {
			for _, x := range []int{100, 200, 300} {
				fills += fmt.Sprintf("%d %d 100 20 re ", x, y)
			}
		}
		content := fills + "f\n" + row(680, "Name", "Old", "New") + row(660, "A", "1", "2") + row(640, "B", "3", "4") + row(620, "C", "5", "6") + row(600, "D", "7", "8")
		wantText(t, pageOf(drawn(content, nil)), "|Name|Old|New|\n|---|---|---|\n|A|1|2|\n|B|3|4|\n|C|5|6|\n|D|7|8|\n")
	})
	t.Run("header above the first line", func(t *testing.T) {
		content := ruled([]int{100, 200, 300, 400}, []int{700, 670, 640}) + show("Old", 205, 706) + show("New", 305, 706) +
			row(680, "A", "1", "2") + row(650, "B", "3", "4")
		wantText(t, pageOf(drawn(content, nil)), "||Old|New|\n|---|---|---|\n|A|1|2|\n|B|3|4|\n")
	})
}

// 세로선 없이 위아래 가로선만 있는 표다.
func TestPAE_PDF_BandedTable_Spec(t *testing.T) {
	lines := func(ys ...int) string {
		s := ""
		for _, y := range ys {
			s += fmt.Sprintf("100 %d m 300 %d l S\n", y, y)
		}
		return s
	}
	t.Run("close columns", func(t *testing.T) {
		content := lines(700, 680, 640) + show("Model", 105, 686) + show("Size", 140, 686) + show("small", 105, 666) + show("7B", 140, 666) + show("large", 105, 650) + show("70B", 140, 650)
		wantText(t, pageOf(drawn(content, nil)), "|Model|Size|\n|---|---|\n|small|7B|\n|large|70B|\n")
	})
	t.Run("record form with empty columns", func(t *testing.T) {
		content := lines(700, 680, 640) + show("Cation", 105, 686) + show("Rate", 200, 686) + show("Na", 105, 666) + show("Ca", 105, 650)
		wantText(t, pageOf(drawn(content, nil)), "|Cation|Rate|\n|---|---|\n|Na||\n|Ca||\n")
	})
	t.Run("prose between two lines", func(t *testing.T) {
		content := lines(700, 640) + show("some running text", 105, 680) + show("that is not a table", 105, 666)
		wantText(t, pageOf(drawn(content, nil)), "some running text\nthat is not a table\n")
	})
}

// 선이 아주 많은 도면에서도 멈추지 않고 글을 뽑는다.
func TestPAE_PDF_ManyRules_Spec(t *testing.T) {
	var sb strings.Builder
	for i := range 2 * maxRules {
		fmt.Fprintf(&sb, "%d %d m %d %d l S\n", i%500, i%700, i%500+20, i%700)
		fmt.Fprintf(&sb, "%d %d m %d %d l S\n", i%500, i%700, i%500, i%700+20)
	}
	text := drawn(sb.String()+show("drawing", 100, 100), nil)
	if n := len(text.rules.horizontal) + len(text.rules.vertical); n > maxRules {
		t.Errorf("rules = %d, want at most %d", n, maxRules)
	}
	if got := pageOf(text); !strings.Contains(got, "drawing") {
		t.Errorf("text lost: %q", got)
	}
}

// 수량만 있는 칸은 둘만 높이가 맞아도 쌓인 행의 자리를 알려 준다. 긴 이름은 두 줄일 수 있다.
func TestPAE_PDF_StackedAmounts_Spec(t *testing.T) {
	content := ruled([]int{100, 200, 300, 400}, []int{700, 670, 570}) +
		show("No", 105, 680) + show("Name", 205, 680) + show("Count", 305, 680)
	for i, name := range []string{"Union", "Women", "COMFREL"} {
		content += show(fmt.Sprint(i+1), 105, 655-i*30) + show(name, 205, 655-i*30) + show(fmt.Sprintf("%d,266", i+1), 305, 655-i*30)
	}
	content += show("of Youth", 205, 643)
	wantText(t, pageOf(drawn(content, nil)), "|No|Name|Count|\n|---|---|---|\n|1|Union of Youth|1,266|\n|2|Women|2,266|\n|3|COMFREL|3,266|\n")
}

// 한 줄 걸러 칠한 표에서 칠하지 않은 행도 칠한 행의 열로 나눈다.
func TestPAE_PDF_StripedRows_Spec(t *testing.T) {
	content := ""
	for i, row := range [][3]string{{"PORT", "Foreign", "Domestic"}, {"MANILA", "2454", "6,125"}, {"CEBU", "1138", "79,500"}, {"SUBIC", "313", "136"}, {"DAVAO", "750", "17,807"}} {
		y := 700 - i*15
		if i%2 == 0 {
			content += fmt.Sprintf("100 %d 80 15 re f 180 %d 50 15 re f 230 %d 60 15 re f\n", y, y, y)
		}
		content += show(row[0], 105, y+4) + show(row[1], 185, y+4) + show(row[2], 235, y+4)
	}
	wantText(t, pageOf(drawn(content, nil)), "|PORT|Foreign|Domestic|\n|---|---|---|\n|MANILA|2454|6,125|\n|CEBU|1138|79,500|\n|SUBIC|313|136|\n|DAVAO|750|17,807|\n")
}

func TestPAE_PDF_SplitColumns_Spec(t *testing.T) {
	cases := []struct {
		name       string
		rows, want [][]string
	}{
		{"머리글만 옆 열에 있다", [][]string{{"", "이름", "값"}, {"1", "", "8"}, {"2", "", "6"}}, [][]string{{"이름", "값"}, {"1", "8"}, {"2", "6"}}},
		{"머리글이 둘 다 있다", [][]string{{"예", "아니오", "값"}, {"O", "", "8"}, {"", "O", "6"}}, [][]string{{"예", "아니오", "값"}, {"O", "", "8"}, {"", "O", "6"}}},
		{"거의 빈 열", [][]string{{"이름", "", "값"}, {"", "", "8"}, {"", "비고", "6"}, {"", "", "7"}}, [][]string{{"이름", "", "값"}, {"", "", "8"}, {"", "비고", "6"}, {"", "", "7"}}},
		{"두 열뿐이다", [][]string{{"", "이름"}, {"1", ""}, {"2", ""}}, [][]string{{"", "이름"}, {"1", ""}, {"2", ""}}},
	}
	for _, tc := range cases {
		if got := mergeSplitColumns(tc.rows); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func BenchmarkBandedPage(b *testing.B) {
	for _, x := range []float64{20, 400} {
		b.Run(fmt.Sprintf("textX%.0f", x), func(b *testing.B) {
			var rules []ruleLine
			var runs []TextRun
			for i := 0; i <= 60; i++ {
				y := float64(i * 12)
				rules = append(rules, ruleLine{y, 0, 300})
				for j := 0; j < 3; j++ {
					left := x + float64(j*90)
					runs = append(runs, TextRun{X: left, End: left + 15, Y: y + 2, Size: 9, Text: "100"})
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				placeBanded(runs, rules)
			}
		})
	}
}
