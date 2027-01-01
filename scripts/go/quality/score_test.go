package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPointsAddUpTo100(t *testing.T) {
	sum := 0.0
	for _, p := range critPoints {
		sum += p
	}
	if sum != 100 {
		t.Errorf("points add up to %v", sum)
	}
}

func TestTotalSkipsCriteriaThatDoNotApply(t *testing.T) {
	var s scorecard
	if s.total() != 0 {
		t.Error("an empty card must score 0")
	}
	s.set(critText, 0.5)
	s.set(critStable, 1)
	if want := 100 * (35*0.5 + 10) / 45; !near(s.total(), want) {
		t.Errorf("total = %v, want %v", s.total(), want)
	}
}

func TestScoreText(t *testing.T) {
	tests := []struct {
		name, md, ref string
		letters       bool
		text, order   float64
		applies       bool
	}{
		{"same", "# Hello **world** 가나", "hello world 가나", false, 1, 1, true},
		{"half missing", "abcde", "abcde fghij", false, 0.5, 4.0 / 9, true},
		{"shuffled", "jihgfedcba", "abcdefghij", false, 1, 0, true},
		{"empty output", "", "abcdefghij", false, 0, 0, true},
		{"short reference", "x", "abc", false, 0, 0, false},
		{"numbers of a spreadsheet", "abcdefghij 1,234", "abcdefghij 1234.0", true, 1, 1, true},
		{"link target is not text", "[abcdefghij](https://x.test/zz)", "abcdefghij", false, 1, 1, true},
		{"comment is not text", "<!-- Page 1 -->abcdefghi", "abcdefghij", false, 0.9, 8.0 / 9, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s scorecard
			scoreText(&s, tt.md, tt.ref, tt.letters)
			if s.applies[critText] != tt.applies || !near(s.share[critText], tt.text) || !near(s.share[critOrder], tt.order) {
				t.Errorf("applies %v, text %v, order %v", s.applies[critText], s.share[critText], s.share[critOrder])
			}
		})
	}
}

func TestScoreClean(t *testing.T) {
	for _, tt := range []struct {
		md   string
		want float64
	}{
		{strings.Repeat("a", 100), 1},
		{strings.Repeat("a", 199) + "\uFFFD", 0.5},
		{strings.Repeat("a", 99) + "\uf0b7", 0},
		{"a\x01", 0},
		{"a\tb\r\n", 1},
	} {
		var s scorecard
		scoreClean(&s, tt.md)
		if !near(s.share[critClean], tt.want) {
			t.Errorf("%q: %v, want %v", tt.md, s.share[critClean], tt.want)
		}
	}
}

func TestScoreTables(t *testing.T) {
	good := "|a|b|\n|---|---|\n|1|2 \\| 3|\n"
	bad := "|a|b|\n|---|---|\n|1|2|3|\n"
	for _, tt := range []struct {
		name, md string
		applies  bool
		want     float64
	}{
		{"none", "text", false, 0},
		{"good", good, true, 1},
		{"extra cell", bad, true, 0},
		{"one of two", good + "\n" + bad, true, 0.5},
		{"inside a fence", "```\n" + bad + "```\n", false, 0},
	} {
		var s scorecard
		scoreTables(&s, tt.md)
		if s.applies[critTable] != tt.applies || !near(s.share[critTable], tt.want) {
			t.Errorf("%s: applies %v, %v", tt.name, s.applies[critTable], s.share[critTable])
		}
	}
}

func TestScoreLinks(t *testing.T) {
	exists := func(target string) bool { return target == "a b.png" || target == "c(1).png" }
	for _, tt := range []struct {
		md      string
		applies bool
		want    float64
	}{
		{"![x](a%20b.png)", true, 1},
		{"![x](<a b.png>)", true, 1},
		{"![x](c(1).png \"title\")", true, 1},
		{"![x](https://x.test/y.png)", true, 1},
		{"![x](a b.png)", true, 0},
		{"![x](missing.png)", true, 0},
		{"![only text", false, 0},
	} {
		var s scorecard
		scoreLinks(&s, tt.md, exists)
		if s.applies[critLink] != tt.applies || !near(s.share[critLink], tt.want) {
			t.Errorf("%q: applies %v, %v", tt.md, s.applies[critLink], s.share[critLink])
		}
	}
}

// fakeNK stands in for nk: it copies the input, or fails as its name says.
func fakeNK(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	path := filepath.Join(t.TempDir(), "nk")
	script := `#!/bin/sh
out=$5; src=$6
case $src in
*crash*) exit 2;;
*refuse*) echo "nk: refused" >&2; exit 1;;
*slow*) exec sleep 5;;
esac
cp "$src" "$out/$(basename "$src").md"
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"txt/good.txt": "abcdefghij", "txt/good.txt.ref.txt": "abcdefghij",
		"bad/crash.txt": "x", "bad/refuse.txt": "x", "bad/slow.txt": "x",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	o := options{root: root, nk: fakeNK(t), timeout: 1e9, workers: 4, worst: 9, min: 50}
	ok, err := run(o, &out)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("a format below -min must fail the run")
	}
	for _, want := range []string{"| txt | 1 | 1 | 100.0 | 0 |", "| bad | 3 | 0 | 33.3 | 2 |", "crash.txt", "비정상 종료(2)", "시간 초과"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if _, err := run(options{root: t.TempDir(), nk: o.nk}, &out); err == nil {
		t.Error("an empty directory must be an error")
	}
}
