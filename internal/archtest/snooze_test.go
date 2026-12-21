package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const snoozePackage = modulePath + "/usecases/snooze"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheSnoozeService(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/snooze/") || strings.HasPrefix(rel, "drivers/httpapi/") || strings.HasPrefix(rel, "internal/contract/") || strings.HasPrefix(rel, "bridges/")
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, snoozePackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the snooze service, which only the owner's API and its wiring reach, never a run's tools", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/bridges.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheSnoozeCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (strings.Contains(lit.Value, `"need.snooze"`) || strings.Contains(lit.Value, `"need.wake"`)) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names a snooze command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_OnlyThePushWiringCallsTheUnfilteredNeeds(t *testing.T) {
	t.Parallel()
	var callers []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "UnfilteredNeedsOf" {
				callers = append(callers, f.Path)
			}
			return true
		})
	}
	require.Equal(t, []string{"bridges/push.go"}, callers, "the needs a snooze hides are for the snooze service alone to read")
}
