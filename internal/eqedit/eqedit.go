// Package eqedit converts Hancom HWP/HWPX EqEdit equation scripts into LaTeX.
// It uses only the Go standard library and has zero external dependencies.
package eqedit

import (
	"strings"
	"unicode"
)

// greekAndSymbols maps HWP EqEdit keywords (case-sensitive where needed) to LaTeX commands.
var greekAndSymbols = map[string]string{
	// Lowercase Greek
	"alpha": `\alpha`, "beta": `\beta`, "gamma": `\gamma`, "delta": `\delta`,
	"epsilon": `\epsilon`, "varepsilon": `\varepsilon`, "zeta": `\zeta`, "eta": `\eta`,
	"theta": `\theta`, "vartheta": `\vartheta`, "iota": `\iota`, "kappa": `\kappa`,
	"lambda": `\lambda`, "mu": `\mu`, "nu": `\nu`, "xi": `\xi`,
	"pi": `\pi`, "varpi": `\varpi`, "rho": `\rho`, "varrho": `\varrho`,
	"sigma": `\sigma`, "varsigma": `\varsigma`, "tau": `\tau`, "upsilon": `\upsilon`,
	"phi": `\phi`, "varphi": `\varphi`, "chi": `\chi`, "psi": `\psi`, "omega": `\omega`,
	// Uppercase Greek
	"Gamma": `\Gamma`, "Delta": `\Delta`, "Theta": `\Theta`, "Lambda": `\Lambda`,
	"Xi": `\Xi`, "Pi": `\Pi`, "Sigma": `\Sigma`, "Upsilon": `\Upsilon`,
	"Phi": `\Phi`, "Psi": `\Psi`, "Omega": `\Omega`,
	// Big operators & functions
	"sum": `\sum`, "prod": `\prod`, "int": `\int`, "iint": `\iint`, "oint": `\oint`,
	"lim": `\lim`, "log": `\log`, "ln": `\ln`, "sin": `\sin`, "cos": `\cos`, "tan": `\tan`,
	"cot": `\cot`, "sec": `\sec`, "csc": `\csc`, "exp": `\exp`, "max": `\max`, "min": `\min`,
	// Relations & operators
	"infty": `\infty`, "inf": `\infty`, "partial": `\partial`, "nabla": `\nabla`,
	"times": `\times`, "div": `\div`, "divide": `\div`, "cdot": `\cdot`, "cdots": `\cdots`,
	"ldots": `\ldots`, "vdots": `\vdots`, "ddots": `\ddots`, "pm": `\pm`, "mp": `\mp`,
	"le": `\le`, "leq": `\le`, "ge": `\ge`, "geq": `\ge`, "ne": `\ne`, "neq": `\ne`,
	"approx": `\approx`, "equiv": `\equiv`, "sim": `\sim`, "simeq": `\simeq`, "prop": `\propto`,
	"propto": `\propto`, "forall": `\forall`, "exists": `\exists`,
	"in": `\in`, "notin": `\notin`, "subset": `\subset`, "supset": `\supset`,
	"subseteq": `\subseteq`, "supseteq": `\supseteq`, "cup": `\cup`, "cap": `\cap`,
	"emptyset": `\emptyset`, "therefore": `\therefore`, "because": `\because`,
	"rarrow": `\rightarrow`, "larrow": `\leftarrow`, "lrarrow": `\leftrightarrow`,
	"rightarrow": `\rightarrow`, "leftarrow": `\leftarrow`, "leftrightarrow": `\leftrightarrow`,
	"Rightarrow": `\Rightarrow`, "Leftarrow": `\Leftarrow`, "Leftrightarrow": `\Leftrightarrow`,
	"prime": "'", "deg": `^\circ`, "circ": `\circ`, "angle": `\angle`, "perp": `\perp`, "parallel": `\parallel`,
	"union": `\cup`, "inter": `\cap`, "lnot": `\neg`, "neg": `\neg`, "land": `\land`, "lor": `\lor`,
	"cong": `\cong`, "ll": `\ll`, "gg": `\gg`, "sub": `\subset`, "sup": `\supset`,
	"subeq": `\subseteq`, "supeq": `\supseteq`,
}

// accents maps EqEdit accent/decoration commands to LaTeX wrappers.
var accents = map[string]string{
	"hat": `\hat`, "bar": `\bar`, "vec": `\vec`, "tilde": `\tilde`,
	"dot": `\dot`, "ddot": `\ddot`, "overline": `\overline`, "underline": `\underline`,
}

// ToLaTeX converts an HWP/HWPX EqEdit script into a normalized LaTeX string.
// Empty or whitespace-only scripts return "".
func ToLaTeX(script string) string {
	script = strings.TrimSpace(script)
	if script == "" {
		return ""
	}
	tokens := tokenize(script)
	p := &parser{tokens: tokens}
	parts := p.parseSeq("", nil)
	for !p.eof() {
		// A stray closing brace must not drop the rest of the script.
		p.next()
		parts = p.parseSeq("", parts)
	}
	out := joinLaTeX(parts)
	return strings.TrimSpace(out)
}

