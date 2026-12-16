package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const ownerPackage = modulePath + "/usecases/owner"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheOwnersFigure(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/owner/") || strings.HasPrefix(rel, "drivers/httpapi/") || rel == "bridges/bridges.go" || rel == "internal/contract/store.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, ownerPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the owner's figure, which only the owner's command and snapshot (drivers/httpapi) and their wiring reach, never a run's tools", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/bridges.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersServiceSavesTheOwnerAndOnlyTheOwnersAPINamesItsCommand(t *testing.T) {
	t.Parallel()
	var named, saved []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if strings.Contains(n.Value, "owner.set_look") {
					named = append(named, f.Path)
				}
			case *ast.CallExpr:
				if name := calledName(n); name == "SaveOwner" || name == "ChangeLook" {
					saved = append(saved, f.Path)
				}
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's look command, which no run's tool may reach", path)
	}
	for _, path := range saved {
		require.Truef(t, strings.HasPrefix(path, "usecases/owner/") || path == "drivers/httpapi/ownerapi.go" || path == "internal/contract/owner.go", "%s changes the owner's look, which only the owner's command does", path)
	}
	require.NotEmpty(t, named)
	require.NotEmpty(t, saved)
}
