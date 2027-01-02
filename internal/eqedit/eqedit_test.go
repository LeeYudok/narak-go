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
		{"sqrt with index", "sqrt 3 of 5 times 2", `\sqrt[3]{5}\times2`},
		{"arrow", "lim from {x rarrow 0} x", `\lim_{x\rightarrow0}x`},
		{"glued style words", "rmA + itB over rmpH", `A+\frac{B}{pH}`},
		{"it needs rm before it", "item", `item`},
		{"aligned rows", "cases {eqalign x & (x > 0) # 0 & (x le 0)}", `\begin{cases}x & (x>0) \\ 0 & (x\le0)\end{cases}`},
		{"sum from to", "sum from {i=1} to {n} x_i", `\sum_{i=1}^{n}x_{i}`},
		{"greek and ops", "alpha + beta le gamma times infty", `\alpha+\beta\le\gamma\times\infty`},
		{"accents", "vec {v} = hat {i} + bar {x}", `\vec{v}=\hat{i}+\bar{x}`},
		{"left right delimiters", "left ( {1 over 2} right )", `\left(\frac{1}{2}\right)`},
		{"sqrt in denominator", "1 over sqrt{2}", `\frac{1}{\sqrt{2}}`},
		{"sqrt in superscript", "x^sqrt{2}", `x^{\sqrt{2}}`},
		{"root in denominator", "1 over root 3 of x", `\frac{1}{\sqrt[3]{x}}`},
		{"accent in denominator", "1 over hat x", `\frac{1}{\hat{x}}`},
		{"superscript numerator", "x^2 over y", `\frac{x^{2}}{y}`},
		{"both scripts numerator", "1 + a_1^2 over b", `1+\frac{a_{1}^{2}}{b}`},
		{"superscript denominator", "a over b^2 + c", `\frac{a}{b^{2}}+c`},
		{"left right numerator", "left ( x right ) over 2", `\frac{\left(x\right)}{2}`},
		{"left without right", "{left ( a} + b", `\left(a\right.+b`},
		{"right without left", "a right ) + b", `a)+b`},
		{"stray closing brace", "a } + b", `a+b`},
		{"over after stray brace", "a } over b", `\frac{a}{b}`},
		{"missing denominator", "{a over} + b", `\frac{a}{}+b`},
		{"unclosed group", "{a over b", `\frac{a}{b}`},
		{"style word in argument", "x_rm{max} over ~ rm y", `\frac{x_{\max}}{y}`},
		{"command before letter", "{x alpha} b alpha {} c", `x\alpha b\alpha c`},
		{"formatting stripped", "rm {f(x)} = it x^2", `f(x)=x^{2}`},
		{"matrix", "matrix {a & b # c & d}", `\begin{matrix}a & b \\ c & d\end{matrix}`},
		{"pmatrix", "pmatrix {1 & 0 # 0 & 1}", `\begin{pmatrix}1 & 0 \\ 0 & 1\end{pmatrix}`},
		{"bmatrix", "bmatrix {x # y}", `\begin{bmatrix}x \\ y\end{bmatrix}`},
		{"cases", "cases {x # -x}", `\begin{cases}x \\ -x\end{cases}`},
		{"nested fraction", "{a over b} over {c over d}", `\frac{\frac{a}{b}}{\frac{c}{d}}`},
		{"issue-505 frac inside cases", "g(x)= {cases{{1} over {2} x ^{2}&(0 LEQ x LEQ 2)#eqalign{# ``````x}&eqalign{# (x<0~또는~x>2)}}}", `g(x)=\begin{cases}\frac{1}{2}x^{2} & (0\le x\le2) \\ x & (x<0 또는 x>2)\end{cases}`},
		{"issue-505 eqalign cases", "f(x)= {cases{x ^{3} +ax+b&(x<1)#eqalign{# bx+4}&eqalign{# (x GEQ 1)}}}", `f(x)=\begin{cases}x^{3}+ax+b & (x<1) \\ bx+4 & (x\ge1)\end{cases}`},
		{"from to inside cases", "cases {sum from {i=1} to {n} i # 0}", `\begin{cases}\sum_{i=1}^{n}i \\ 0\end{cases}`},
		{"eqalign multi row", "eqalign {a &= 1 # b &= 2}", `a & =1 \\ b & =2`},
		{"eqalign bare", "eqalign x", `x`},
		{"pile", "pile {a # b}", `\begin{array}{c}a \\ b\end{array}`},
		{"cpile", "cpile {a # b}", `\begin{array}{c}a \\ b\end{array}`},
		{"lpile", "lpile {a # b}", `\begin{array}{l}a \\ b\end{array}`},
		{"rpile", "rpile {a # b}", `\begin{array}{r}a \\ b\end{array}`},
		{"pile bare", "pile x", `x`},
		{"dmatrix", "dmatrix {a & b # c & d}", `\begin{vmatrix}a & b \\ c & d\end{vmatrix}`},
		{"choose", "n choose k", `\binom{n}{k}`},
		{"atop", "a atop b", `{a \atop b}`},
		{"left right none", "left { x right none", `\left\{x\right.`},
		{"extra symbols", "A union B inter C cong D neg E land F lor G", `A\cup B\cap C\cong D\neg E\land F\lor G`},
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
