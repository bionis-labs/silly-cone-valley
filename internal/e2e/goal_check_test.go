package e2e_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func parsedGoFiles(dir string) ([]*ast.File, []string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	var names []string
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, nil, fmt.Errorf("%s does not parse: %w", filepath.Base(path), err)
		}
		files = append(files, file)
		names = append(names, filepath.Base(path))
	}
	return files, names, nil
}

func returnsLiteral(fn *ast.FuncDecl, want string) bool {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	lit, ok := ret.Results[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	got, err := strconv.Unquote(lit.Value)
	return err == nil && got == want
}

func versionFunctionReturns(dir, want string) error {
	files, names, err := parsedGoFiles(dir)
	if err != nil {
		return err
	}
	for i, file := range files {
		if strings.HasSuffix(names[i], "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "Version" && returnsLiteral(fn, want) {
				return nil
			}
		}
	}
	return fmt.Errorf("no function Version in %s returns %q as its only statement", dir, want)
}

func someTestCallsVersion(dir string) bool {
	files, names, err := parsedGoFiles(dir)
	if err != nil {
		return false
	}
	for i, file := range files {
		if !strings.HasSuffix(names[i], "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			called := false
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "Version" {
						called = true
					}
				}
				return !called
			})
			if called {
				return true
			}
		}
	}
	return false
}

func writeGo(t *testing.T, dir, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
}

func TestVersionFunctionReturns_ReadsTheFunctionBodyNotAnyStringInTheFiles(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		files map[string]string
		ok    bool
	}{
		"the function returns it": {map[string]string{"v.go": "package p\n\nfunc Version() string { return \"1.0.0\" }\n"}, true},
		"the function returns another version while a comment and a constant hold 1.0.0": {map[string]string{
			"v.go": "package p\n\n// returns \"1.0.0\"\nconst old = \"1.0.0\"\n\nfunc Version() string { return \"2.0.0\" }\n",
		}, false},
		"only a test holds the literal":          {map[string]string{"v_test.go": "package p\n\nfunc Version() string { return \"1.0.0\" }\n"}, false},
		"a method is not the function":           {map[string]string{"v.go": "package p\n\ntype T struct{}\n\nfunc (T) Version() string { return \"1.0.0\" }\n"}, false},
		"the function computes it":               {map[string]string{"v.go": "package p\n\nfunc Version() string { return \"1.\" + \"0.0\" }\n"}, false},
		"a file that does not parse is an error": {map[string]string{"v.go": "package p\n\nfunc Version( {"}, false},
		"it may live in any file":                {map[string]string{"a.go": "package p\n", "z.go": "package p\n\nfunc Version() string {\n\treturn \"1.0.0\"\n}\n"}, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, body := range c.files {
				writeGo(t, dir, file, body)
			}

			err := versionFunctionReturns(dir, "1.0.0")

			if c.ok {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestSomeTestCallsVersion_NeedsATestFunctionThatCallsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeGo(t, dir, "v_test.go", "package p\n\nimport \"testing\"\n\nfunc helper() { Version() }\n\nfunc TestOther(t *testing.T) {}\n")
	require.False(t, someTestCallsVersion(dir), "a helper that is not a test does not count")
	writeGo(t, dir, "w_test.go", "package p\n\nimport \"testing\"\n\nfunc TestVersion(t *testing.T) {\n\tif Version() != \"1.0.0\" {\n\t\tt.Fatal(\"x\")\n\t}\n}\n")
	require.True(t, someTestCallsVersion(dir))
}
