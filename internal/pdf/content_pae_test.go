package pdf

import (
	"slices"
	"strings"
	"testing"
)

func TestPAE_PDF_CTM_LineOrder_Spec(t *testing.T) {
	stream := []byte(`q
1 0 0 -1 0 842 cm
BT
/F1 10 Tf
1 0 0 1 50 100 Tm
(item1) Tj
1 0 0 1 50 120 Tm
(item2) Tj
1 0 0 1 50 140 Tm
(item3) Tj
1 0 0 1 50 160 Tm
(item4) Tj
ET
Q
`)
	m := &contentMachine{
		ctm: [6]float64{1, 0, 0, 1, 0, 0},
	}
	m.process(stream)
	runs := dedupeFakeBoldRuns(m.runs)
	if len(runs) != 4 {
		t.Fatalf("expected 4 runs, got %d", len(runs))
	}
	lines := buildLines(runs)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	want := []string{"item1", "item2", "item3", "item4"}
	for i, w := range want {
		got := strings.TrimSpace(joinCells(splitLine(lines[i])))
		if got != w {
			t.Errorf("line %d = %q, want %q", i, got, w)
		}
	}
	if m.ctm != [6]float64{1, 0, 0, 1, 0, 0} {
		t.Errorf("ctm not restored after Q: %v", m.ctm)
	}
}

func TestPAE_PDF_FakeBold_Dedupe_Spec(t *testing.T) {
	stream := []byte(`BT
/F1 10 Tf
1 0 0 1 100 700 Tm
(bold) Tj
1 0 0 1 100.3 700.2 Tm
(bold) Tj
1 0 0 1 200 700 Tm
(bold) Tj
ET
`)
	m := &contentMachine{
		ctm: [6]float64{1, 0, 0, 1, 0, 0},
	}
	m.process(stream)
	runs := dedupeFakeBoldRuns(m.runs)
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs after fake-bold dedupe, got %d: %+v", len(runs), runs)
	}
	if runs[0].X != 100 || runs[1].X != 200 {
		t.Errorf("unexpected X coordinates: %+v", runs)
	}
}

func TestContentTextOperators(t *testing.T) {
	stream := []byte(`BT /F1 10 Tf 14 TL 1 Tc 2 Tw 1 0 0 1 40 100 Tm
[(A) -100 (B C)] TJ
(next) '
BI /W 1 /H 1 /CS /G /BPC 8 ID
x
EI
2 1 (last) "
ET`)
	m := &contentMachine{ctm: [6]float64{1, 0, 0, 1, 0, 0}}
	m.process(stream)
	want := []TextRun{
		{Text: "A", X: 40, Y: 100, Size: 10, End: 45, endY: 100},
		{Text: "B C", X: 47, Y: 100, Size: 10, End: 66, endY: 100},
		{Text: "next", X: 40, Y: 86, Size: 10, End: 63, endY: 86},
		{Text: "last", X: 40, Y: 72, Size: 10, End: 63, endY: 72},
	}
	if !slices.Equal(m.runs, want) {
		t.Fatalf("text runs = %+v, want %+v", m.runs, want)
	}
}

func BenchmarkRepeatedGlyphs(b *testing.B) {
	runs := make([]TextRun, 10000)
	for i := range runs {
		runs[i] = TextRun{Text: "0", X: float64(i%100) * 8, Y: float64(i/100) * 12, Size: 10}
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(dedupeFakeBoldRuns(runs)) != len(runs) {
			b.Fatal("lost glyphs")
		}
	}
}

func TestPAE_PDF_FakeBoldAcrossBands_Spec(t *testing.T) {
	runs := []TextRun{
		{Text: "A", X: 10, Y: -1, Size: 10},
		{Text: "A", X: 10, Y: 1, Size: 10},
		{Text: "A", X: 10, Y: 11, Size: 10},
		{Text: "A", X: 10, Y: 9, Size: 10},
		{Text: "A", X: 40, Y: 9, Size: 10},
		{Text: "B", X: 10, Y: 9, Size: 10},
	}
	want := []TextRun{runs[0], runs[2], runs[4], runs[5]}
	if got := dedupeFakeBoldRuns(runs); !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestPAE_PDF_AdjacentScripts_Spec(t *testing.T) {
	// Moving consecutive scripts must not duplicate a glyph, leave an empty
	// line or overwrite the first run on the following line.
	for _, tc := range []struct {
		name string
		y    float64
		keep bool
		want string
	}{
		{"subscripts", 96, false, "H12/O"},
		{"superscripts", 104, false, "H12/O"},
		{"partial line", 96, true, "H12/X/O"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := []TextRun{at("O", 0, 80, 10), at("H", 0, 100, 10), at("1", 5, tc.y, 4), at("2", 7, tc.y, 4)}
			if tc.keep {
				runs = append(runs, at("X", 60, tc.y, 4))
			}
			original := slices.Clone(runs)
			var rows []string
			for _, ln := range buildLines(runs) {
				var row strings.Builder
				for _, r := range ln.chunks {
					row.WriteString(r.Text)
				}
				rows = append(rows, row.String())
			}
			if got := strings.Join(rows, "/"); got != tc.want {
				t.Fatalf("lines = %q, want %q", got, tc.want)
			}
			if !slices.Equal(runs, original) {
				t.Fatal("buildLines changed its input")
			}
		})
	}
}

func BenchmarkPDFContentOperands(b *testing.B) {
	data := []byte(strings.Repeat("1 0 0 1 40 100 Tm 10 20 Td 2 Tw ", 1000))
	b.ReportAllocs()
	for b.Loop() {
		var m contentMachine
		m.process(data)
	}
}

func BenchmarkPDFTextLines(b *testing.B) {
	var runs []TextRun
	for row := range 60 {
		for col := range 40 {
			runs = append(runs, at("A", float64(col*5), float64(800-row*12), 10))
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := len(buildLines(runs)); got != 60 {
			b.Fatalf("got %d lines", got)
		}
	}
}

func TestPAE_PDF_TextArrayOperands_Spec(t *testing.T) {
	// Only the last array belongs to TJ. Ignore non-text operands within it.
	var m contentMachine
	m.ctm = quarterTurns[0]
	m.process([]byte("BT /F1 10 Tf [(discard)] [(A) /Name false null [1] -200 <42>] TJ TJ (C) Tj ET"))
	var chars []string
	for _, r := range m.runs {
		chars = append(chars, r.Text)
	}
	if strings.Join(chars, "") != "ABC" || len(m.runs) != 3 || m.runs[1].X != 7 {
		t.Fatalf("unexpected text or TJ spacing: %+v", m.runs)
	}
}

func BenchmarkPDFTextArrays(b *testing.B) {
	data := []byte(strings.Repeat("[(A) -200 (B) 100 (C)] TJ ", 400))
	b.ReportAllocs()
	for b.Loop() {
		m := contentMachine{ctm: quarterTurns[0]}
		m.process(data)
	}
}
