package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const appearancePackage = modulePath + "/usecases/appearance"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheOwnersColourChoice(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/appearance/") || strings.HasPrefix(rel, "drivers/prefsfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/appearance.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, appearancePackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the owner's colour choice, which only the owner's command and its wiring change", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/appearance.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheColourCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "appearance.set") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's colour command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
