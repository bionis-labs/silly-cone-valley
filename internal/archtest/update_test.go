package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const updatePackage = modulePath + "/usecases/update"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheUpdater(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/update/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/update.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, updatePackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the updater, which only the owner's API and its wiring reach (no gateway tool, prompt or run)", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/update.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheUpdateCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "update.install") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's update command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_OnlyTheReleaseAndBrewDriversNameTheirHostAndCask(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return true
			}
			if strings.Contains(lit.Value, "api.github.com") {
				require.Truef(t, strings.HasPrefix(f.Path, "drivers/githubrelease/"), "%s names the release host", f.Path)
			}
			if strings.Contains(lit.Value, "bionis-labs/tap") {
				require.Truef(t, strings.HasPrefix(f.Path, "drivers/brewupgrade/"), "%s names the Homebrew cask", f.Path)
			}
			return true
		})
	}
}
