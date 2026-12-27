package pdf

import (
	"strings"
	"testing"
)

// showText 는 글꼴 하나로 문자열을 보여 준 쪽의 글을 돌려준다.
func showText(font Dict, encoded string) pageText {
	d := &Document{fonts: map[uint64]*fontInfo{}}
	return d.pageRuns(Dict{
		"Resources": Dict{"Font": Dict{"F1": font}},
		"Contents":  &Stream{Data: []byte("BT /F1 10 Tf 1 0 0 1 100 700 Tm " + encoded + " Tj ET")},
	})
}

func runText(runs []TextRun) string {
	var parts []string
	for _, r := range runs {
		parts = append(parts, r.Text)
	}
	return strings.Join(parts, "|")
}

// 단순 글꼴의 코드는 ToUnicode 코드 공간이 2바이트로 적혀 있어도 1바이트다.
// ToUnicode 가 모르는 코드는 Encoding 과 Differences 의 글리프 이름으로 읽는다.
func TestPAE_PDF_FontEncoding_Spec(t *testing.T) {
	wideCMap := &Stream{Data: []byte(`1 begincodespacerange <0000> <FFFF> endcodespacerange
3 beginbfchar <00> <AD6C> <01> <BD84> <02> <FFFD> endbfchar`)}
	differences := func(items ...interface{}) Dict { return Dict{"Differences": items} }
	cid := func(encoding string, extra Dict) Dict {
		font := Dict{"Subtype": Name("Type0"), "Encoding": Name(encoding), "DescendantFonts": []interface{}{extra}}
		return font
	}
	cases := []struct {
		name, encoded, want string
		font                Dict
		unknown             int
	}{
		{"type 3 with a two-byte code space", "<0001>", "구분",
			Dict{"Subtype": Name("Type3"), "ToUnicode": wideCMap, "Encoding": differences(0.0, Name("HFT1"), Name("HFT2"))}, 0},
		{"replacement character falls back to the glyph name", "<02>", "7",
			Dict{"Subtype": Name("Type1"), "ToUnicode": wideCMap, "Encoding": differences(2.0, Name("seven.SP"))}, 0},
		{"glyph names", "<0102030405060708>", "fifjé가Δ−A",
			Dict{"Subtype": Name("Type1"), "Encoding": differences(1.0, Name("fi"), Name("f_j"), Name("eacute"), Name("uniAC00"), Name("Delta"), Name("minus"), Name("u0041"), Name("unknown"))}, 1},
		{"WinAnsi", "<41924293>", "A’B“", Dict{"Subtype": Name("TrueType"), "Encoding": Name("WinAnsiEncoding")}, 0},
		{"MacRoman", "<418EDE>", "Aéfi", Dict{"Subtype": Name("TrueType"), "Encoding": Name("MacRomanEncoding")}, 0},
		{"standard encoding", "<41AEB7>", "Afi•", Dict{"Subtype": Name("Type1")}, 0},
		{"unnamed type 3 glyphs are unknown", "<0506>", "",
			Dict{"Subtype": Name("Type3"), "Widths": []interface{}{500.0}, "Encoding": differences(5.0, Name("g1"), Name("g2"))}, 2},
		{"UCS2 encoding", "<AC000041>", "가A", cid("UniKS-UCS2-H", Dict{}), 0},
		{"KSC encoding", "<B0A141>", "가A", cid("KSCms-UHC-H", Dict{}), 0},
		{"identity without ToUnicode", "<00410042>", "\uFFFD\uFFFD", cid("Identity-H", Dict{}), 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := showText(tc.font, tc.encoded)
			if text := runText(got.runs); text != tc.want {
				t.Errorf("text = %q, want %q", text, tc.want)
			}
			if got.unknown != tc.unknown {
				t.Errorf("unknown = %d, want %d", got.unknown, tc.unknown)
			}
		})
	}
}

