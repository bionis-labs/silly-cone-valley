package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

const maxFunctionLines = 80

func cgoPreamble(file *ast.File) (*ast.CommentGroup, bool) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}
		for _, spec := range gen.Specs {
			imported, ok := spec.(*ast.ImportSpec)
			if !ok || imported.Path.Value != `"C"` {
				continue
			}
			if imported.Doc != nil {
				return imported.Doc, true
			}
			return gen.Doc, true
		}
	}
	return nil, false
}

func allowedComment(text string, importsC, inCgoPreamble bool) bool {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "//go:") || strings.HasPrefix(text, "// shortcut: ") {
		return true
	}
	if name, ok := strings.CutPrefix(text, "//export "); ok {
		return importsC && token.IsIdentifier(name)
	}
	return inCgoPreamble && (strings.HasPrefix(text, "// #include ") || strings.HasPrefix(text, "// #cgo "))
}

func TestStyle_NoCommentsExceptDirectivesAndShortcuts(t *testing.T) {
	t.Parallel()
	for _, f := range loadSources(t) {
		preamble, importsC := cgoPreamble(f.File)
		for _, group := range f.File.Comments {
			for _, c := range group.List {
				if allowedComment(c.Text, importsC, preamble != nil && group == preamble) {
					continue
				}
				text := strings.TrimSpace(c.Text)
				t.Errorf("%s has a comment, rename or restructure instead: %q", f.Fset.Position(c.Pos()), text)
			}
		}
	}
}

func TestStyle_ShortcutMarkersNameTheLimitAndTheUpgradeTrigger(t *testing.T) {
	t.Parallel()
	for _, f := range loadSources(t) {
		for _, group := range f.File.Comments {
			for _, c := range group.List {
				rest, ok := strings.CutPrefix(c.Text, "// shortcut: ")
				if ok && !strings.Contains(rest, ",") {
					t.Errorf("%s shortcut needs the form 'shortcut: <limit>, <when to upgrade>'", f.Fset.Position(c.Pos()))
				}
			}
		}
	}
}

func TestStyle_NoFunctionPassesTheSizeCap(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			lines := f.Fset.Position(fn.End()).Line - f.Fset.Position(fn.Pos()).Line + 1
			if lines > maxFunctionLines {
				t.Errorf("%s: %s has %d lines, the cap is %d", f.Path, fn.Name.Name, lines, maxFunctionLines)
			}
		}
	}
}

var testifyPollers = map[string]bool{
	"Eventually": true, "Eventuallyf": true, "EventuallyWithT": true, "EventuallyWithTf": true, "Never": true, "Neverf": true,
}

func testifyPollingCalls(file *ast.File) []token.Pos {
	var found []token.Pos
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !testifyPollers[sel.Sel.Name] {
			return true
		}
		if pkg, isName := sel.X.(*ast.Ident); isName && pkg.Name == "eventually" {
			return true
		}
		found = append(found, call.Pos())
		return true
	})
	return found
}

func TestStyle_TestsPollWithTheEventuallyHelperNotWithTestifyGoroutines(t *testing.T) {
	t.Parallel()
	for _, f := range loadSources(t) {
		if !f.IsTest {
			continue
		}
		for _, pos := range testifyPollingCalls(f.File) {
			t.Errorf("%s polls with a testify helper, which runs the condition on another goroutine where t.Context and require misbehave once the test ends, use internal/eventually", f.Fset.Position(pos))
		}
	}
}

func TestStyle_ThePollingRuleSeesEveryFormTestifyOffers(t *testing.T) {
	t.Parallel()
	cases := map[string]int{
		"require.Eventually(t, f, d, d)":                  1,
		"require.Eventuallyf(t, f, d, d, \"x\")":          1,
		"assert.EventuallyWithT(t, f, d, d)":              1,
		"require.EventuallyWithTf(t, f, d, d, \"x\")":     1,
		"require.Never(t, f, d, d)":                       1,
		"require.Neverf(t, f, d, d, \"x\")":               1,
		"require.New(t).Eventually(f, d, d)":              1,
		"assert.New(t).Never(f, d, d)":                    1,
		"r := require.New(t); r.EventuallyWithT(f, d, d)": 1,
		"eventually.Until(t, f, d, d)":                    0,
		"eventually.Never(t, f, d, d)":                    0,
		"require.Equal(t, 1, 1)":                          0,
	}
	for body, want := range cases {
		src := "package p\n\nfunc f() {\n\t" + body + "\n}\n"
		file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if got := len(testifyPollingCalls(file)); got != want {
			t.Errorf("%s: found %d polling calls, want %d", body, got, want)
		}
	}
}

func TestStyle_OnlyCgoDirectivesAreExemptFromTheCommentRule(t *testing.T) {
	t.Parallel()
	src := "package p\n\n// #include \"x.h\"\n// prose in the preamble\nimport \"C\"\n\n// #include \"stray.h\"\nfunc f() {}\n"
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	preamble, importsC := cgoPreamble(file)
	if !importsC || preamble == nil || len(file.Comments) != 2 || preamble != file.Comments[0] {
		t.Fatalf("the preamble is not found: %v", preamble)
	}
	if preamble, importsC := cgoPreamble(&ast.File{}); preamble != nil || importsC {
		t.Fatal("a file with no C import has a preamble")
	}
	cases := []struct {
		text     string
		importsC bool
		preamble bool
		want     bool
	}{
		{`// #include "x.h"`, true, true, true},
		{`// #cgo LDFLAGS: -llog`, true, true, true},
		{`// prose in the preamble`, true, true, false},
		{`// # why this works`, true, true, false},
		{`// #define WHY 1`, true, true, false},
		{`/* #include "x.h" */`, true, true, false},
		{`// #include "stray.h"`, true, false, false},
		{`//export Java_x`, true, false, true},
		{`//export Java_x`, false, false, false},
		{`//export any prose`, true, false, false},
		{`// export Java_x`, true, false, false},
		{`//go:build android`, false, false, true},
		{`// shortcut: one, later`, false, false, true},
	}
	for _, c := range cases {
		if got := allowedComment(c.text, c.importsC, c.preamble); got != c.want {
			t.Errorf("%q with import C=%v in the preamble=%v: allowed=%v, want %v", c.text, c.importsC, c.preamble, got, c.want)
		}
	}
}
