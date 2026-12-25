package main

import (
	"strings"
	"testing"
)

func TestGoArgs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"no args", nil, "run ./cmd/classify"},
		{"flags pass through", []string{"-in", `D:\data\docs`, "-dry"}, `run ./cmd/classify -in D:\data\docs -dry`},
		{"spaces kept in one arg", []string{"-in", "a b"}, "run ./cmd/classify -in a b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := goArgs(tt.in)
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("goArgs = %q, want %q", s, tt.want)
			}
			if len(got) != 2+len(tt.in) {
				t.Errorf("len = %d, want %d (args must not be split or merged)", len(got), 2+len(tt.in))
			}
		})
	}
}

func TestGoArgs_DoesNotAliasInput(t *testing.T) {
	in := make([]string, 1, 8)
	in[0] = "-x"
	got := goArgs(in)
	got[0] = "changed"
	if in[0] != "-x" {
		t.Errorf("goArgs mutated its input: %v", in)
	}
}