// 글자 폭은 Widths 와 W·DW 를 따른다. 공백 판정이 이 값에 기댄다.
func TestPAE_PDF_GlyphWidth_Spec(t *testing.T) {
	composite := func(w ...interface{}) Dict {
		return Dict{"Subtype": Name("Type0"), "Encoding": Name("UniKS-UCS2-H"), "DescendantFonts": []interface{}{Dict{"DW": 900.0, "W": w}}}
	}
	identity := composite(1.0, []interface{}{200.0, 300.0}, 5.0, 6.0, 700.0)
	identity["Encoding"] = Name("Identity-H")
	cases := []struct {
		name, encoded string
		font          Dict
		end           float64
	}{
		{"simple widths", "(AB)", Dict{"Subtype": Name("TrueType"), "FirstChar": 65.0, "Widths": []interface{}{700.0, 300.0}}, 110},
		{"missing width", "(AC)", Dict{"Subtype": Name("TrueType"), "FirstChar": 65.0, "Widths": []interface{}{700.0}, "FontDescriptor": Dict{"MissingWidth": 800.0}}, 115},
		{"identity widths", "<0001000200060007>", identity, 121},
		{"default width", "<AC00>", composite(), 109},
		{"type 3 matrix", "(A)", Dict{"Subtype": Name("Type3"), "Encoding": Dict{"Differences": []interface{}{65.0, Name("A")}},
			"FirstChar": 65.0, "Widths": []interface{}{50.0}, "FontMatrix": []interface{}{0.01, 0.0, 0.0, 0.01, 0.0, 0.0}, "FontBBox": []interface{}{0.0, 0.0, 50.0, 80.0}}, 105},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs := showText(tc.font, tc.encoded).runs
			if len(runs) != 1 || runs[0].End < tc.end-0.001 || runs[0].End > tc.end+0.001 {
				t.Errorf("runs = %+v, want one ending at %v", runs, tc.end)
			}
		})
	}
}

// 풀지 못한 글자가 많은 쪽은 조용히 넘어가지 않고 알린다.
func TestPAE_PDF_UndecodedTextWarns_Spec(t *testing.T) {
	if w := (pageText{glyphs: 100, unknown: 5}).warning(1); w != "" {
		t.Errorf("few unknown characters: %q", w)
	}
	want := "pdf: page 2: 6 of 100 characters could not be decoded"
	if w := (pageText{glyphs: 100, unknown: 6}).warning(2); w != want {
		t.Errorf("warning = %q, want %q", w, want)
	}
}

// 쪽의 글은 Form XObject 안에도 있다. 자기를 다시 부르는 폼은 멈춰야 한다.
func TestPAE_PDF_FormText_Spec(t *testing.T) {
	form := &Stream{Dict: Dict{"Subtype": Name("Form"), "Matrix": []interface{}{1.0, 0.0, 0.0, 1.0, 50.0, 0.0}},
		Data: []byte("BT /F1 10 Tf 1 0 0 1 0 100 Tm (in) Tj ET /X1 Do")}
	page := Dict{
		"Resources": Dict{"XObject": Dict{"X0": form, "X1": form}},
		"Contents": []interface{}{
			&Stream{Data: []byte("q BT /F1 10 Tf 1 0 0 1 10 200 Tm (out) T")},
			&Stream{Data: []byte("j ET Q ) /X0 Do")},
			&Stream{Data: []byte("(out) Tj")},
		},
	}
	runs := (&Document{}).pageRuns(page).runs
	if len(runs) < 1 || runs[0].Text != "in" || runs[0].X != 50 {
		t.Fatalf("runs = %+v", runs)
	}
}

// 옆으로 누운 쪽은 글을 바로 세워 읽는다.
func TestPAE_PDF_RotatedPage_Spec(t *testing.T) {
	page := Dict{"Contents": &Stream{Data: []byte(`BT /F1 10 Tf
0 1 -1 0 100 50 Tm (first) Tj
0 1 -1 0 120 50 Tm (second) Tj ET`)}}
	lines := buildLines((&Document{}).pageRuns(page).runs)
	if len(lines) != 2 || lines[0].chunks[0].Text != "first" || lines[1].chunks[0].Text != "second" {
		t.Fatalf("lines = %+v", lines)
	}
}

// 좁은 글자가 이어진 글은 겹쳐 찍은 굵은 글자로 보지 않는다.
func TestPAE_PDF_NarrowRepeat_Spec(t *testing.T) {
	runs := []TextRun{{Text: "l", X: 100, Y: 10, Size: 10, End: 102.2}, {Text: "l", X: 102.2, Y: 10, Size: 10, End: 104.4}, {Text: "l", X: 102.5, Y: 10, Size: 10, End: 104.7}}
	if got := dedupeFakeBoldRuns(runs); len(got) != 2 {
		t.Fatalf("runs = %+v, want 2", got)
	}
}
