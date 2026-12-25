package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Rule identifies one machine-checkable rule from AGENTS.md.
type Rule string

const (
	RuleNoRequire  Rule = "R1" // go.mod has no require directive (§1)
	RuleNoCgo      Rule = "R2" // no import "C" (§1)
	RuleImportArea Rule = "R3" // import allowed for the package area (§1.1)
	RuleNoInit     Rule = "R4" // no func init() in non-test files (§2.6)
	RuleNoDynamic  Rule = "R5" // core: no any, interface{}, or non-xml type switch (§2.4)
	RuleNoPanic    Rule = "R6" // core, adapter: no panic (§2.2)
	RuleNoErrText  Rule = "R8" // core, adapter: no comparison of err.Error() text (§2.2)
	RuleNoAllNil   Rule = "R9" // core, adapter: no return whose results are all nil (§2.3)
)

// implementedRules lists every rule this checker judges. A baseline must
// declare exactly this set in its "@rules" line.
func implementedRules() []Rule {
	return []Rule{RuleNoRequire, RuleNoCgo, RuleImportArea, RuleNoInit, RuleNoDynamic, RuleNoPanic, RuleNoErrText, RuleNoAllNil}
}

// Area is the §1.1 classification of a directory.
type Area int

const (
	AreaCore Area = iota
	AreaAdapter
	AreaTool
)

func (a Area) String() string {
	switch a {
	case AreaAdapter:
		return "adapter"
	case AreaTool:
		return "tool"
	default:
		return "core"
	}
}

// Finding is one rule violation aggregated per (rule, path, detail).
// Key() is the stable identity used by the baseline; Count is how many
// occurrences were found.
type Finding struct {
	Rule   Rule
	Path   string // slash-separated, relative to repo root
	Detail string
	Count  int
}

func (f Finding) Key() string {
	return string(f.Rule) + " " + f.Path + " " + f.Detail
}

// Line renders the finding in baseline syntax ("<key>" or "<key> xN").
func (f Finding) Line() string {
	return withCount(f.Key(), f.Count)
}

func withCount(key string, n int) string {
	if n == 1 {
		return key
	}
	return key + " x" + strconv.Itoa(n)
}

// Report is the deterministic result of one check run.
type Report struct {
	Files    int
	New      []string  // findings outside the baseline, or above the allowed count
	Accepted []Finding // findings covered by the baseline
	Stale    []string  // baseline entries that no longer occur or allow more than found
	Grown    []string  // baseline entries added or raised relative to the previous baseline
}

func (r Report) Passed() bool {
	return len(r.New) == 0 && len(r.Stale) == 0 && len(r.Grown) == 0
}

// link:begin rust-port-imports
// Source of the AGENTS.md §1.1 table. Linked copies elsewhere carry this
// block's hash; run the skills repo linkcheck after editing it.

// classify maps a slash-separated directory (relative to root) to its §1.1 area.
// Unknown directories are core: the strictest area is the fail-closed default.
func classify(dir string) Area {
	if dir == "cmd" || strings.HasPrefix(dir, "cmd/") || dir == "scripts" || strings.HasPrefix(dir, "scripts/") {
		return AreaTool
	}
	switch dir {
	case "internal/convertmcp", "internal/filedel", "internal/gitea":
		return AreaAdapter
	}
	return AreaCore
}

func coreImports() map[string]bool {
	allowed := map[string]bool{}
	for _, p := range []string{
		// Rust std counterparts exist.
		"bufio", "bytes", "embed", "encoding/binary", "encoding/hex", "errors", "fmt",
		"io", "io/fs", "iter", "math", "os", "path", "path/filepath", "sort", "strconv",
		"strings", "sync", "time", "unicode", "unicode/utf16", "unicode/utf8",
		// Format containers: replacement points for the Rust port (§1.1).
		"archive/zip", "compress/flate", "compress/zlib", "encoding/xml",
		"image", "image/color", "image/png",
	} {
		allowed[p] = true
	}
	return allowed
}

func adapterImports() map[string]bool {
	allowed := coreImports()
	for _, p := range []string{"encoding/json", "net/http", "net/url", "os/exec"} {
		allowed[p] = true
	}
	return allowed
}

// link:end rust-port-imports

