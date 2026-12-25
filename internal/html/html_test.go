package html

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

const deck = `<!doctype html>
<html><head><meta charset="utf-8"><title> 분기 &amp; 보고 </title>
<style>.slide{display:none}</style><script>var a = "<p>not text</p>";</script></head>
<body>
<nav class="deck-nav"><button>이전</button> 목차 바로가기</nav>
<section class="slide active" id="p1">
  <h1>첫 장 제목</h1>
  <p>본문 <b>굵게</b> 이어짐<br>둘째 줄</p>
  <ul><li>하나</li><li>둘<ul><li>둘-하나</li></ul></li></ul>
  <ol start="3"><li>셋째</li><li>넷째</li></ol>
</section>
<section class="slide" id="p2" style="display:none">
  <h2>표 장</h2>
  <table><tr><th>이름</th><th>값</th></tr>
  <tr><td rowspan="2">A</td><td>1</td>
  <tr><td>2</td></tr>
  <tr><td colspan="2">합계 <p>3</p></td></tr></table>
  <blockquote>인용문</blockquote>
  <pre>  code line
    indented</pre>
  <div hidden>숨김</div><svg><text>도형 글자</text></svg>
  <img src="data:image/png;base64,iVBORw0KGgo=" width="40" height="20">
</section>
<section class="slide"></section>
<footer>덱 바깥 꼬리</footer>
</body></html>`

func TestDecodeDeck(t *testing.T) {
	doc, err := Decode([]byte(deck))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "분기 & 보고" {
		t.Fatalf("title %q", doc.Title)
	}
	if len(doc.Sections) != 3 {
		t.Fatalf("sections %d, want 3 (one per slide, empty slide kept)", len(doc.Sections))
	}
	got := blocksText(doc.Sections[0])
	want := []string{"h1:첫 장 제목", "p:본문 굵게 이어짐", "p:둘째 줄", "l0:- 하나", "l0:- 둘", "l1:- 둘-하나", "l0:3. 셋째", "l0:4. 넷째"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("slide 1 blocks\n got %q\nwant %q", got, want)
	}
	s2 := doc.Sections[1]
	got = blocksText(s2)
	want = []string{"h2:표 장", "table", "q:인용문", "c:  code line\n    indented", "img:png"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("slide 2 blocks\n got %q\nwant %q", got, want)
	}
	tbl := s2.Blocks[1].Table
	if tbl.Rows != 4 || tbl.Cols != 2 {
		t.Fatalf("table %dx%d, want 4x2", tbl.Rows, tbl.Cols)
	}
	cells := map[[2]int]docir.Cell{}
	for _, c := range tbl.Cells {
		cells[[2]int{c.Row, c.Col}] = c
	}
	if c := cells[[2]int{1, 0}]; c.Text != "A" || c.RowSpan != 2 {
		t.Fatalf("rowspan cell %+v", c)
	}
	if c := cells[[2]int{2, 1}]; c.Text != "2" {
		t.Fatalf("cell after rowspan %+v", c)
	}
	if c := cells[[2]int{3, 0}]; c.Text != "합계\n3" || c.ColSpan != 2 {
		t.Fatalf("colspan cell %+v", c)
	}
	img := s2.Blocks[4].Image
	if img.Width != 40*pxToHWP || img.Height != 20*pxToHWP || len(img.Data) != 8 {
		t.Fatalf("image %+v", img)
	}
	if len(doc.Sections[2].Blocks) != 0 {
		t.Fatalf("empty slide has blocks: %v", blocksText(doc.Sections[2]))
	}
	for _, s := range doc.Sections {
		for _, l := range blocksText(s) {
			if strings.Contains(l, "목차") || strings.Contains(l, "꼬리") || strings.Contains(l, "숨김") || strings.Contains(l, "도형") || strings.Contains(l, "not text") {
				t.Fatalf("chrome or hidden text leaked: %q", l)
			}
		}
	}
}

func TestDecodePlainPage(t *testing.T) {
	src := `<html><head><title>x</title><body><main><h3>A &lt;b&gt; &#xAC00;&#44032;</h3>
<p>one
   two</p><div>bare <span>inline</span> text</div>
<table><tr><td><table><tr><td>in</td><td>ner</td></tr></table></td><td>out</td></tr></table>
<p>&unknown; &amp</p></main>`
	doc, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 1 {
		t.Fatalf("sections %d", len(doc.Sections))
	}
	got := strings.Join(blocksText(doc.Sections[0]), "|")
	want := "h3:A <b> 가가|p:one two|p:bare inline text|table|p:&unknown; &amp"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	tbl := doc.Sections[0].Blocks[3].Table
	if tbl.Rows != 1 || tbl.Cols != 2 || tbl.Cells[0].Text != "in ner" || tbl.Cells[1].Text != "out" {
		t.Fatalf("nested table %+v", tbl)
	}
}

func TestDecodeMalformed(t *testing.T) {
	for _, src := range []string{"", "<", "<p", "</div></p>text", "<table><td>x", "<!-- open", "<li>a<li>b", "<a href='x", "&#99999999;"} {
		doc, err := Decode([]byte(src))
		if err != nil || doc == nil || len(doc.Sections) == 0 {
			t.Fatalf("%q: doc=%v err=%v", src, doc, err)
		}
	}
}

func TestDecodeBase64(t *testing.T) {
	for in, want := range map[string]string{"aGk=": "hi", "aGk": "hi", "aGVsbG8gd29ybGQ=": "hello world", "a G k =": "hi", "": ""} {
		got, ok := decodeBase64(in)
		if !ok || string(got) != want {
			t.Fatalf("%q: got %q ok=%v", in, got, ok)
		}
	}
	if _, ok := decodeBase64("a$=="); ok {
		t.Fatal("invalid char accepted")
	}
}

func blocksText(s docir.Section) []string {
	var out []string
	for _, b := range s.Blocks {
		switch {
		case b.Table != nil:
			out = append(out, "table")
		case b.Image != nil:
			out = append(out, "img:"+b.Image.Format)
		case b.Paragraph.Heading > 0:
			out = append(out, "h"+string(rune('0'+b.Paragraph.Heading))+":"+b.Paragraph.Text)
		case b.Paragraph.Kind == docir.ParaList:
			out = append(out, "l"+string(rune('0'+b.Paragraph.Level))+":"+b.Paragraph.Text)
		case b.Paragraph.Kind == docir.ParaQuote:
			out = append(out, "q:"+b.Paragraph.Text)
		case b.Paragraph.Kind == docir.ParaCode:
			out = append(out, "c:"+b.Paragraph.Text)
		default:
			out = append(out, "p:"+b.Paragraph.Text)
		}
	}
	return out
}
