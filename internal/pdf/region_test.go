package pdf

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// at 은 폭을 아는 런이다. 글자 폭은 크기의 절반으로 둔다.
func at(text string, x, y, size float64) TextRun {
	return TextRun{Text: text, X: x, Y: y, Size: size, End: x + size*0.5*float64(textUnits(text))}
}

func boldAt(text string, x, y, size float64) TextRun {
	r := at(text, x, y, size)
	r.Bold = true
	return r
}

// drawn 은 콘텐츠 스트림 하나로 된 쪽을 읽는다.
func drawn(content string, extra Dict) pageText {
	page := Dict{"Contents": streamObject(&Stream{Data: []byte(content)})}
	for k, v := range extra {
		page[k] = v
	}
	return (&Document{}).pageRuns(page)
}

func pageOf(t pageText) string { return t.markdown(documentStyle([]pageText{t})) }

// show 는 글 하나를 (x, y) 에 찍는 콘텐츠다. 글꼴이 없으면 글자 폭은 0.5em 이다.
func show(text string, x, y int) string {
	return fmt.Sprintf("BT /F1 10 Tf 1 0 0 1 %d %d Tm (%s) Tj ET\n", x, y, text)
}

func wantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// 띄어쓰기는 글자의 실제 끝과 다음 글자 사이의 여백으로 정한다.
func TestPAE_PDF_WordGap_Spec(t *testing.T) {
	cases := []struct {
		name string
		gap  float64
		want string
	}{
		{"touching", 0, "ab"},
		{"kerning", 0.8, "ab"},
		{"tight justified space", 1.6, "a b"},
		{"normal space", 2.5, "a b"},
		{"overlap", -1, "ab"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first := at("a", 100, 100, 10)
			wantText(t, pageMarkdown([]TextRun{first, at("b", first.End+tc.gap, 100, 10)}), tc.want+"\n")
		})
	}
}

// Tc·Tw·Tz·TJ 와 행렬 배율이 글자 위치와 크기에 들어간다.
func TestPAE_PDF_TextPosition_Spec(t *testing.T) {
	cases := []struct {
		name, content string
		end, size     float64
	}{
		{"plain", "/F1 10 Tf (abcd) Tj", 20, 10},
		{"character spacing", "/F1 10 Tf 1 Tc (abcd) Tj", 23, 10},
		{"word spacing", "/F1 10 Tf 3 Tw (a b) Tj", 18, 10},
		{"horizontal scaling", "/F1 10 Tf 50 Tz (abcd) Tj", 10, 10},
		{"matrix scale", "/F1 1 Tf 10 0 0 10 0 0 Tm (abcd) Tj", 20, 10},
		{"TJ adjustment", "/F1 10 Tf [(ab) 100 (cd)] TJ", 19, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs := drawn("BT "+tc.content+" ET", nil).runs
			if len(runs) == 0 {
				t.Fatal("no runs")
			}
			last := runs[len(runs)-1]
			if math.Abs(last.End-tc.end) > 0.001 || math.Abs(last.Size-tc.size) > 0.001 {
				t.Errorf("end=%v size=%v, want %v %v", last.End, last.Size, tc.end, tc.size)
			}
		})
	}
	t.Run("q restores the text state", func(t *testing.T) {
		runs := drawn("q /F1 20 Tf 5 Tc Q /F1 10 Tf BT (ab) Tj ET", nil).runs
		if len(runs) != 1 || runs[0].End != 10 {
			t.Errorf("runs = %+v", runs)
		}
	})
}

// 위 첨자는 다른 줄이 아니라 붙어 있는 글의 줄에 들어간다.
func TestPAE_PDF_Superscript_Spec(t *testing.T) {
	runs := []TextRun{at("Achieved 1", 100, 100, 10), at("st", 150.5, 104, 6), at("place", 160, 100, 10), at("next line", 100, 86, 10)}
	wantText(t, pageMarkdown(runs), "Achieved 1st place\nnext line\n")
}

func prose(prefix string, x, top float64, lines int) []TextRun {
	var runs []TextRun
	for i := range lines {
		runs = append(runs, at(fmt.Sprintf("%s line %02d of running text", prefix, i), x, top-float64(i)*12, 10))
	}
	return runs
}

