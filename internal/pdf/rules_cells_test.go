package pdf

import (
	"fmt"
	"strings"
	"testing"
)

// stroke 는 가로선 하나를 그린다.
func stroke(x0, x1, y int) string { return fmt.Sprintf("%d %d m %d %d l S\n", x0, y, x1, y) }

// stack 은 줄을 같은 간격으로 쌓아 쓰고, 칸에 남아야 할 줄들을 돌려준다.
func stack(name string, x, top, pitch, n int) (string, []string) {
	var drawn strings.Builder
	lines := make([]string, n)
	for i := range n {
		lines[i] = fmt.Sprintf("%s%d", name, i)
		drawn.WriteString(show(lines[i], x, top-i*pitch))
	}
	return drawn.String(), lines
}

// 칸 안에서 한 줄을 강조하려고 그은 선은 행을 나누지 않는다. 칸의 줄은 줄바꿈으로 남는다.
func TestPAE_PDF_MarkedCells_Spec(t *testing.T) {
	frame := ruled([]int{100, 200, 300}, []int{700, 580, 460})
	a, as := stack("a", 105, 685, 12, 9)
	b, bs := stack("b", 205, 685, 12, 9)
	c, cs := stack("c", 105, 565, 12, 9)
	d, ds := stack("d", 205, 565, 12, 9)
	cells := a + b + c + d
	row := func(x, y []string) string {
		return "|" + strings.Join(x, "<br>") + "|" + strings.Join(y, "<br>") + "|\n"
	}
	want := row(as, bs) + "|---|---|\n" + row(cs, ds)
	t.Run("one cell", func(t *testing.T) {
		wantText(t, pageOf(drawn(frame+cells+stroke(200, 300, 646), nil)), want)
	})
	t.Run("different heights", func(t *testing.T) {
		marks := stroke(200, 300, 646) + stroke(100, 200, 622) + stroke(200, 300, 526)
		wantText(t, pageOf(drawn(frame+cells+marks, nil)), want)
	})
	t.Run("underline inside a cell", func(t *testing.T) {
		wantText(t, pageOf(drawn(frame+cells+stroke(200, 300, 646)+stroke(110, 150, 634), nil)), want)
	})
}

// 강조선과 닮은 행 경계는 지우지 않는다.
func TestPAE_PDF_RowBorders_Spec(t *testing.T) {
	t.Run("heading above a list", func(t *testing.T) {
		left, as := stack("a", 105, 685, 12, 9)
		right, bs := stack("b", 205, 685, 12, 9)
		got := pageOf(drawn(ruled([]int{100, 200, 300}, []int{700, 580})+left+right+stroke(200, 300, 682)+stroke(100, 200, 646), nil))
		wantText(t, got, "|"+strings.Join(as, "<br>")+"|b0|\n|---|---|\n||"+strings.Join(bs[1:], "<br>")+"|\n")
	})
	t.Run("box inside a box", func(t *testing.T) {
		box := ruled([]int{100, 300}, []int{700, 540}) + ruled([]int{120, 280}, []int{658, 646, 540})
		text, lines := stack("b", 125, 685, 12, 12)
		wantText(t, pageOf(drawn(box+text, nil)), "|b0 b1 b2||\n|---|---|\n||b3|\n||"+strings.Join(lines[4:], "<br>")+"|\n")
	})
	t.Run("border broken by a gutter", func(t *testing.T) {
		box := ruled([]int{100, 200}, []int{700, 640, 580}) + ruled([]int{210, 300}, []int{700, 640, 580}) +
			stroke(200, 210, 700) + stroke(200, 210, 580)
		right, _ := stack("b", 215, 688, 12, 9)
		got := pageOf(drawn(box+show("North", 105, 670)+show("South", 105, 610)+right, nil))
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, "South") && !strings.Contains(line, "b8") {
				t.Errorf("둘째 행의 글이 윗행으로 갔다:\n%s", got)
			}
		}
	})
}

// 테두리를 맞대고 쌓은 두 표는 열이 다르면 따로 쓴다.
func TestPAE_PDF_AdjoiningTables_Spec(t *testing.T) {
	upper := ruled([]int{100, 180, 300}, []int{700, 680, 660}) + show("A", 105, 686) + show("B", 185, 686) + show("C", 105, 666) + show("D", 185, 666)
	lower := ruled([]int{100, 150, 240, 300}, []int{657, 637, 617}) + show("1", 105, 643) + show("2", 155, 643) + show("3", 245, 643) +
		show("4", 105, 623) + show("5", 155, 623) + show("6", 245, 623)
	wantText(t, pageOf(drawn(upper+lower, nil)), "|A|B|\n|---|---|\n|C|D|\n\n|1|2|3|\n|---|---|---|\n|4|5|6|\n")
}

