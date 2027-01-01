package pdf

import (
	"fmt"
	"strings"
	"testing"
)

// tableRow 는 왼쪽 자리 xs 에 글을 하나씩 놓은 줄이다. 빈 글은 놓지 않는다.
func tableRow(y float64, xs []float64, texts ...string) []TextRun {
	var runs []TextRun
	for i, text := range texts {
		if text != "" {
			runs = append(runs, at(text, xs[i], y, 10))
		}
	}
	return runs
}

func joinRuns(rows ...[]TextRun) []TextRun {
	var runs []TextRun
	for _, row := range rows {
		runs = append(runs, row...)
	}
	return runs
}

// 머리글의 모양 때문에 본문의 열이 합쳐지거나 머리글이 표 밖으로 나오지 않는다.
func TestPAE_PDF_TableHeader_Spec(t *testing.T) {
	xs := []float64{50, 200, 260, 320, 380}
	body := joinRuns(
		tableRow(660, xs, "alpha", "1.0", "2.0", "3.0", "4.0"),
		tableRow(640, xs, "beta", "1.5", "2.5", "3.5", "4.5"),
		tableRow(620, xs, "gamma", "1.7", "2.7", "3.7", "4.7"),
	)
	const rows = "|alpha|1.0|2.0|3.0|4.0|\n|beta|1.5|2.5|3.5|4.5|\n|gamma|1.7|2.7|3.7|4.7|\n"
	const rule = "|---|---|---|---|---|\n"
	cases := []struct {
		name   string
		header []TextRun
		want   string
	}{
		{"a cell over two columns", joinRuns(
			tableRow(700, []float64{50, 205, 320}, "Name", "Development", "Evaluation"),
			tableRow(680, xs, "", "EM", "F1", "EM", "F1"),
		), "|Name|Development||Evaluation||\n" + rule + "||EM|F1|EM|F1|\n" + rows},
		{"a header in two close lines", joinRuns(
			tableRow(692, []float64{50, 205, 320}, "Name", "Development", "Evaluation"),
			tableRow(680, xs, "", "EM", "F1", "EM", "F1"),
		), "|Name|Development EM|F1|Evaluation EM|F1|\n" + rule + rows},
		{"words closer than columns", tableRow(680, []float64{50, 190, 242, 304, 366}, "Name", "Accuracy", "Precision", "Recalling", "Measure"),
			"|Name|Accuracy|Precision|Recalling|Measure|\n" + rule + rows},
		{"a sentence above the table", []TextRun{at("The table below lists every measured value of the three models.", 50, 680, 10)},
			"The table below lists every measured value of the three models.\n|alpha|1.0|2.0|3.0|4.0|\n" + rule + strings.SplitN(rows, "\n", 2)[1]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantText(t, pageMarkdown(append(tc.header, body...)), tc.want)
		})
	}
}

// 열 사이가 좁은 숫자 표도 줄마다 자리가 맞으면 열로 나눈다.
func TestPAE_PDF_CloseValues_Spec(t *testing.T) {
	xs := []float64{50, 200, 226, 252}
	got := pageMarkdown(joinRuns(
		tableRow(680, xs, "Model", "EM", "F1", "PPL"),
		tableRow(660, xs, "alpha", "81.2", "87.9", "10.1"),
		tableRow(640, xs, "beta", "80.8", "88.5", "11.4"),
		tableRow(620, xs, "gamma", "84.2", "91.1", "12.7"),
	))
	wantText(t, got, "|Model|EM|F1|PPL|\n|---|---|---|---|\n|alpha|81.2|87.9|10.1|\n|beta|80.8|88.5|11.4|\n|gamma|84.2|91.1|12.7|\n")
}

// 본문의 긴 칸은 다음 열의 자리를 넘어도 띄어쓰기에서 나누지 않는다.
func TestPAE_PDF_WideBodyCell_Spec(t *testing.T) {
	xs := []float64{50, 200, 300}
	got := pageMarkdown(joinRuns(
		tableRow(680, xs, "Name", "Old", "New"),
		tableRow(660, xs, "a name that is longer than its column", "", "7"),
		tableRow(640, xs, "beta", "3", "4"), tableRow(620, xs, "gamma", "5", "6"), tableRow(600, xs, "delta", "7", "8"),
		tableRow(580, xs, "eta", "7", "8"), tableRow(560, xs, "iota", "7", "8"), tableRow(540, xs, "zeta", "7", "8"),
	))
	if !strings.Contains(got, "|a name that is longer than its column||7|\n") {
		t.Errorf("the long cell was split:\n%s", got)
	}
}

