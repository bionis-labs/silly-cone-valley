package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const asksPackage = modulePath + "/usecases/asks"

func TestDesign_OnlyTheOwnersAPIAndTheWiringImportTheAsks(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return slices.ContainsFunc([]string{"usecases/asks/", "drivers/httpapi/", "drivers/memory/", "drivers/sqlite/", "internal/contract/", "bridges/"}, func(prefix string) bool {
			return strings.HasPrefix(rel, prefix)
		})
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, asksPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the asks, which only the owner's commands and the wiring reach; a run's tools see only mcpgateway.Asker", f.Path)
		}
	}
	require.Contains(t, importers, "drivers/httpapi/asksapi.go")
}

func TestDesign_OnlyTheOwnersCommandsAnswerOrDismissAnAsk(t *testing.T) {
	t.Parallel()
	var callers []string
	for _, f := range production(loadSources(t)) {
		if strings.HasPrefix(f.Path, "usecases/asks/") || strings.HasPrefix(f.Path, "domain/") {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Answer" && sel.Sel.Name != "Dismiss") || !namesAsks(sel.X) {
				return true
			}
			callers = append(callers, f.Path)
			if f.Path != "drivers/httpapi/asksapi.go" {
				t.Errorf("%s: %s an ask, which only the owner's command table does", f.Path, strings.ToLower(sel.Sel.Name)+"s")
			}
			return true
		})
	}
	require.ElementsMatch(t, []string{"drivers/httpapi/asksapi.go", "drivers/httpapi/asksapi.go"}, callers)
}

func namesAsks(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.Ident:
		return strings.Contains(strings.ToLower(x.Name), "ask")
	case *ast.SelectorExpr:
		return strings.Contains(strings.ToLower(x.Sel.Name), "ask")
	}
	return false
}

func TestDesign_OnlyTheOwnersAPINamesTheAskDecisionCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (lit.Value == `"ask.answer"` || lit.Value == `"ask.dismiss"`) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Equalf(t, "drivers/httpapi/asksapi.go", path, "%s names the owner's answer to an ask, which no run's tool may reach", path)
	}
	require.Len(t, named, 2)
}

func TestDesign_TheGatewaysAskerAsksWithdrawsAndAnswersOnlyAColleague(t *testing.T) {
	t.Parallel()
	var methods []string
	for _, f := range production(loadSources(t)) {
		if f.Path != "drivers/mcpgateway/asktools.go" {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok || spec.Name.Name != "Asker" {
				return true
			}
			for _, m := range spec.Type.(*ast.InterfaceType).Methods.List {
				for _, name := range m.Names {
					methods = append(methods, name.Name)
				}
			}
			return false
		})
	}
	require.Equal(t, []string{"Ask", "Withdraw", "AnswerAs"}, methods, "a run's ask tools create and withdraw an ask and answer a colleague's question handed to the run's own persona, and nothing else: the owner's answer and dismissal stay out of reach")
}
