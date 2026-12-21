package httpapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func dispatchedCommands(t *testing.T) (switched, compared []string) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || file == "guards.go" {
			continue
		}
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		require.NoError(t, err)
		ast.Inspect(parsed, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.SwitchStmt:
				if isRequestType(node.Tag) {
					for _, clause := range node.Body.List {
						for _, expr := range clause.(*ast.CaseClause).List {
							switched = append(switched, unquoted(t, expr))
						}
					}
				}
			case *ast.BinaryExpr:
				if node.Op != token.EQL && node.Op != token.NEQ {
					break
				}
				if isRequestType(node.X) {
					compared = append(compared, unquoted(t, node.Y))
				}
				if isRequestType(node.Y) {
					compared = append(compared, unquoted(t, node.X))
				}
			}
			return true
		})
	}
	slices.Sort(compared)
	return switched, slices.Compact(compared)
}

func unquoted(t *testing.T, expr ast.Expr) string {
	t.Helper()
	literal, err := strconv.Unquote(expr.(*ast.BasicLit).Value)
	require.NoError(t, err)
	return literal
}

func isRequestType(tag ast.Expr) bool {
	selector, ok := tag.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Type" {
		return false
	}
	owner, ok := selector.X.(*ast.Ident)
	return ok && owner.Name == "req"
}

func commandsOfHello(t *testing.T, h *harness) []string {
	t.Helper()
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	var listed []string
	for _, name := range hello.Capabilities {
		if strings.HasPrefix(name, "snapshot.") || name == "live.run" {
			continue
		}
		listed = append(listed, name)
	}
	slices.Sort(listed)
	return listed
}

func TestHello_CapabilitiesListEveryCommandOfTheTablesAndNothingElseDispatchesOutsideThem(t *testing.T) {
	h := start(t)

	listed := commandsOfHello(t, h)
	switched, compared := dispatchedCommands(t)

	require.Len(t, listed, 106)
	require.Empty(t, switched, "a command is added to a command table, never to a switch on the request type, or it would be missing from the capabilities")
	for _, name := range compared {
		require.Contains(t, listed, name, "a comparison with the request type names a command that is not in a table")
	}
	require.Equal(t, listed, slices.Sorted(slices.Values(listed)))
}
