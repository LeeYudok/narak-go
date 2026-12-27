package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

func readCheck(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "check.go"))
	if err != nil {
		t.Fatalf("read check.go: %v", err)
	}
	return string(b)
}

func TestMutants_WellFormed(t *testing.T) {
	ms := mutants()
	if len(ms) == 0 {
		t.Fatal("no mutants")
	}
	seen := map[string]bool{}
	for i, m := range ms {
		if want := fmt.Sprintf("M%02d", i+1); m.id != want {
			t.Errorf("mutant %d id = %q, want %q (ids are sequential)", i, m.id, want)
		}
		if seen[m.id] {
			t.Errorf("duplicate id %s", m.id)
		}
		seen[m.id] = true
		if m.desc == "" {
			t.Errorf("%s: empty description", m.id)
		}
		if m.target == "" {
			t.Errorf("%s: empty target", m.id)
		}
		if m.target == m.repl {
			t.Errorf("%s: replacement equals target (mutant changes nothing)", m.id)
		}
	}
}

// Every mutant must hit check.go exactly once and still yield parseable Go,
// so the eval measures the self-tests rather than syntax errors.
func TestMutants_ApplyToCheckGo(t *testing.T) {
	check := readCheck(t)
	for _, m := range mutants() {
		t.Run(m.id, func(t *testing.T) {
			got, err := applyMutant(check, m)
			if err != nil {
				t.Fatalf("applyMutant: %v", err)
			}
			if got == check {
				t.Fatal("mutated source equals the original")
			}
			if _, err := parser.ParseFile(token.NewFileSet(), "check.go", got, parser.SkipObjectResolution); err != nil {
				t.Errorf("mutated check.go does not parse: %v", err)
			}
		})
	}
}

func TestApplyMutant(t *testing.T) {
	m := mutant{id: "MX", desc: "d", target: "a == b", repl: "true"}
	tests := []struct {
		name    string
		src     string
		want    string
		wantErr string
	}{
		{"single hit", "if a == b {}", "if true {}", ""},
		{"missing target", "if a != b {}", "", "MX: target found 0 times in the source file (want 1); update the mutant list"},
		{"ambiguous target", "a == b; a == b", "", "MX: target found 2 times in the source file (want 1); update the mutant list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := applyMutant(tt.src, m)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("applyMutant: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGoDirective(t *testing.T) {
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"plain", "module narak\n\ngo 1.27.4\n", "go 1.27.4", false},
		{"toolchain line ignored", "module m\n\ngo 1.22\n\ntoolchain go1.23.0\n", "go 1.22", false},
		{"last directive wins", "go 1.21\ngo 1.22\n", "go 1.22", false},
		{"indented is not a directive", "module m\n\tgo 1.22\n", "", true},
		{"missing", "module m\n", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := goDirective(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGoDirective_RepoGoMod(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	if _, err := goDirective(string(b)); err != nil {
		t.Errorf("repository go.mod: %v", err)
	}
}

// 실패한 테스트가 있을 때만 변이를 잡은 것이다. 컴파일 오류는 판정이 아니라 오류다.
func TestRunJobs_OnlyFailingTestsKill(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		survived bool
		wantErr  bool
	}{
		{"passing test", "func TestX(t *testing.T) {}", true, false},
		{"failing test", `func TestX(t *testing.T) { t.Error("caught") }`, false, false},
		{"panicking test", `func TestX(t *testing.T) { panic("caught") }`, false, false},
		{"compile error", "func TestX(t *testing.T) { unused := 1 }", false, true},
	}
	jobs := make([]job, len(cases))
	for i, tc := range cases {
		dir := t.TempDir()
		for name, content := range map[string]string{
			"go.mod":    "module jobtest\n\ngo 1.22\n",
			"x_test.go": "package jobtest\n\nimport \"testing\"\n\n" + tc.body + "\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		jobs[i] = job{dir: dir}
	}
	runJobs(jobs)
	for i, tc := range cases {
		if got := jobs[i]; got.survived != tc.survived || (got.err != nil) != tc.wantErr {
			t.Errorf("%s: survived = %v, err = %v, want survived %v, error %v", tc.name, got.survived, got.err, tc.survived, tc.wantErr)
		}
	}
}