// ToInlineMarkdown converts an EqEdit script into inline LaTeX markdown ($...$).
func ToInlineMarkdown(script string) string {
	tex := ToLaTeX(script)
	if tex == "" {
		return ""
	}
	return "$" + tex + "$"
}

type tokKind int

const (
	tokWord tokKind = iota
	tokLBrace
	tokRBrace
	tokPunct
	tokSpace
)

type token struct {
	kind tokKind
	val  string
}

func tokenize(s string) []token {
	var out []token
	runes := []rune(s)
	roman := false
	for i := 0; i < len(runes); {
		r := runes[i]
		if unicode.IsSpace(r) {
			for i < len(runes) && unicode.IsSpace(runes[i]) {
				i++
			}
			continue
		}
		if r == '`' || r == '~' {
			out = append(out, token{kind: tokSpace, val: " "})
			i++
			continue
		}
		if r == '{' {
			out = append(out, token{kind: tokLBrace, val: "{"})
			i++
			continue
		}
		if r == '}' {
			out = append(out, token{kind: tokRBrace, val: "}"})
			i++
			continue
		}
		if unicode.IsLetter(r) {
			start := i
			for i < len(runes) && (unicode.IsLetter(runes[i]) || runes[i] == '_') {
				if runes[i] == '_' {
					break
				}
				i++
			}
			word := string(runes[start:i])
			// Hancom reads a style word glued to what it styles: rmA is rm A.
			if len(word) > 2 && strings.HasPrefix(word, "rm") {
				roman, word = true, word[2:]
			} else if roman && len(word) > 2 && strings.HasPrefix(word, "it") {
				roman, word = false, word[2:]
			}
			out = append(out, token{kind: tokWord, val: word})
			continue
		}
		if unicode.IsDigit(r) {
			start := i
			for i < len(runes) && (unicode.IsDigit(runes[i]) || runes[i] == '.') {
				i++
			}
			out = append(out, token{kind: tokWord, val: string(runes[start:i])})
			continue
		}
		out = append(out, token{kind: tokPunct, val: string(r)})
		i++
	}
	return out
}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) eof() bool { return p.pos >= len(p.tokens) }

func (p *parser) peek() token { return p.tokens[p.pos] }

func (p *parser) next() token {
	t := p.tokens[p.pos]
	p.pos++
	return t
}

// parseSeq appends terms to parts until a closing brace or the stop word.
func (p *parser) parseSeq(stopWord string, parts []string) []string {
	for !p.eof() {
		t := p.peek()
		if t.kind == tokRBrace {
			break
		}
		if stopWord != "" && t.kind == tokWord && strings.EqualFold(t.val, stopWord) {
			break
		}
		if t.kind == tokSpace {
			p.next()
			if len(parts) > 0 && parts[len(parts)-1] != " " {
				parts = append(parts, " ")
			}
			continue
		}
		if t.kind == tokWord {
			if isStyleWord(t.val) {
				p.next()
				continue
			}
			if p.parseInfix(t.val, &parts) {
				continue
			}
		}
		parts = append(parts, p.parsePrimary())
	}
	return parts
}

// parseInfix handles infix EqEdit operators (over, atop, choose, from, to)
// uniformly across sequences, matrices/cases, eqalign, and pile blocks.
func (p *parser) parseInfix(word string, parts *[]string) bool {
	switch strings.ToLower(word) {
	case "over":
		p.next()
		num := popLastTerm(parts)
		den := p.parseTerm()
		*parts = append(*parts, `\frac{`+num+`}{`+den+`}`)
		return true
	case "atop":
		p.next()
		num := popLastTerm(parts)
		den := p.parseTerm()
		*parts = append(*parts, `{`+num+` \atop `+den+`}`)
		return true
	case "choose":
		p.next()
		num := popLastTerm(parts)
		den := p.parseTerm()
		*parts = append(*parts, `\binom{`+num+`}{`+den+`}`)
		return true
	case "from":
		p.next()
		*parts = append(*parts, `_{`+p.parseArg()+`}`)
		return true
	case "to":
		p.next()
		*parts = append(*parts, `^{`+p.parseArg()+`}`)
		return true
	default:
		return false
	}
}

// parseTerm parses one argument together with its trailing subscripts and superscripts.
func (p *parser) parseTerm() string {
	parts := []string{p.parseArg()}
	for !p.eof() && p.peek().kind == tokPunct && (p.peek().val == "_" || p.peek().val == "^") {
		parts = append(parts, p.parsePrimary())
	}
	return joinLaTeX(parts)
}

