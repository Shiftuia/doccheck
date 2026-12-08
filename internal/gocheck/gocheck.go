// Package gocheck reads Go source for the rules that look at comments and
// test functions: comments (go/scanner), which functions the go test tool
// runs (isTestFunc, testingName), whether a test file is one the default
// build would compile, and the process tokens (kfix, round N) a comment must
// not carry.
package gocheck

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Shiftuia/doccheck/v2/internal/ids"
)

// Comment is one // or /* */ comment of a Go file.
type Comment struct {
	Line int
	Text string
}

// Comments returns the comments of a Go source file.
func Comments(filename, src string) []Comment {
	fset := token.NewFileSet()
	file := fset.AddFile(filename, fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	var out []Comment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return out
		}
		if tok == token.COMMENT {
			out = append(out, Comment{Line: fset.Position(pos).Line, Text: lit})
		}
	}
}

// TestingName returns the name a file gives its "testing" import, "." for a
// dot import, or "" when it has none usable.
func TestingName(file *ast.File) string {
	for _, imp := range file.Imports {
		if imp.Path.Value != `"testing"` {
			continue
		}
		if imp.Name == nil {
			return "testing"
		}
		if imp.Name.Name != "_" {
			return imp.Name.Name
		}
	}
	return ""
}

// IsTestFunc reports whether fn is a test the go tool runs: a top-level,
// non-generic func named Test or Test followed by a rune that is not a
// lowercase letter, taking exactly one *testing.T and returning nothing.
// testingName is the file's name for the "testing" import.
func IsTestFunc(fn *ast.FuncDecl, testingName string) bool {
	name := fn.Name.Name
	if testingName == "" || fn.Recv != nil || !strings.HasPrefix(name, "Test") || fn.Type.TypeParams != nil {
		return false
	}
	if rest := name[len("Test"):]; rest != "" {
		if c, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(c) {
			return false
		}
	}
	if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	if testingName == "." {
		id, ok := star.X.(*ast.Ident)
		return ok && id.Name == "T"
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == testingName
}

// ParseFile parses one Go source file with comments attached.
func ParseFile(filename, src string) (*ast.File, error) {
	fset := token.NewFileSet()
	return parser.ParseFile(fset, filename, src, parser.ParseComments)
}

// TestFuncs returns the test functions of one parsed Go file.
func TestFuncs(file *ast.File) []*ast.FuncDecl {
	testing := TestingName(file)
	var out []*ast.FuncDecl
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && IsTestFunc(fn, testing) {
			out = append(out, fn)
		}
	}
	return out
}

// TestCitations returns the ids with prefix cited in the doc comment or body
// of a test function with a non-empty body: a citation elsewhere in the
// file, such as the package comment or a helper, proves nothing by itself,
// and neither does one in a test with an empty body.
func TestCitations(file *ast.File, prefix string, letterSuffix bool) []string {
	testing := TestingName(file)
	var out []string
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || !IsTestFunc(fn, testing) || fn.Body == nil || len(fn.Body.List) == 0 {
			continue
		}
		start, end := fn.Pos(), fn.End()
		if fn.Doc != nil {
			start = fn.Doc.Pos()
		}
		for _, g := range file.Comments {
			if g.Pos() >= start && g.End() <= end {
				out = append(out, ids.CitationIDs(g.Text(), prefix, letterSuffix)...)
			}
		}
	}
	return out
}

// InModule reports whether the go tool sees f as part of this module's
// packages: not under a testdata, "_" or "." directory, and not under a
// nested module (hasGoMod reports whether a directory holds its own
// go.mod).
func InModule(f string, hasGoMod func(dir string) bool) bool {
	for d := path.Dir(f); d != "."; d = path.Dir(d) {
		b := path.Base(d)
		if b == "testdata" || strings.HasPrefix(b, "_") || strings.HasPrefix(b, ".") || hasGoMod(d) {
			return false
		}
	}
	return true
}

// GateBuilds reports whether `go test ./...` would compile f with the
// default build tags and CGO_ENABLED=0: the go/build rules, run from dir.
func GateBuilds(dir, base string) (bool, error) {
	ctxt := build.Default
	ctxt.CgoEnabled = false
	return ctxt.MatchFile(dir, base)
}