// 값이 거의 없는 기록 양식에서 이웃한 빈 열은 저마다 열이다.
func TestPAE_PDF_RecordForm_Spec(t *testing.T) {
	rows := [][]string{{"번호", "", "이름", "서명"}, {"", "1월", "", ""}, {"", "2월", "", ""}, {"", "3월", "", ""}}
	want := fmt.Sprint(rows)
	if got := fmt.Sprint(mergeSplitColumns(rows)); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// 그래프의 눈금과 범례는 표가 아니다. 숫자가 등차여도 표는 표다.
func TestPAE_PDF_ChartText_Spec(t *testing.T) {
	ticks := []float64{100, 150, 200, 250, 300}
	chart := joinRuns(
		tableRow(700, []float64{80, 220}, "20", "plain model"),
		tableRow(680, []float64{80, 220}, "15", "deep model"),
		tableRow(660, []float64{80}, "10"),
		tableRow(640, []float64{80}, "5"),
		tableRow(625, ticks, "0", "10", "20", "30", "40"),
	)
	if got := pageMarkdown(chart); strings.Contains(got, "|") || !strings.Contains(got, "0 10 20 30 40") {
		t.Errorf("chart text became a table:\n%s", got)
	}
	table := joinRuns(
		tableRow(700, append([]float64{40}, ticks...), "Year", "2019", "2020", "2021", "2022", "2023"),
		tableRow(680, append([]float64{40}, ticks...), "East", "7", "9", "4", "6", "2"),
		tableRow(660, append([]float64{40}, ticks...), "Total", "10", "20", "30", "40", "50"),
	)
	if got := pageMarkdown(table); strings.Count(got, "|\n") != 4 {
		t.Errorf("a real table was lost:\n%s", got)
	}
}

// 눈금선을 그은 그래프도 격자 표가 아니다.
func TestPAE_PDF_ChartGrid_Spec(t *testing.T) {
	content := ruled([]int{100, 150, 200, 250, 300, 350}, []int{710, 690, 670, 650, 620}) +
		show("20", 104, 700) + show("curve", 220, 700) + show("10", 104, 680) + show("0", 104, 660) +
		show("1", 104, 630) + show("2", 154, 630) + show("3", 204, 630) + show("4", 254, 630) + show("5", 304, 630)
	if got := pageOf(drawn(content, nil)); strings.Contains(got, "|") {
		t.Errorf("chart grid became a table:\n%s", got)
	}
}

// 폭이 같은 두 표가 가로선 하나를 나눠 써도 표마다 열을 따로 나눈다.
func TestPAE_PDF_StackedTables_Spec(t *testing.T) {
	content := ""
	for _, y := range []int{710, 690, 650, 630, 590} {
		content += fmt.Sprintf("100 %d m 420 %d l S\n", y, y)
	}
	row := func(y int, xs []int, texts ...string) {
		for i, text := range texts {
			content += show(text, xs[i], y)
		}
	}
	first, second := []int{105, 200, 260, 320}, []int{105, 170, 230, 290, 350}
	row(696, first, "Task", "BoolQ", "COPA", "RTE")
	row(676, first, "human", "89.0", "91.0", "94.8")
	row(660, first, "model", "69.0", "77.4", "70.6")
	row(636, second, "Task", "WiC", "WSC", "Multi", "ReCoRD")
	row(616, second, "human", "76.1", "93.8", "62.3", "92.5")
	row(600, second, "model", "69.6", "64.6", "24.1", "71.3")
	wantText(t, pageOf(drawn(content, nil)), "|Task|BoolQ|COPA|RTE|\n|---|---|---|---|\n|human|89.0|91.0|94.8|\n|model|69.0|77.4|70.6|\n\n"+
		"|Task|WiC|WSC|Multi|ReCoRD|\n|---|---|---|---|---|\n|human|76.1|93.8|62.3|92.5|\n|model|69.6|64.6|24.1|71.3|\n")
}
