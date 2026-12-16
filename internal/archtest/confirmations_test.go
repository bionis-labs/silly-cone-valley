package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const confirmationsPackage = modulePath + "/usecases/confirmations"

func TestDesign_OnlyTheOwnersAPIAndTheWiringImportTheConfirmations(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return slices.ContainsFunc([]string{"usecases/confirmations/", "drivers/httpapi/", "drivers/memory/", "drivers/sqlite/", "internal/contract/", "bridges/"}, func(prefix string) bool {
			return strings.HasPrefix(rel, prefix)
		})
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, confirmationsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the confirmations, which only the owner's commands and the wiring reach", f.Path)
		}
	}
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersDecideCommandRunsAStoredGuardedRequest(t *testing.T) {
	t.Parallel()
	var callers []string
	for _, f := range production(loadSources(t)) {
		if strings.HasPrefix(f.Path, "usecases/confirmations/") || strings.HasPrefix(f.Path, "domain/") {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Decide" || !namesConfirmations(sel.X) {
				return true
			}
			callers = append(callers, f.Path)
			return true
		})
	}
	require.Equal(t, []string{"drivers/httpapi/confirmationsapi.go"}, callers, "a guarded request runs only on the owner's click, through confirmation.decide")
}

func namesConfirmations(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.Ident:
		return strings.Contains(strings.ToLower(x.Name), "confirmation")
	case *ast.SelectorExpr:
		return strings.Contains(strings.ToLower(x.Sel.Name), "confirmation")
	}
	return false
}

func TestDesign_OnlyTheOwnersAPINamesTheConfirmationDecision(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && lit.Value == `"confirmation.decide"` {
				named = append(named, f.Path)
			}
			return true
		})
	}
	require.Equal(t, []string{"drivers/httpapi/confirmationsapi.go"}, named, "the owner's decision on a guarded request is named by no run's tool")
}
