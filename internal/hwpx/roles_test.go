package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"narak/internal/docir"
)

func readRolesDoc(t *testing.T) *docir.Document {
	t.Helper()
	md, err := os.ReadFile(filepath.Join("..", "docir", "testdata", "roles.md"))
	if err != nil {
		t.Fatal(err)
	}
	return docir.FromMarkdown(string(md))
}

func zipEntry(t *testing.T, b []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
	t.Fatalf("entry %s not found", name)
	return ""
}

// Headings, list items, quotes and code blocks survive an HWPX round trip.
func TestPAERoundTrip_HWPX_Roles(t *testing.T) {
	if err := docir.VerifyRoundTrip(Codec{}, readRolesDoc(t)); err != nil {
		t.Fatal(err)
	}
}

// Each role is written with its own named style, paraPr and charPr.
func TestPAE_HWPX_RoleStyleRefs(t *testing.T) {
	b, err := (Codec{}).Encode(readRolesDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	sec := zipEntry(t, b, "Contents/section0.xml")
	tests := []struct {
		text, attrs string
	}{
		{"문서 제목", `paraPrIDRef="1" styleIDRef="1"`},
		{"목록", `paraPrIDRef="2" styleIDRef="2"`},
		{"인용과 코드", `paraPrIDRef="3" styleIDRef="3"`},
		{"네 번째 수준", `paraPrIDRef="3" styleIDRef="4"`},
		{"- 첫째 항목", `paraPrIDRef="4" styleIDRef="7"`},
		{"- 둘째 수준", `paraPrIDRef="5" styleIDRef="7"`},
		{"- 셋째 수준", `paraPrIDRef="7" styleIDRef="7"`},
		{"인용 한 줄", `paraPrIDRef="8" styleIDRef="8"`},
		{"func main() {", `paraPrIDRef="9" styleIDRef="9"`},
		{"본문 첫 문단이다.", `paraPrIDRef="0" styleIDRef="0"`},
	}
	for _, tt := range tests {
		i := strings.Index(sec, "<hp:t>"+tt.text)
		if i < 0 {
			t.Fatalf("text %q not in section", tt.text)
		}
		p := strings.LastIndex(sec[:i], "<hp:p ")
		if !strings.Contains(sec[p:i], tt.attrs) {
			t.Errorf("%q: paragraph %q lacks %s", tt.text, sec[p:i], tt.attrs)
		}
	}
	if !strings.Contains(sec, `<hp:t>func main() {<hp:lineBreak/>    fmt.Println(&#34;hi&#34;)<hp:lineBreak/><hp:lineBreak/>`) {
		t.Errorf("code block lines are not joined with <hp:lineBreak/>")
	}
}

// Header lists declare as many items as they hold, including injected ones.
func TestPAE_HWPX_HeaderItemCounts(t *testing.T) {
	doc := readRolesDoc(t)
	// Add a custom char, para and borderFill style so injected entries count too.
	doc.Sections[0].Blocks = append(doc.Sections[0].Blocks,
		docir.Block{Paragraph: &docir.Paragraph{Text: "색", CharStyle: &docir.CharStyle{Bold: true, Color: "#FF0000"}, ParaStyle: &docir.ParaStyle{Align: "center"}}},
		docir.Block{Table: &docir.Table{Rows: 1, Cols: 1, Cells: []docir.Cell{{Text: "칸", BgColor: "#D9E2F3"}}}},
	)
	b, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	head := zipEntry(t, b, "Contents/header.xml")
	tests := []struct {
		list, item string
		want       int
	}{
		{"<hh:borderFills ", "<hh:borderFill ", 4},
		{"<hh:charProperties ", "<hh:charPr ", 8},
		{"<hh:paraProperties ", "<hh:paraPr ", 11},
		{"<hh:styles ", "<hh:style ", 10},
	}
	for _, tt := range tests {
		i := strings.Index(head, tt.list)
		if i < 0 {
			t.Fatalf("%s missing", tt.list)
		}
		tag := head[i : i+strings.IndexByte(head[i:], '>')]
		if !strings.Contains(tag, `itemCnt="`+strconv.Itoa(tt.want)+`"`) {
			t.Errorf("%s: tag %q, want itemCnt=%d", tt.list, tag, tt.want)
		}
		end := strings.Index(head[i:], "</"+strings.TrimSpace(tt.list[1:])+">")
		if got := strings.Count(head[i:i+end], tt.item); got != tt.want {
			t.Errorf("%s holds %d items, want %d", tt.list, got, tt.want)
		}
	}
	if n := strings.Count(head, `fontCnt="2"`); n != 7 {
		t.Errorf("fontCnt=2 on %d fontfaces, want 7", n)
	}
}

// Styles of documents made elsewhere are not mistaken for role styles.
func TestRoleOfStyleName(t *testing.T) {
	tests := []struct {
		name    string
		heading int
		kind    docir.ParaKind
		ok      bool
	}{
		{"제목 1", 1, docir.ParaBody, true},
		{"제목 6", 6, docir.ParaBody, true},
		{"제목 7", 0, docir.ParaBody, false},
		{"개요 1", 0, docir.ParaBody, false},
		{"바탕글", 0, docir.ParaBody, false},
		{"목록", 0, docir.ParaList, true},
		{"인용", 0, docir.ParaQuote, true},
		{"코드", 0, docir.ParaCode, true},
		{"", 0, docir.ParaBody, false},
	}
	for _, tt := range tests {
		h, k, ok := roleOfStyleName(tt.name)
		if h != tt.heading || k != tt.kind || ok != tt.ok {
			t.Errorf("roleOfStyleName(%q) = %d, %d, %v; want %d, %d, %v", tt.name, h, k, ok, tt.heading, tt.kind, tt.ok)
		}
	}
}