// IsTestFile reports whether f counts as a test file for
// go_comments.process_ids_in_tests: a _test.go file, or a .go file under one
// of dirs.
func IsTestFile(f string, dirs []string) bool {
	if strings.HasSuffix(f, "_test.go") {
		return true
	}
	for _, d := range dirs {
		if f == d || strings.HasPrefix(f, d+"/") {
			return true
		}
	}
	return false
}

// HasKfixToken reports whether text mentions "kfix" as a token: not
// preceded by a letter, digit or "_" and not followed by an ASCII letter,
// case-insensitively.
func HasKfixToken(text string) bool {
	lower := strings.ToLower(text)
	const needle = "kfix"
	for i := 0; ; {
		j := strings.Index(lower[i:], needle)
		if j < 0 {
			return false
		}
		at := i + j
		end := at + len(needle)
		beforeOK := at == 0 || !ids.IsAlnum(lower[at-1])
		afterOK := end == len(lower) || !isASCIIAlpha(lower[end])
		if beforeOK && afterOK {
			return true
		}
		i = at + 1
	}
}

func isASCIIAlpha(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// RoundTokens returns every case-insensitive "round <digits>" token in text:
// the word "round", one or more spaces or tabs, then digits ending a word.
func RoundTokens(text string) []string {
	lower := strings.ToLower(text)
	var out []string
	const kw = "round"
	for i := 0; ; {
		j := strings.Index(lower[i:], kw)
		if j < 0 {
			return out
		}
		at := i + j
		if at > 0 && ids.IsAlnum(lower[at-1]) {
			i = at + 1
			continue
		}
		p := at + len(kw)
		spaces := 0
		for p < len(lower) && (lower[p] == ' ' || lower[p] == '\t') {
			p++
			spaces++
		}
		if spaces > 0 {
			q := p
			for q < len(lower) && lower[q] >= '0' && lower[q] <= '9' {
				q++
			}
			if q > p && (q == len(lower) || !ids.IsAlnum(lower[q])) {
				out = append(out, text[at:q])
				i = q
				continue
			}
		}
		i = at + 1
	}
}

// Dir is filepath.Dir for a slash-separated path, native to the OS, for
// go/build which wants an OS directory path.
func Dir(root, f string) string {
	return filepath.Join(root, filepath.FromSlash(path.Dir(f)))
}

// TestTokens returns the TestXxx tokens of a line (R23), a trailing "*" kept
// as a prefix wildcard.
func TestTokens(l string) []string {
	var out []string
	for i := 0; ; {
		j := strings.Index(l[i:], "Test")
		if j < 0 {
			return out
		}
		at := i + j
		k := at + len("Test")
		i = k
		if at > 0 && ids.IsAlnum(l[at-1]) || k >= len(l) || !startsTestName(l[k]) {
			continue
		}
		for k < len(l) && ids.IsAlnum(l[k]) {
			k++
		}
		if k < len(l) && l[k] == '*' {
			k++
		}
		out = append(out, l[at:k])
		i = k
	}
}

// startsTestName reports whether b may follow "Test" in a name the go tool
// runs: anything but a lowercase letter, here an upper-case letter, a digit
// or an underscore.
func startsTestName(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// MatchingTests returns the directories holding the named test, or any test
// the name prefixes when it ends in "*".
func MatchingTests(where map[string][]string, name string) []string {
	prefix, wild := strings.CutSuffix(name, "*")
	if !wild {
		return where[name]
	}
	var out []string
	for n, dirs := range where {
		if strings.HasPrefix(n, prefix) {
			out = append(out, dirs...)
		}
	}
	return out
}

// AnyDirIs reports whether one of dirs is pkg or ends in "/"+pkg.
func AnyDirIs(dirs []string, pkg string) bool {
	for _, d := range dirs {
		if d == pkg || strings.HasSuffix(d, "/"+pkg) {
			return true
		}
	}
	return false
}

// HeadingPackages reads the trailing "(pkg: TestA, TestB; pkg2: TestC)" list
// of a scenario heading and maps each named test to its package.
func HeadingPackages(l string) map[string]string {
	out := map[string]string{}
	open := strings.LastIndexByte(l, '(')
	if open < 0 {
		return out
	}
	list, _, _ := strings.Cut(l[open+1:], ")")
	for _, seg := range strings.Split(list, ";") {
		pkg, names, ok := strings.Cut(seg, ":")
		if !ok {
			continue
		}
		for _, name := range TestTokens(names) {
			out[name] = strings.TrimSpace(pkg)
		}
	}
	return out
}
