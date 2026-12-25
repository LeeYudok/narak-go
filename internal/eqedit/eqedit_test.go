package eqedit

import "testing"

func TestToLaTeX(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "   ", ""},
		{"fraction braced", "{a + b} over {c - d}", `\frac{a+b}{c-d}`},
		{"fraction bare", "a over b", `\frac{a}{b}`},
		{"sqrt", "sqrt {x^2 + y^2}", `\sqrt{x^{2}+y^{2}}`},
		{"nth root", "root {3} of {x}", `\sqrt[3]{x}`},
		{"sum from to", "sum from {i=1} to {n} x_i", `\sum_{i=1}^{n}x_{i}`},
		{"greek and ops", "alpha + beta le gamma times infty", `\alpha+\beta\le\gamma\times\infty`},
		{"accents", "vec {v} = hat {i} + bar {x}", `\vec{v}=\hat{i}+\bar{x}`},
		{"left right delimiters", "left ( {1 over 2} right )", `\left(\frac{1}{2}\right)`},
		{"formatting stripped", "rm {f(x)} = it x^2", `f(x)=x^{2}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ToLaTeX(tc.in)
			if got != tc.want {
				t.Errorf("ToLaTeX(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestToInlineMarkdown(t *testing.T) {
	if got := ToInlineMarkdown(""); got != "" {
		t.Fatalf("empty = %q", got)
	}
	if got := ToInlineMarkdown("a over b"); got != `$\frac{a}{b}$` {
		t.Fatalf("got %q", got)
	}
}
