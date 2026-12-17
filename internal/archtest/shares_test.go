package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const sharesPackage = modulePath + "/usecases/shares"

func TestDesign_OnlyTheOwnersAPIAndTheWiringImportTheShares(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return slices.ContainsFunc([]string{"usecases/shares/", "drivers/httpapi/", "drivers/memory/", "drivers/sqlite/", "drivers/sharefs/", "internal/contract/", "bridges/"}, func(prefix string) bool {
			return strings.HasPrefix(rel, prefix)
		})
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, sharesPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the shares, which only the owner's API, the stores, the file driver and the wiring reach", f.Path)
		}
	}
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheShareCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (lit.Value == `"share.remove"` || lit.Value == `"share.save"`) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	require.Equal(t, []string{"drivers/httpapi/sharesapi.go", "drivers/httpapi/sharesapi.go"}, named)
}