// 단이 나뉜 쪽은 왼쪽 단을 끝까지 읽고 오른쪽 단을 읽는다.
func TestPAE_PDF_ColumnOrder_Spec(t *testing.T) {
	order := func(t *testing.T, runs []TextRun, want ...string) {
		t.Helper()
		md, from := pageMarkdown(runs), 0
		for _, w := range want {
			i := strings.Index(md[from:], w)
			if i < 0 {
				t.Fatalf("%q missing or out of order in:\n%s", w, md)
			}
			from += i
		}
		if strings.Contains(md, "|") {
			t.Errorf("prose became a table:\n%s", md)
		}
	}
	t.Run("narrow gutter", func(t *testing.T) {
		order(t, append(prose("left", 50, 700, 8), prose("right", 196, 700, 8)...), "left line 00", "left line 07", "right line 00", "right line 07")
	})
	t.Run("baselines do not match", func(t *testing.T) {
		order(t, append(prose("left", 50, 700, 8), prose("right", 200, 695, 8)...), "left line 07", "right line 00")
	})
	t.Run("title above and note below", func(t *testing.T) {
		runs := append(prose("left", 50, 700, 6), prose("right", 200, 700, 6)...)
		runs = append(runs, at("a title that runs across both of the columns", 60, 730, 10), at("a closing note that runs across both columns", 50, 610, 10))
		order(t, runs, "a title", "left line 05", "right line 00", "right line 05", "a closing note")
	})
	t.Run("three columns", func(t *testing.T) {
		runs := append(prose("one", 50, 700, 6), prose("two", 200, 700, 6)...)
		order(t, append(runs, prose("three", 350, 700, 6)...), "one line 05", "two line 00", "two line 05", "three line 00")
	})
	t.Run("figure between the halves", func(t *testing.T) {
		runs := append(prose("a", 50, 700, 5), prose("b", 200, 700, 5)...)
		runs = append(runs, prose("c", 50, 400, 5)...)
		order(t, append(runs, prose("d", 200, 400, 5)...), "a line 04", "b line 04", "c line 00", "c line 04", "d line 00")
	})
}

func TestPAE_PDF_Heading_Spec(t *testing.T) {
	body := prose("body", 50, 600, 6)
	cases := []struct {
		name string
		runs []TextRun
		want string // 첫머리에 나와야 하는 글
	}{
		{"much larger", []TextRun{at("Annual report", 50, 640, 18)}, "# Annual report\n"},
		{"larger", []TextRun{at("Section one", 50, 640, 14)}, "## Section one\n"},
		{"slightly larger", []TextRun{at("Part one", 50, 640, 12)}, "### Part one\n"},
		{"bold line", []TextRun{boldAt("Overview", 50, 640, 10)}, "### Overview\n"},
		{"two lines", []TextRun{at("A long title", 50, 660, 18), at("in two lines", 50, 640, 18)}, "# A long title in two lines\n"},
		{"korean", []TextRun{at("제1장 총칙", 50, 640, 14)}, "## 제1장 총칙\n"},
		{"bold sentence", []TextRun{boldAt("This is important.", 50, 640, 10)}, "This is important.\n"},
		{"partly bold", []TextRun{boldAt("Note", 50, 640, 10), at("the rest", 75, 640, 10)}, "Note the rest\n"},
		{"bullet", []TextRun{at("○ 제출 형식", 50, 640, 13)}, "○ 제출 형식\n"},
		{"dotted contents", []TextRun{at("사업목적·····1", 50, 640, 13)}, "사업목적·····1\n"},
		{"slightly larger sentence", []TextRun{at("It rained all day.", 50, 640, 12)}, "It rained all day.\n"},
		{"page number", []TextRun{at("12", 50, 640, 18)}, "12\n"},
		{"caption", []TextRun{boldAt("Table 3: results", 50, 652, 10), boldAt("by category", 50, 640, 10)}, "Table 3: results\nby category\n"},
		{"korean caption", []TextRun{boldAt("표 3 결과", 50, 640, 10)}, "표 3 결과\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pageMarkdown(append(tc.runs, body...))
			if !strings.HasPrefix(got, tc.want+"body line 00") {
				t.Errorf("got:\n%s\nwant prefix:\n%s", got, tc.want)
			}
		})
	}
	t.Run("a long large paragraph is not split into headings", func(t *testing.T) {
		var runs []TextRun
		for i := range 7 {
			runs = append(runs, at(fmt.Sprintf("large text %d", i), 50, 800-float64(i)*16, 13))
		}
		notes := append(prose("note", 50, 600, 9), prose("more", 50, 480, 9)...)
		if got := pageMarkdown(append(runs, notes...)); strings.Contains(got, "#") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("a bold document has no bold headings", func(t *testing.T) {
		if got := pageMarkdown([]TextRun{boldAt("first words", 50, 640, 10), boldAt("second words", 50, 600, 10)}); strings.Contains(got, "#") {
			t.Errorf("got:\n%s", got)
		}
	})
}

// 표처럼 보여도 표가 아닌 글이다.
func TestPAE_PDF_NotATable_Spec(t *testing.T) {
	cases := map[string][]TextRun{
		"contents": {
			at("Introduction", 50, 700, 10), at("vii", 400, 700, 10),
			at("First chapter", 50, 685, 10), at("1", 400, 685, 10),
			at("Second chapter", 50, 670, 10), at("12", 400, 670, 10),
			at("Third chapter", 50, 655, 10), at("30", 400, 655, 10),
		},
		"footnotes": {
			at("34", 50, 700, 10), at("Richard Walker, Memoirs of Medicine, London 1799", 80, 700, 10),
			at("printed for the author", 80, 688, 10),
			at("35", 50, 676, 10), at("John Astruc, Treatise on the Diseases, volume three", 80, 676, 10),
		},
		"text boxes": {
			at("Making the thing useful", 50, 700, 10), at("Easy to apply everywhere", 250, 700, 10),
			at("for every single person", 50, 685, 10), at("and also at any time", 250, 685, 10),
		},
		"margin title": {
			at("Executive", 50, 700, 10), at("India suffers from", 150, 700, 10),
			at("Summary", 50, 688, 10), at("rules and laws", 150, 688, 10),
			at("enacted by the", 150, 676, 10), at("governments over", 150, 664, 10),
			at("time which made", 150, 652, 10), at("barriers to the", 150, 640, 10),
		},
	}
	for name, runs := range cases {
		t.Run(name, func(t *testing.T) {
			if got := pageMarkdown(runs); strings.Contains(got, "|") {
				t.Errorf("got a table:\n%s", got)
			}
		})
	}
}

// 쪽의 보이는 자리 밖에 남은 글은 뽑지 않는다.
func TestPAE_PDF_HiddenOutsidePage_Spec(t *testing.T) {
	content := show("inside", 100, 100) + show("outside", 700, 100) + show("below", 100, -50)
	box := func(v ...float64) []object {
		out := make([]object, len(v))
		for i := range v {
			out[i] = numberObject(v[i])
		}
		return out
	}
	cyclic := Dict{}
	cyclic["Parent"] = dictObject(cyclic)
	cases := []struct {
		name  string
		extra Dict
		want  string
	}{
		{"media box", Dict{"MediaBox": arrayObject(box(0, 0, 600, 800))}, "inside"},
		{"crop box wins", Dict{"MediaBox": arrayObject(box(0, -100, 900, 800)), "CropBox": arrayObject(box(0, 0, 600, 800))}, "inside"},
		{"inherited", Dict{"Parent": dictObject(Dict{"Parent": dictObject(Dict{"MediaBox": arrayObject(box(0, 0, 600, 800))})})}, "inside"},
		{"corners in reverse", Dict{"MediaBox": arrayObject(box(600, 800, 0, 0))}, "inside"},
		{"no box", Dict{}, "inside|outside|below"},
		{"empty box", Dict{"MediaBox": arrayObject(box(0, 0, 0, 0))}, "inside|outside|below"},
		{"parent cycle", Dict{"Parent": dictObject(cyclic)}, "inside|outside|below"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantText(t, runText(drawn(content, tc.extra).runs), tc.want) })
	}
}