// 자리가 남는데 바꾼 줄은 항목이므로 줄바꿈을 남기고, 넘쳐서 바뀐 줄은 잇는다.
func TestPAE_PDF_CellLines_Spec(t *testing.T) {
	frame := ruled([]int{100, 200, 400}, []int{700, 600, 570}) + show("Name", 105, 650) + show("Sum", 105, 580) + show("4", 205, 580)
	page := func(lines ...string) string {
		s := frame
		for i, line := range lines {
			s += show(line, 205, 685-i*14)
		}
		return pageOf(drawn(s, nil))
	}
	wantText(t, page("one", "two", "three", "four"), "|Name|one<br>two<br>three<br>four|\n|---|---|\n|Sum|4|\n")
	long := strings.Repeat("word ", 7) + "words"
	wantText(t, page(long, long, long, "end"), "|Name|"+strings.Join([]string{long, long, long, "end"}, " ")+"|\n|---|---|\n|Sum|4|\n")
}

// 자간을 좁혀 여백이 좁아도 공백 글자가 있으면 띄어 쓴다. 공백 글자가 없으면 붙여 쓴다.
func TestPAE_PDF_TightSpacing_Spec(t *testing.T) {
	// 글자 폭은 5, 자간 -2 에 공백을 더하면 글자 사이 여백은 1 이다.
	tight := func(sep string) string {
		return "BT /F1 10 Tf -2 Tc 1 0 0 1 100 700 Tm (9) Tj (" + sep + ") Tj (10) Tj ET\n"
	}
	wantText(t, pageOf(drawn(tight(" "), nil)), "9 10\n")
	wantText(t, pageOf(drawn(tight(""), nil)), "910\n")
}

// 칸을 넘친 글은 옆 칸에 나누지 않는다.
func TestPAE_PDF_OverflowingCell_Spec(t *testing.T) {
	frame := ruled([]int{100, 200, 300}, []int{700, 670, 640})
	content := frame + show("x", 105, 680) + show("y", 205, 655)
	for i, c := range "overflow()" {
		content += show(string(c), 158+i*5, 650)
	}
	content = strings.ReplaceAll(content, "(()", "(\\()")
	content = strings.ReplaceAll(content, "())", "(\\))")
	got := pageOf(drawn(content+show("z", 205, 680), nil))
	wantText(t, got, "|x|z|\n|---|---|\n|overflow()|y|\n")
}

// 둘째 표가 첫 표의 테두리에서 떨어져 시작하면 바깥 테두리가 이어져도 다른 표다.
func TestPAE_PDF_DetachedTable_Spec(t *testing.T) {
	upper := ruled([]int{100, 180, 300}, []int{700, 680, 660}) + show("A", 105, 686) + show("B", 185, 686) + show("C", 105, 666) + show("D", 185, 666)
	lower := ruled([]int{100, 150}, []int{656, 617}) + ruled([]int{150, 240, 300}, []int{654, 637, 617}) +
		show("1", 105, 630) + show("2", 155, 642) + show("3", 245, 642) + show("5", 155, 623) + show("6", 245, 623)
	wantText(t, pageOf(drawn(upper+lower, nil)), "|A|B|\n|---|---|\n|C|D|\n\n|1|2|3|\n|---|---|---|\n||5|6|\n")
}

