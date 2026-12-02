package main

// The spec-set rules (R8, R10–R12, R15) run twice: on the work tree and, for
// a preview, on the archived copy. Both callers must reach them through one
// shared function, so the two runs can never disagree on what they check or
// on how they fail. This test reads the production source (go/ast, no type
// checking) and builds a coarse call graph to prove it.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// specSetRules are the rules a preview reruns on the archived specs.
var specSetRules = []string{"R8", "R10", "R11", "R12", "R15"}

// The two callers: the work-tree check (the root package) and the preview.
const (
	rootPkg    = "."
	previewPkg = "internal/preview"
)

// fn is a production function: its package directory and its name ("F", or
// "T.F" for a method).
type fn struct{ pkg, name string }

func (f fn) String() string { return f.pkg + ":" + f.name }

type callGraph struct {
	funcs     map[fn]bool
	methods   map[string][]fn // method name -> every method so named
	edges     map[fn][]fn
	producers map[fn][]string // function -> spec-set rules it names
}

func TestSpecRulesHaveOneEntryPoint(t *testing.T) {
	g := parseProduction(t)

	named := map[string]bool{}
	for f, rules := range g.producers {
		for _, r := range rules {
			named[r] = true
		}
		if f.pkg == rootPkg || f.pkg == previewPkg {
			t.Errorf("%s names %s itself; the spec-set rules belong behind the shared function, not in a caller", f, strings.Join(rules, ", "))
		}
	}
	for _, r := range specSetRules {
		if !named[r] {
			t.Fatalf("no production function names %q; the test cannot find the spec-set rules", r)
		}
	}

	reach := map[fn]bool{}
	var visiting = map[fn]bool{}
	var reaches func(f fn) bool
	reaches = func(f fn) bool {
		if v, ok := reach[f]; ok {
			return v
		}
		if visiting[f] {
			return false
		}
		visiting[f] = true
		v := len(g.producers[f]) > 0
		for _, c := range g.edges[f] {
			if reaches(c) {
				v = true
			}
		}
		visiting[f] = false
		reach[f] = v
		return v
	}

	entries := map[fn]map[string]bool{} // shared function -> caller packages
	for f := range g.funcs {
		if f.pkg != rootPkg && f.pkg != previewPkg {
			continue
		}
		for _, c := range g.edges[f] {
			if c.pkg == rootPkg || c.pkg == previewPkg || !reaches(c) {
				continue
			}
			if entries[c] == nil {
				entries[c] = map[string]bool{}
			}
			entries[c][f.pkg] = true
		}
	}
	var names []string
	for e := range entries {
		names = append(names, e.String())
	}
	sort.Strings(names)
	if len(entries) != 1 {
		t.Fatalf("the work-tree check and the preview reach the spec-set rules (%s) through %d functions, want exactly one shared function: %s",
			strings.Join(specSetRules, ", "), len(entries), strings.Join(names, ", "))
	}
	for e, callers := range entries {
		if !callers[rootPkg] || !callers[previewPkg] {
			t.Errorf("%s must be called by both the work-tree check (%s) and the preview (%s)", e, rootPkg, previewPkg)
		}
	}
}

// parseProduction parses every non-test .go file of the module (testdata and
// hidden directories excluded) into a call graph. Edges are over-approximate:
// a reference to a package-level function counts as a call, and a method call
// x.M() is an edge to every method named M.
func parseProduction(t *testing.T) *callGraph {
	t.Helper()
	module := modulePath(t)
	if _, err := os.Stat(filepath.FromSlash(previewPkg)); err != nil {
		t.Fatalf("the preview lives in %s: %v", previewPkg, err)
	}
	g := &callGraph{funcs: map[fn]bool{}, methods: map[string][]fn{}, edges: map[fn][]fn{}, producers: map[fn][]string{}}
	fset := token.NewFileSet()
	type parsed struct {
		pkg  string
		file *ast.File
	}
	var files []parsed
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, parsed{pkg: filepath.ToSlash(filepath.Dir(p)), file: f})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Pass 1: every function and method, and package-level names whose value
	// spells a spec-set rule (a constant standing for the literal).
	ruleConsts := map[fn][]string{}
	for _, p := range files {
		for _, d := range p.file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				f := fn{p.pkg, funcName(d)}
				g.funcs[f] = true
				if d.Recv != nil {
					g.methods[d.Name.Name] = append(g.methods[d.Name.Name], f)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					vs, ok := s.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, v := range vs.Values {
						if rules := rulesIn(v); len(rules) > 0 && i < len(vs.Names) {
							ruleConsts[fn{p.pkg, vs.Names[i].Name}] = rules
						}
					}
				}
			}
		}
	}

	// Pass 2: edges and producers.
	for _, p := range files {
		imports := map[string]string{} // local name -> package directory
		for _, imp := range p.file.Imports {
			ip, _ := strconv.Unquote(imp.Path.Value)
			rel, ok := strings.CutPrefix(ip, module+"/")
			if !ok {
				continue
			}
			name := path.Base(ip)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			imports[name] = rel
		}
		for _, d := range p.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			self := fn{p.pkg, funcName(fd)}
			rules := rulesIn(fd.Body)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					if x, ok := n.X.(*ast.Ident); ok {
						if dir, ok := imports[x.Name]; ok {
							target := fn{dir, n.Sel.Name}
							g.edges[self] = append(g.edges[self], target)
							rules = append(rules, ruleConsts[target]...)
							return false
						}
					}
					g.edges[self] = append(g.edges[self], g.methods[n.Sel.Name]...)
				case *ast.Ident:
					local := fn{p.pkg, n.Name}
					if g.funcs[local] {
						g.edges[self] = append(g.edges[self], local)
					}
					rules = append(rules, ruleConsts[local]...)
				}
				return true
			})
			if len(rules) > 0 {
				slices.Sort(rules)
				g.producers[self] = slices.Compact(rules)
			}
		}
	}
	return g
}

func funcName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return d.Name.Name
	}
	typ := d.Recv.List[0].Type
	for {
		switch x := typ.(type) {
		case *ast.StarExpr:
			typ = x.X
			continue
		case *ast.IndexExpr:
			typ = x.X
			continue
		case *ast.IndexListExpr:
			typ = x.X
			continue
		case *ast.Ident:
			return x.Name + "." + d.Name.Name
		}
		return "?." + d.Name.Name
	}
}

// rulesIn returns the spec-set rule ids spelled as string literals under n.
func rulesIn(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && slices.Contains(specSetRules, s) {
				out = append(out, s)
			}
		}
		return true
	})
	return out
}

func modulePath(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if m, ok := strings.CutPrefix(strings.TrimSpace(l), "module "); ok {
			return strings.TrimSpace(m)
		}
	}
	t.Fatal("go.mod names no module")
	return ""
}
