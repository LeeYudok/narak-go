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
	m.process(tokenizeContent(stream))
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
	m.process(tokenizeContent(stream))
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
	m.process(tokenizeContent(stream))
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
