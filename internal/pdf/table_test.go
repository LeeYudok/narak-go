package pdf

import (
	"strconv"
	"strings"
	"testing"
)

// TestPageMarkdownTable 은 3열 표 입력을 마크다운 표로 만드는지 검증한다.
// 열 시작 x 가 100/200/300 인 합성 텍스트 런(셀 내부 글리프는 촘촘, 셀 간격은 큼)
// 을 넣고, 병합된 헤더가 열 경계에서 쪼개지고 각 행이 열별로 정렬되는지 확인한다.
func TestPageMarkdownTable(t *testing.T) {
	run := func(text string, x, y float64) TextRun { return TextRun{Text: text, X: x, Y: y, Size: 10} }
	runs := []TextRun{
		// header: 구분 | 1분기 | 2분기
		run("구", 100, 600), run("분", 104, 600),
		run("1분", 200, 600), run("기", 204, 600),
		run("2분", 300, 600), run("기", 304, 600),
		// data1: 120 | 135
		run("12", 200, 580), run("0", 204, 580),
		run("13", 300, 580), run("5", 304, 580),
		// data2: 수신 | 300 | 310
		run("수", 100, 560), run("신", 104, 560),
		run("30", 200, 560), run("0", 204, 560),
		run("31", 300, 560), run("0", 304, 560),
	}
	md := pageMarkdown(runs)
	lines := strings.Split(strings.TrimSuffix(md, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("표 4줄(헤더+구분선+2행) 예상, got %d:\n%s", len(lines), md)
	}
	for _, want := range []string{"|구분|1분기|2분기|", "|---|---|---|", "||120|135|", "|수신|300|310|"} {
		if !strings.Contains(md, want) {
			t.Errorf("기대 문자열 없음 %q:\n%s", want, md)
		}
	}
}

func TestPAE_PDF_TableDetection_Spec(t *testing.T) {
	run := func(text string, x, y float64) TextRun { return TextRun{Text: text, X: x, Y: y, Size: 10} }

	t.Run("prose and numbered lists", func(t *testing.T) {
		runs := []TextRun{
			run("오토데스", 100, 600), run("크", 140, 600), run("교", 155, 600), run("육", 165, 600), run("용", 175, 600),
			run("소프트웨", 100, 580), run("어", 140, 580), run("설", 155, 580), run("명", 165, 580), run("서", 175, 580),
			run("1.", 100, 560), run("첫째 항목", 150, 560),
			run("2.", 100, 540), run("둘째 항목", 150, 540),
			run("1)", 100, 520), run("첫째 항목", 150, 520),
			run("2)", 100, 500), run("둘째 항목", 150, 500),
			run("a.", 100, 480), run("First item", 150, 480),
			run("b)", 100, 460), run("Second item", 150, 460),
		}
		want := "오토데스크 교육용\n소프트웨어 설명서\n1. 첫째 항목\n2. 둘째 항목\n1) 첫째 항목\n2) 둘째 항목\na. First item\nb) Second item\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("continuation in the interior columns", func(t *testing.T) {
		runs := []TextRun{
			run("Name", 100, 600), run("Accuracy", 200, 600), run("Time", 274, 600),
			run("A", 100, 580), run("95%", 200, 580), run("90 sec", 274, 580),
			run("(98.31%, n=3)", 197, 560), run("(120 sec, n=3)", 271, 560),
			run("B", 100, 540), run("90%", 200, 540), run("100 sec", 270, 540),
			run("C", 100, 520), run("91%", 200, 520), run("110 sec", 274, 520),
		}
		want := "|Name|Accuracy|Time|\n|---|---|---|\n|A|95%|90 sec|\n||(98.31%, n=3)|(120 sec, n=3)|\n|B|90%|100 sec|\n|C|91%|110 sec|\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("one internal cell in a data row", func(t *testing.T) {
		runs := []TextRun{
			run("Na", 100, 600), run("me", 104, 600), run("Cou", 200, 600), run("nt", 204, 600),
			run("10", 200, 580),
			run("To", 100, 560), run("tal", 104, 560), run("2", 200, 560), run("0", 204, 560),
		}
		want := "|Name|Count|\n|---|---|\n||10|\n|Total|20|\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("wide table with repeated word positions", func(t *testing.T) {
		var runs []TextRun
		var words []string
		for i := range 42 {
			word := "w" + strconv.Itoa(100+i)
			words = append(words, word)
			for _, y := range []float64{600, 580} {
				x := 100 + float64(i)*25
				runs = append(runs, run(word[:1], x, y), run(word[1:2], x+5, y), run(word[2:], x+10, y))
			}
		}
		runs = append(runs, run("Header", 1200, 600), run("Value", 1201, 580))
		left := strings.Join(words, " ")
		want := "|" + left + "|Header|\n|---|---|\n|" + left + "|Value|\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("closely spaced columns", func(t *testing.T) {
		runs := []TextRun{
			run("A", 100, 600), run("1", 104, 600), run("B", 125, 600), run("2", 129, 600),
			run("C", 100, 580), run("3", 104, 580), run("D", 125, 580), run("4", 129, 580),
		}
		want := "|A1|B2|\n|---|---|\n|C3|D4|\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("genuine 42-column table", func(t *testing.T) {
		var runs []TextRun
		var values []string
		for i := range 42 {
			value := strconv.Itoa(i + 1)
			values = append(values, value)
			x := 100 + float64(i)*35
			runs = append(runs, run(value, x, 600), run(value, x, 580))
		}
		row := "|" + strings.Join(values, "|") + "|\n"
		want := row + "|" + strings.Repeat("---|", 42) + "\n" + row
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("separate tables and nearby prose", func(t *testing.T) {
		runs := []TextRun{
			run("Before the table", 100, 620),
			run("Name", 100, 600), run("Count", 200, 600),
			run("A", 100, 580), run("10", 200, 580),
			run("Between the tables", 100, 560),
			run("Day", 100, 540), run("Rate", 300, 540),
			run("Monday", 100, 520), run("20", 300, 520),
			run("After the table", 100, 500),
		}
		want := "Before the table\n|Name|Count|\n|---|---|\n|A|10|\nBetween the tables\n|Day|Rate|\n|---|---|\n|Monday|20|\nAfter the table\n"
		if got := pageMarkdown(runs); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