// parseArg parses a command argument, skipping explicit spaces and font style words.
func (p *parser) parseArg() string {
	for !p.eof() && (p.peek().kind == tokSpace || p.peek().kind == tokWord && isStyleWord(p.peek().val)) {
		p.next()
	}
	return p.parsePrimary()
}

// parsePrimary parses one unit. It leaves a closing brace for the enclosing group.
func (p *parser) parsePrimary() string {
	if p.eof() || p.peek().kind == tokRBrace {
		return ""
	}
	t := p.next()
	switch t.kind {
	case tokLBrace:
		inner := p.parseSeq("", nil)
		if !p.eof() {
			p.next()
		}
		return joinLaTeX(inner)
	case tokWord:
		return p.parseWord(t.val)
	case tokPunct:
		if t.val == "_" || t.val == "^" {
			return t.val + `{` + p.parseArg() + `}`
		}
		return t.val
	default:
		return t.val
	}
}

// parseWord converts a word that has already been consumed, reading its arguments if any.
func (p *parser) parseWord(word string) string {
	low := strings.ToLower(word)
	switch low {
	case "sqrt", "root":
		// Both forms take an index when "of" follows: sqrt 3 of x.
		idx := p.parseArg()
		if low == "sqrt" && (p.eof() || p.peek().kind != tokWord || !strings.EqualFold(p.peek().val, "of")) {
			return `\sqrt{` + idx + `}`
		}
		if !p.eof() && p.peek().kind == tokWord && strings.EqualFold(p.peek().val, "of") {
			p.next()
		}
		return `\sqrt[` + idx + `]{` + p.parseArg() + `}`
	case "left":
		return p.parseLeftRight()
	case "right":
		// Without a matching left, \right is invalid LaTeX; keep only the delimiter.
		if p.eof() {
			return ""
		}
		return escapeDelim(p.next().val)
	case "matrix", "pmatrix", "bmatrix", "vmatrix", "cases":
		return p.parseEnv(low)
	case "dmatrix":
		return p.parseEnv("vmatrix")
	case "eqalign":
		return p.parseEqAlign()
	case "pile", "cpile":
		return p.parsePile("c")
	case "lpile":
		return p.parsePile("l")
	case "rpile":
		return p.parsePile("r")
	}
	if cmd, ok := accents[low]; ok {
		return cmd + `{` + p.parseArg() + `}`
	}
	if cmd, ok := greekAndSymbols[word]; ok {
		return cmd
	}
	if cmd, ok := greekAndSymbols[low]; ok {
		return cmd
	}
	return word
}

// parseLeftRight parses the rest of a left ... right pair as one term.
// A missing delimiter becomes "." so that the LaTeX pair stays balanced.
func (p *parser) parseLeftRight() string {
	if p.eof() {
		return ""
	}
	open := escapeDelim(p.next().val)
	inner := joinLaTeX(p.parseSeq("right", nil))
	end := "."
	if !p.eof() && p.peek().kind == tokWord {
		p.next()
		if !p.eof() {
			end = escapeDelim(p.next().val)
		}
	}
	return joinLaTeX([]string{`\left` + open, inner, `\right` + end})
}

// parseEnv converts EqEdit matrix/cases blocks ({a & b # c & d}) into LaTeX
// environments (\begin{env} ... \end{env}). "#" separates rows and "&"
// separates columns.
func (p *parser) parseEnv(env string) string {
	for !p.eof() && p.peek().kind == tokSpace {
		p.next()
	}
	if p.eof() || p.peek().kind != tokLBrace {
		return `\begin{` + env + `}\end{` + env + `}`
	}
	p.next() // consume '{'
	var rows []string
	var rowCols []string
	var cell []string
	flushCell := func() {
		rowCols = append(rowCols, strings.TrimSpace(joinLaTeX(cell)))
		cell = nil
	}
	flushRow := func() {
		flushCell()
		rows = append(rows, strings.Join(rowCols, " & "))
		rowCols = nil
	}
	for !p.eof() && p.peek().kind != tokRBrace {
		t := p.peek()
		if t.kind == tokPunct && t.val == "&" {
			p.next()
			flushCell()
			continue
		}
		if t.kind == tokPunct && t.val == "#" {
			p.next()
			flushRow()
			continue
		}
		if t.kind == tokSpace {
			p.next()
			if len(cell) > 0 && cell[len(cell)-1] != " " {
				cell = append(cell, " ")
			}
			continue
		}
		if t.kind == tokWord {
			if isStyleWord(t.val) {
				p.next()
				continue
			}
			if p.parseInfix(t.val, &cell) {
				continue
			}
		}
		cell = append(cell, p.parsePrimary())
	}
	if !p.eof() && p.peek().kind == tokRBrace {
		p.next()
	}
	if len(cell) > 0 || len(rowCols) > 0 {
		flushRow()
	}
	return `\begin{` + env + `}` + strings.Join(rows, ` \\ `) + `\end{` + env + `}`
}