// 큰 글자를 고르게 벌려 쓴 제목은 아래 줄의 열에 나눠 담지 않는다.
func TestPAE_PDF_SpreadTitle_Spec(t *testing.T) {
	word := func(text string, x float64) cell { return cell{x: x, end: x + 20, text: text} }
	title := []cell{word("증", 100), word("명", 130), word("서", 160), word("류", 190)}
	uneven := []cell{word("증", 100), word("명", 130), word("서", 165), word("류", 190)}
	apart := []cell{word("월", 100), word("화", 150), word("수", 200), word("목", 250)}
	latin := []cell{word("A", 100), word("B", 130), word("C", 160), word("D", 190)}
	for _, c := range []struct {
		name  string
		cells []cell
		size  float64
		want  bool
	}{
		{"title", title, 20, true},
		{"small text", title, 10, false},
		{"too few letters", title[:3], 20, false},
		{"uneven gaps", uneven, 20, false},
		{"one letter columns", apart, 20, false},
		{"latin letters", latin, 20, false},
	} {
		if got := isSpreadTitle(c.cells, c.size); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// 표 폭에 못 미쳐 나란히 끝난 가로선도 행을 나눈다. 선이 끝난 자리의 오른쪽은 다른 칸이다.
func TestPAE_PDF_OpenRowEnds_Spec(t *testing.T) {
	frame := "150 700 m 150 640 l S\n" + stroke(100, 250, 700) + stroke(100, 250, 680) + stroke(100, 250, 660) + stroke(100, 400, 640)
	words := show("dept", 105, 686) + show("tax", 155, 686) + show("name", 105, 666) + show("Park", 155, 666) +
		show("tel", 105, 646) + show("000", 155, 646) + show("Office", 340, 666)
	wantText(t, pageOf(drawn(frame+words, nil)), "|dept|tax|Office|\n|---|---|---|\n|name|Park||\n|tel|000||\n")
}

// 제목 줄만 적힌 빈 서식도 표다. 병합된 첫 칸의 글은 제목 줄에 둔다.
func TestPAE_PDF_BlankForm_Spec(t *testing.T) {
	label := show("Arrears", 105, 676) + show("(won)", 105, 662)
	heads := show("Year", 205, 706) + show("Item", 305, 706)
	form := "200 720 m 200 620 l S\n300 720 m 300 620 l S\n" + stroke(100, 400, 720) + stroke(200, 400, 700) + stroke(200, 400, 680) +
		stroke(200, 400, 660) + stroke(200, 400, 640) + stroke(100, 400, 620)
	wantText(t, pageOf(drawn(form+label+heads, nil)), "|Arrears (won)|Year|Item|\n|---|---|---|\n")

	row := "200 720 m 200 660 l S\n"
	purpose := show("Purpose", 105, 686) + show("[ ] Payment", 205, 704) + show("[ ] Moving", 205, 686) + show("[ ] Other", 205, 668)
	borders := stroke(100, 400, 720) + stroke(100, 400, 660)
	wantText(t, pageOf(drawn(row+borders+purpose, nil)), "|Purpose|[ ] Payment [ ] Moving [ ] Other|\n|---|---|\n")
}

// 칸처럼 생겼어도 홀로 한 행짜리 표가 될 수 없는 것들이다.
func TestPAE_PDF_NotOneRowTable_Spec(t *testing.T) {
	one := ruled([]int{100, 200, 300}, []int{700, 680})
	words := show("left", 105, 686) + show("right", 205, 686)
	hasRow := func(content string) bool { return strings.Contains(pageOf(drawn(content, nil)), "|---|") }
	cases := []struct {
		name, content string
		table         bool
	}{
		{"complete border", one + words, true},
		{"no upper border", "200 700 m 200 680 l S\n" + stroke(100, 300, 680) + words, false},
		{"text beside it", one + words + show("label", 40, 686), false},
		{"rule through a word", one + show("inter", 175, 686) + show("nal", 201, 686), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasRow(tc.content); got != tc.table {
				t.Errorf("table = %v, want %v:\n%s", got, tc.table, pageOf(drawn(tc.content, nil)))
			}
		})
	}
	t.Run("columns inside a cell", func(t *testing.T) {
		got := pageOf(drawn(ruled([]int{100, 200, 400}, []int{700, 640})+show("side", 105, 666)+
			show("a", 205, 680)+show("b", 300, 680)+show("c", 205, 660)+show("d", 300, 660), nil))
		if !strings.Contains(got, "|a|b|") || !strings.Contains(got, "|c|d|") {
			t.Errorf("칸 안의 열이 한 줄로 섞였다:\n%s", got)
		}
	})
	t.Run("frame around another table", func(t *testing.T) {
		inner := ruled([]int{210, 250, 290}, []int{690, 670, 650}) + show("a", 215, 676) + show("b", 255, 676) + show("c", 215, 656) + show("d", 255, 656)
		got := pageOf(drawn(ruled([]int{100, 200, 300}, []int{700, 640})+show("side", 105, 666)+inner, nil))
		if !strings.Contains(got, "|a|b|\n|---|---|\n|c|d|") {
			t.Errorf("안쪽 표가 사라졌다:\n%s", got)
		}
	})
}

// 제목을 칸 폭에 맞춰 낱글자로 벌려 쓰고 아래 행을 비운 서식도 표다. 옆 칸의 글자가
// 세로선에 붙어 있어도 칸을 나눈다.
func TestPAE_PDF_SpacedHeadings_Spec(t *testing.T) {
	letters := func(text string, left, right, y float64) []TextRun {
		rs := []rune(text)
		return []TextRun{{X: left, End: left + 10, Y: y, Size: 10, Text: string(rs[0])}, {X: right - 10, End: right, Y: y, Size: 10, Text: string(rs[1])}}
	}
	grid := func(ys ...float64) pageRules {
		var rules pageRules
		for _, y := range ys {
			rules.horizontal = append(rules.horizontal, ruleLine{y, 100, 220})
		}
		for _, x := range []float64{100, 160, 220} {
			rules.vertical = append(rules.vertical, ruleLine{x, ys[len(ys)-1], ys[0]})
		}
		return rules
	}
	var runs []TextRun
	for _, c := range []struct {
		text        string
		left, right float64
		y           float64
	}{{"신고", 102, 158, 685}, {"주재", 162, 218, 685}, {"일자", 102, 158, 665}, {"원수", 162, 218, 665}} {
		runs = append(runs, letters(c.text, c.left, c.right, c.y)...)
	}
	form := placeTables(append([]TextRun(nil), runs...), grid(700, 660, 640, 620))
	if len(form) != 1 || !strings.HasPrefix(form[0].table, "|신 고 일 자|주 재 원 수|\n|---|---|\n") {
		t.Errorf("서식을 표로 읽지 못했다: %+v", form)
	}
}
