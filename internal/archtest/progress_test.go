package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const progressPackage = modulePath + "/usecases/progress"

func TestDesign_OnlyTheWiringTheOwnersReadsAndTheStoresImportTheProgress(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return slices.ContainsFunc([]string{"usecases/progress/", "drivers/httpapi/", "internal/contract/", "bridges/"}, func(prefix string) bool {
			return strings.HasPrefix(rel, prefix)
		})
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, progressPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the progress, which only the wiring and the owner's reads reach; a run keeps its list through mcpgateway.ProgressKeeper", f.Path)
		}
	}
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheProgressServiceKeepsAList(t *testing.T) {
	t.Parallel()
	var callers []string
	for _, f := range production(loadSources(t)) {
		if strings.HasPrefix(f.Path, "internal/contract/") {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetProgress" {
				callers = append(callers, f.Path)
			}
			return true
		})
	}
	require.Equal(t, []string{"usecases/progress/progress.go"}, callers, "a list is written only by the gateway's task_progress through the progress service, never by a command")
}

func TestDesign_TheOwnersAPIOnlyReadsTheLists(t *testing.T) {
	t.Parallel()
	reads := []string{"OfPersonas", "OfTasks", "OfTask"}
	var used []string
	for _, f := range production(loadSources(t)) {
		if !strings.HasPrefix(f.Path, "drivers/httpapi/") {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			owner, ok := sel.X.(*ast.SelectorExpr)
			if !ok || owner.Sel.Name != "Progress" {
				return true
			}
			used = append(used, sel.Sel.Name)
			if !slices.Contains(reads, sel.Sel.Name) {
				t.Errorf("%s: calls Progress.%s; the owner's API reads the lists and never writes one", f.Path, sel.Sel.Name)
			}
			return true
		})
	}
	require.ElementsMatch(t, reads, slices.Compact(slices.Sorted(slices.Values(used))))
}