// parseEqAlign handles Hancom's eqalign modifier. When used without braces
// (e.g. "cases {eqalign x & y}"), it acts as a no-op alignment hint. When
// followed by "{...}", it parses "#"-separated rows, dropping empty
// leading/trailing rows produced by Hancom's "eqalign{# x}" padding idiom.
func (p *parser) parseEqAlign() string {
	for !p.eof() && p.peek().kind == tokSpace {
		p.next()
	}
	if p.eof() || p.peek().kind != tokLBrace {
		return ""
	}
	p.next() // consume '{'
	var rows []string
	var cell []string
	flushRow := func() {
		r := strings.TrimSpace(joinLaTeX(cell))
		cell = nil
		if r != "" {
			rows = append(rows, r)
		}
	}
	for !p.eof() && p.peek().kind != tokRBrace {
		t := p.peek()
		if t.kind == tokPunct && t.val == "#" {
			p.next()
			flushRow()
			continue
		}
		if t.kind == tokPunct && t.val == "&" {
			p.next()
			cell = append(cell, " & ")
			continue
		}
		if t.kind == tokSpace {
			p.next()
			if len(cell) > 0 && cell[len(cell)-1] != " " {
				cell = append(cell, " ")
			}
			continue
		}
		if t.kind == tokWord {
			if isStyleWord(t.val) {
				p.next()
				continue
			}
			if p.parseInfix(t.val, &cell) {
				continue
			}
		}
		cell = append(cell, p.parsePrimary())
	}
	if !p.eof() && p.peek().kind == tokRBrace {
		p.next()
	}
	flushRow()
	return strings.Join(rows, ` \\ `)
}

// parsePile converts pile/lpile/rpile/cpile blocks into a single-column LaTeX array.
func (p *parser) parsePile(align string) string {
	for !p.eof() && p.peek().kind == tokSpace {
		p.next()
	}
	if p.eof() || p.peek().kind != tokLBrace {
		return ""
	}
	p.next() // consume '{'
	var rows []string
	var cell []string
	flushRow := func() {
		rows = append(rows, strings.TrimSpace(joinLaTeX(cell)))
		cell = nil
	}
	for !p.eof() && p.peek().kind != tokRBrace {
		t := p.peek()
		if t.kind == tokPunct && t.val == "#" {
			p.next()
			flushRow()
			continue
		}
		if t.kind == tokSpace {
			p.next()
			if len(cell) > 0 && cell[len(cell)-1] != " " {
				cell = append(cell, " ")
			}
			continue
		}
		if t.kind == tokWord {
			if isStyleWord(t.val) {
				p.next()
				continue
			}
			if p.parseInfix(t.val, &cell) {
				continue
			}
		}
		cell = append(cell, p.parsePrimary())
	}
	if !p.eof() && p.peek().kind == tokRBrace {
		p.next()
	}
	if len(cell) > 0 {
		flushRow()
	}
	return `\begin{array}{` + align + `}` + strings.Join(rows, ` \\ `) + `\end{array}`
}

func isStyleWord(word string) bool {
	switch strings.ToLower(word) {
	case "rm", "it", "bold", "boldit", "nobold", "nonitalic":
		return true
	default:
		return false
	}
}

// popLastTerm removes the last term, including the base of any trailing scripts.
func popLastTerm(parts *[]string) string {
	s := *parts
	for len(s) > 0 && s[len(s)-1] == " " {
		s = s[:len(s)-1]
	}
	if len(s) == 0 {
		*parts = s
		return ""
	}
	start := len(s) - 1
	for start > 0 && s[start-1] != " " && (strings.HasPrefix(s[start], "_") || strings.HasPrefix(s[start], "^")) {
		start--
	}
	term := joinLaTeX(s[start:])
	*parts = s[:start]
	return term
}

func escapeDelim(d string) string {
	if strings.EqualFold(d, "none") {
		return "."
	}
	switch d {
	case "{", "}":
		return `\` + d
	default:
		return d
	}
}

func joinLaTeX(parts []string) string {
	var b strings.Builder
	prev := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if needsSpace(prev, part) {
			b.WriteByte(' ')
		}
		b.WriteString(part)
		prev = part
	}
	return strings.ReplaceAll(b.String(), "  ", " ")
}

// needsSpace reports whether prev ends in a LaTeX command that would absorb cur.
func needsSpace(prev, cur string) bool {
	name := strings.TrimRightFunc(prev, isASCIILetter)
	if name == prev || !strings.HasSuffix(name, `\`) {
		return false
	}
	for _, first := range cur {
		return unicode.IsLetter(first)
	}
	return false
}

func isASCIILetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}