// isStd reports whether an import path belongs to the Go standard library.
// The module itself is "narak", so "narak/..." is internal, not std.
func isStd(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return first != "narak" && !strings.Contains(first, ".")
}

func checkImport(area Area, imp string) (string, bool) {
	if imp == "C" {
		return "", true // reported by R2
	}
	if first, _, _ := strings.Cut(imp, "/"); first == "narak" {
		return "", true
	}
	if !isStd(imp) {
		return "non-std " + imp, false
	}
	switch area {
	case AreaTool:
		return "", true
	case AreaAdapter:
		if adapterImports()[imp] {
			return "", true
		}
	default:
		if coreImports()[imp] {
			return "", true
		}
	}
	return area.String() + " " + imp, false
}

func skipDir(name string) bool {
	return name == ".git" || name == "testdata" || name == "vendor" || name == "node_modules" ||
		(strings.HasPrefix(name, ".") && name != ".")
}

// collector aggregates findings by key.
type collector struct {
	byKey map[string]*Finding
}

func newCollector() *collector {
	return &collector{byKey: map[string]*Finding{}}
}

func (c *collector) add(rule Rule, path, detail string) {
	f := Finding{Rule: rule, Path: path, Detail: detail}
	if prev, ok := c.byKey[f.Key()]; ok {
		prev.Count++
		return
	}
	f.Count = 1
	c.byKey[f.Key()] = &f
}

func (c *collector) sorted() []Finding {
	out := make([]Finding, 0, len(c.byKey))
	for _, f := range c.byKey {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// scan walks root and returns all findings, sorted by Key.
func scan(root string) ([]Finding, int, error) {
	col := newCollector()
	files := 0

	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, 0, fmt.Errorf("read go.mod: %w", err)
	}
	for i, line := range strings.Split(string(goMod), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "require" {
			col.add(RuleNoRequire, "go.mod", "line "+strconv.Itoa(i+1))
		}
	}

	fset := token.NewFileSet()
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		isTest := strings.HasSuffix(rel, "_test.go")
		files++

		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		area := classify(dir)
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return fmt.Errorf("%s: bad import %s", rel, spec.Path.Value)
			}
			if imp == "C" {
				col.add(RuleNoCgo, rel, `import "C"`)
				continue
			}
			if isTest {
				continue // §1.1 covers non-test code; tests may use any std package.
			}
			if detail, ok := checkImport(area, imp); !ok {
				col.add(RuleImportArea, rel, detail)
			}
		}
		if !isTest {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if ok && fn.Recv == nil && fn.Name.Name == "init" {
					col.add(RuleNoInit, rel, "func init")
				}
			}
			inspectCode(f, area, rel, col)
		}
		return nil
	})
	if walkErr != nil {
		return nil, 0, walkErr
	}
	return col.sorted(), files, nil
}

// parseCount splits an optional trailing "xN" count from baseline fields.
func parseCount(fields []string) ([]string, int, error) {
	last := fields[len(fields)-1]
	if len(last) > 1 && last[0] == 'x' {
		n, err := strconv.Atoi(last[1:])
		if err == nil {
			if n < 1 {
				return nil, 0, fmt.Errorf("count must be >= 1: %q", last)
			}
			return fields[:len(fields)-1], n, nil
		}
	}
	return fields, 1, nil
}

// Baseline is a parsed baseline file.
type Baseline struct {
	Rules   map[Rule]bool  // rules declared by the "@rules" line
	Allowed map[string]int // entry key -> allowed count
}