// 쪽 트리가 순환해도 쪽을 한 번씩만 읽는다.
func TestPAE_PDF_PageTreeCycle_Spec(t *testing.T) {
	root := Dict{"Type": nameObject("Pages")}
	page := Dict{"Type": nameObject("Page")}
	d := &Document{objs: map[uint64]object{1: dictObject(root), 2: dictObject(page)}}
	root["Kids"] = arrayObject([]object{refObject(Ref{Num: 1}), refObject(Ref{Num: 2}), refObject(Ref{Num: 1})})
	var pages []Dict
	if err := d.collectPages(root, &pages, map[uint64]bool{}); err != nil || len(pages) != 1 {
		t.Fatalf("pages = %d, err = %v", len(pages), err)
	}
}

// 제목처럼 크거나 굵어도 설명, 이어진 글, 여러 칸으로 나뉜 줄은 제목이 아니다.
func TestPAE_PDF_NotHeading_Spec(t *testing.T) {
	body := prose("body", 100, 650, 6)
	cases := []struct {
		name string
		runs []TextRun
		want string
	}{
		{"제목", []TextRun{boldAt("Results", 100, 700, 10)}, "### Results"},
		{"번호 없는 표 설명", []TextRun{boldAt("Table: observers", 100, 700, 10)}, "Table: observers"},
		{"소문자로 이어진 글", []TextRun{boldAt("cropping methods", 100, 700, 10)}, "cropping methods"},
		{"세 칸", []TextRun{boldAt("Alpha", 100, 700, 10), boldAt("Beta", 200, 700, 10), boldAt("Gamma", 300, 700, 10)}, "Alpha Beta Gamma"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, _, _ := strings.Cut(pageMarkdown(append(tc.runs, body...)), "\n")
			wantText(t, first, tc.want)
		})
	}
}
