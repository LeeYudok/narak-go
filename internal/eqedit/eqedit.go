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
	"rightarrow": `\rightarrow`, "leftarrow": `\leftarrow`, "leftrightarrow": `\leftrightarrow`,
	"Rightarrow": `\Rightarrow`, "Leftarrow": `\Leftarrow`, "Leftrightarrow": `\Leftrightarrow`,
	"deg": `^\circ`, "circ": `\circ`, "angle": `\angle`, "perp": `\perp`, "parallel": `\parallel`,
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
	parts := p.parseSeq("")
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
			out = append(out, token{kind: tokWord, val: string(runes[start:i])})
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

func (p *parser) parseSeq(stopPunct string) []string {
	var parts []string
	for !p.eof() {
		t := p.peek()
		if t.kind == tokRBrace {
			break
		}
		if stopPunct != "" && t.kind == tokWord && strings.EqualFold(t.val, stopPunct) {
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
			low := strings.ToLower(t.val)
			switch low {
			case "rm", "it", "bold", "boldit", "nobold", "nonitalic":
				p.next()
				continue
			case "over":
				p.next()
				num := popLastTerm(&parts)
				den := p.parsePrimary()
				parts = append(parts, `\frac{`+num+`}{`+den+`}`)
				continue
			case "sqrt":
				p.next()
				arg := p.parsePrimary()
				parts = append(parts, `\sqrt{`+arg+`}`)
				continue
			case "root":
				p.next()
				idx := p.parsePrimary()
				if !p.eof() && p.peek().kind == tokWord && strings.EqualFold(p.peek().val, "of") {
					p.next()
				}
				rad := p.parsePrimary()
				parts = append(parts, `\sqrt[`+idx+`]{`+rad+`}`)
				continue
			case "left":
				p.next()
				if !p.eof() {
					delim := escapeDelim(p.next().val)
					parts = append(parts, `\left`+delim)
				}
				continue
			case "right":
				p.next()
				if !p.eof() {
					delim := escapeDelim(p.next().val)
					parts = append(parts, `\right`+delim)
				}
				continue
			case "from":
				p.next()
				arg := p.parsePrimary()
				parts = append(parts, `_{`+arg+`}`)
				continue
			case "to":
				p.next()
				arg := p.parsePrimary()
				parts = append(parts, `^{`+arg+`}`)
				continue
			}
			if cmd, ok := accents[low]; ok {
				p.next()
				arg := p.parsePrimary()
				parts = append(parts, cmd+`{`+arg+`}`)
				continue
			}
		}
		parts = append(parts, p.parsePrimary())
	}
	return parts
}

func (p *parser) parsePrimary() string {
	if p.eof() {
		return ""
	}
	t := p.next()
	switch t.kind {
	case tokLBrace:
		inner := p.parseSeq("")
		if !p.eof() && p.peek().kind == tokRBrace {
			p.next()
		}
		return joinLaTeX(inner)
	case tokWord:
		if cmd, ok := greekAndSymbols[t.val]; ok {
			return cmd
		}
		if cmd, ok := greekAndSymbols[strings.ToLower(t.val)]; ok {
			return cmd
		}
		return t.val
	case tokPunct:
		if t.val == "_" || t.val == "^" {
			return t.val + `{` + p.parsePrimary() + `}`
		}
		return t.val
	case tokSpace:
		return " "
	default:
		return t.val
	}
}

func popLastTerm(parts *[]string) string {
	s := *parts
	for len(s) > 0 && s[len(s)-1] == " " {
		s = s[:len(s)-1]
	}
	if len(s) == 0 {
		*parts = s
		return ""
	}
	last := s[len(s)-1]
	*parts = s[:len(s)-1]
	return last
}

func escapeDelim(d string) string {
	switch d {
	case "{", "}":
		return `\` + d
	default:
		return d
	}
}

func joinLaTeX(parts []string) string {
	var b strings.Builder
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i > 0 && part != " " {
			prev := parts[i-1]
			if needsSpace(prev, part) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(part)
	}
	return strings.ReplaceAll(b.String(), "  ", " ")
}

func needsSpace(prev, cur string) bool {
	if prev == "" || cur == "" || prev == " " || cur == " " {
		return false
	}
	last := rune(prev[len(prev)-1])
	first := rune(cur[0])
	if strings.HasPrefix(prev, `\`) && unicode.IsLetter(last) && unicode.IsLetter(first) {
		return true
	}
	return false
}