// loadBaseline reads approved exceptions. It needs exactly one
// "@rules R1 R2 ..." line naming the rules the baseline covers; every other
// non-comment line is "<rule> <path> <detail...> [xN]  # reason" with a
// mandatory reason, and its rule must be declared.
func loadBaseline(path string) (Baseline, error) {
	f, err := os.Open(path)
	if err != nil {
		return Baseline{}, fmt.Errorf("open baseline: %w", err)
	}
	defer f.Close()

	bl := Baseline{Allowed: map[string]int{}}
	allowed := bl.Allowed
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "@rules"); ok {
			if bl.Rules != nil {
				return Baseline{}, fmt.Errorf("baseline line %d: duplicate @rules", n)
			}
			bl.Rules = map[Rule]bool{}
			for _, r := range strings.Fields(rest) {
				bl.Rules[Rule(r)] = true
			}
			continue
		}
		entry, reason, found := strings.Cut(line, "#")
		if !found || strings.TrimSpace(reason) == "" {
			return Baseline{}, fmt.Errorf("baseline line %d: missing '# reason'", n)
		}
		fields := strings.Fields(entry)
		if len(fields) < 3 {
			return Baseline{}, fmt.Errorf("baseline line %d: want '<rule> <path> <detail>'", n)
		}
		fields, count, err := parseCount(fields)
		if err != nil {
			return Baseline{}, fmt.Errorf("baseline line %d: %w", n, err)
		}
		if len(fields) < 3 {
			return Baseline{}, fmt.Errorf("baseline line %d: want '<rule> <path> <detail>'", n)
		}
		if bl.Rules == nil || !bl.Rules[Rule(fields[0])] {
			return Baseline{}, fmt.Errorf("baseline line %d: rule %s not declared by a preceding @rules line", n, fields[0])
		}
		key := strings.Join(fields, " ")
		if _, dup := allowed[key]; dup {
			return Baseline{}, fmt.Errorf("baseline line %d: duplicate %q", n, key)
		}
		allowed[key] = count
	}
	if err := sc.Err(); err != nil {
		return Baseline{}, fmt.Errorf("read baseline: %w", err)
	}
	if bl.Rules == nil {
		return Baseline{}, fmt.Errorf("baseline: missing @rules line")
	}
	return bl, nil
}

// sameRules reports whether the declared set equals the implemented rules.
func sameRules(declared map[Rule]bool) bool {
	impl := implementedRules()
	if len(declared) != len(impl) {
		return false
	}
	for _, r := range impl {
		if !declared[r] {
			return false
		}
	}
	return true
}

// Check scans root and reconciles findings with the baseline.
//
// A finding outside the baseline, or above its allowed count, fails. So does a
// baseline entry that no longer occurs or allows more than found, so the
// baseline is lowered as code is fixed. If prevPath is set, the baseline must
// not add entries or raise counts relative to that previous baseline, except
// for rules the previous baseline did not declare (newly introduced rules).
func Check(root, baselinePath, prevPath string) (Report, error) {
	findings, files, err := scan(root)
	if err != nil {
		return Report{}, err
	}
	cur, err := loadBaseline(baselinePath)
	if err != nil {
		return Report{}, err
	}
	if !sameRules(cur.Rules) {
		return Report{}, fmt.Errorf("baseline @rules must list exactly the implemented rules %v", implementedRules())
	}
	allowed := cur.Allowed
	rep := Report{Files: files}
	found := map[string]int{}
	for _, f := range findings {
		found[f.Key()] = f.Count
		limit, ok := allowed[f.Key()]
		switch {
		case !ok:
			rep.New = append(rep.New, f.Line())
		case f.Count > limit:
			rep.New = append(rep.New, fmt.Sprintf("%s (allowed x%d)", f.Line(), limit))
		default:
			rep.Accepted = append(rep.Accepted, f)
		}
	}
	for key, limit := range allowed {
		got, ok := found[key]
		switch {
		case !ok:
			rep.Stale = append(rep.Stale, withCount(key, limit)+" (no longer occurs: remove)")
		case got < limit:
			rep.Stale = append(rep.Stale, fmt.Sprintf("%s (found x%d: lower the count)", withCount(key, limit), got))
		}
	}
	sort.Strings(rep.Stale)

	if prevPath != "" {
		prev, err := loadBaseline(prevPath)
		if err != nil {
			return Report{}, fmt.Errorf("previous %w", err)
		}
		for key, limit := range allowed {
			rule, _, _ := strings.Cut(key, " ")
			if !prev.Rules[Rule(rule)] {
				continue // rule introduced since prev: its legacy entries may be added once
			}
			before, ok := prev.Allowed[key]
			switch {
			case !ok:
				rep.Grown = append(rep.Grown, withCount(key, limit)+" (added)")
			case limit > before:
				rep.Grown = append(rep.Grown, fmt.Sprintf("%s (raised from x%d)", withCount(key, limit), before))
			}
		}
		sort.Strings(rep.Grown)
	}
	return rep, nil
}

