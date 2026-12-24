package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const pullWatchPackage = modulePath + "/usecases/pullwatch"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheGitHubWatch(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/pullwatch/") || strings.HasPrefix(rel, "drivers/prefsfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			strings.HasPrefix(rel, "drivers/ghwatch/") || rel == "bridges/pullwatch.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, pullWatchPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the GitHub watch, which only the owner's API and its wiring reach (no gateway tool, prompt or run)", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/pullwatch.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheGitHubCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "github.set") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's GitHub command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_TheGitHubWatchOnlyReads(t *testing.T) {
	t.Parallel()
	var seen int
	for _, f := range production(loadSources(t)) {
		if !strings.HasPrefix(f.Path, "drivers/ghwatch/") {
			continue
		}
		seen++
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(strings.ToLower(lit.Value), "mutation") {
				t.Errorf("%s: the GitHub watch must only read, a mutation would write to the owner's account", f.Path)
			}
			return true
		})
	}
	require.NotZero(t, seen)
}

func TestDesign_OnlyTheOwnersAPINamesTheFixCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "pull.fix") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's fix command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
