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