// inspectCode applies the §2 syntax rules (R5, R6, R8, R9) to one non-test file.
func inspectCode(f *ast.File, area Area, rel string, col *collector) {
	if area == AreaTool {
		return
	}
	core := area == AreaCore
	typeParams := typeParamFields(f)
	countAny := func(typ ast.Expr) {
		if core && typ != nil {
			for range countAnyIn(typ) {
				col.add(RuleNoDynamic, rel, "any")
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Field:
			if !typeParams[x] {
				countAny(x.Type)
			}
		case *ast.ValueSpec:
			countAny(x.Type)
		case *ast.TypeSpec:
			countAny(x.Type)
		case *ast.CompositeLit:
			countAny(x.Type)
		case *ast.TypeAssertExpr:
			countAny(x.Type)
		case *ast.InterfaceType:
			if core && (x.Methods == nil || len(x.Methods.List) == 0) {
				col.add(RuleNoDynamic, rel, "interface{}")
			}
		case *ast.TypeSwitchStmt:
			if core && !xmlOnlySwitch(x) {
				col.add(RuleNoDynamic, rel, "type-switch")
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok {
				switch id.Name {
				case "panic":
					col.add(RuleNoPanic, rel, "panic")
				case "any":
					countAny(id) // conversion any(x)
				case "make", "new":
					if len(x.Args) > 0 {
						countAny(x.Args[0])
					}
				}
			}
			if isErrTextCall(x) {
				col.add(RuleNoErrText, rel, "error-text")
			}
		case *ast.BinaryExpr:
			if (x.Op == token.EQL || x.Op == token.NEQ) && (isErrorCall(x.X) || isErrorCall(x.Y)) {
				col.add(RuleNoErrText, rel, "error-text")
			}
		case *ast.ReturnStmt:
			if allNil(x.Results) {
				col.add(RuleNoAllNil, rel, "return-all-nil")
			}
		}
		return true
	})
}

// typeParamFields collects generic type-parameter fields ([T any]); a
// constraint maps to a Rust generic bound and is not a dynamic value.
func typeParamFields(f *ast.File) map[*ast.Field]bool {
	skip := map[*ast.Field]bool{}
	mark := func(fl *ast.FieldList) {
		if fl != nil {
			for _, fd := range fl.List {
				skip[fd] = true
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncType:
			mark(x.TypeParams)
		case *ast.TypeSpec:
			mark(x.TypeParams)
		}
		return true
	})
	return skip
}

// countAnyIn yields once per "any" type name inside a type expression. It does
// not descend into func, struct, or interface types: their fields are visited
// on their own, so descending would count them twice.
func countAnyIn(typ ast.Expr) func(func() bool) {
	return func(yield func() bool) {
		ast.Inspect(typ, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncType, *ast.StructType, *ast.InterfaceType:
				return false
			case *ast.Ident:
				if x.Name == "any" && !yield() {
					return false
				}
			}
			return true
		})
	}
}

// xmlOnlySwitch reports whether every case of a type switch names an
// encoding/xml type (xml.StartElement, *xml.CharData, ...). Such switches are
// dictated by the xml.Token API and are allowed (§2.4).
func xmlOnlySwitch(ts *ast.TypeSwitchStmt) bool {
	for _, stmt := range ts.Body.List {
		cc, ok := stmt.(*ast.CaseClause)
		if !ok {
			return false
		}
		for _, e := range cc.List {
			if star, ok := e.(*ast.StarExpr); ok {
				e = star.X
			}
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "xml" {
				return false
			}
		}
	}
	return true
}

// isErrorCall matches "<expr>.Error()".
func isErrorCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error"
}

// isErrTextCall matches strings.Contains(err.Error(), ...) and similar.
func isErrTextCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "strings" {
		return false
	}
	switch sel.Sel.Name {
	case "Contains", "HasPrefix", "HasSuffix", "EqualFold", "Index", "Compare":
	default:
		return false
	}
	for _, a := range call.Args {
		if isErrorCall(a) {
			return true
		}
	}
	return false
}

// allNil reports whether a return has two or more results and all are nil.
func allNil(results []ast.Expr) bool {
	if len(results) < 2 {
		return false
	}
	for _, r := range results {
		id, ok := r.(*ast.Ident)
		if !ok || id.Name != "nil" {
			return false
		}
	}
	return true
}
