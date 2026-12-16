package archtest

import (
	"go/ast"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDesign_OnlyTheOwnersAPIOpensAnAddressInTheBrowser(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/records/") || strings.HasPrefix(rel, "drivers/httpapi/")
	}
	seen := map[string]bool{}
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if n.Sel.Name == "OpenLink" || n.Sel.Name == "OpenSource" {
					seen[n.Sel.Name] = true
					require.Truef(t, allowed(f.Path), "%s calls %s, which sends an address to the owner's browser and only the owner's commands reach", f.Path, n.Sel.Name)
				}
			case *ast.BasicLit:
				if n.Value == `"link.open"` || n.Value == `"record.open_source"` {
					require.Truef(t, strings.HasPrefix(f.Path, "drivers/httpapi/"), "%s names %s, which no run's tool may reach", f.Path, n.Value)
				}
			}
			return true
		})
	}
	require.True(t, seen["OpenLink"] && seen["OpenSource"], "the pin guards nothing")
}

func TestDesign_OnlyTheOwnersAPIReadsTheCity(t *testing.T) {
	t.Parallel()
	seen := false
	for _, f := range production(loadSources(t)) {
		for _, imported := range f.ImportPath {
			if imported != modulePath+"/usecases/city" {
				continue
			}
			seen = true
			allowed := strings.HasPrefix(f.Path, "usecases/city/") || strings.HasPrefix(f.Path, "drivers/httpapi/") || strings.HasPrefix(f.Path, "drivers/gitrepo/") || strings.HasPrefix(f.Path, "drivers/folderfs/") || f.Path == "bridges/bridges.go"
			require.Truef(t, allowed, "%s imports the city, which scans a project's files for the owner's page and no run's tool or prompt may reach", f.Path)
		}
	}
	require.True(t, seen, "the pin guards nothing")
}
