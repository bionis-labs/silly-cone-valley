package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const knowledgePackage = modulePath + "/usecases/knowledge"

func knowledgeOwnersAPI(rel string) bool {
	return strings.HasPrefix(rel, "usecases/knowledge/") || strings.HasPrefix(rel, "drivers/httpapi/")
}

func TestDesign_OnlyTheOwnersAPIDeletesOrRestoresAKnowledgeEntry(t *testing.T) {
	t.Parallel()
	var callers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, knowledgePackage) && !strings.HasPrefix(f.Path, "usecases/knowledge/") {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if ok && (sel.Sel.Name == "Delete" || sel.Sel.Name == "Restore") {
				callers = append(callers, f.Path)
				if !knowledgeOwnersAPI(f.Path) {
					t.Errorf("%s: names the knowledge service's %s, which only the owner's commands reach: an agent retires an entry, only the owner deletes or restores one", f.Path, sel.Sel.Name)
				}
			}
			return true
		})
	}
	require.Contains(t, callers, "drivers/httpapi/knowledgeapi.go")
}

func TestDesign_TheGatewayReachesKnowledgeOnlyThroughItsOwnPort(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if strings.HasPrefix(f.Path, "drivers/mcpgateway/") && slices.Contains(f.ImportPath, knowledgePackage) {
			t.Errorf("%s: imports the knowledge service, so a tool could reach Delete or Restore; the gateway keeps and retires entries through its own two-method port", f.Path)
		}
	}
}

func TestDesign_OnlyTheOwnersAPINamesTheKnowledgeCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.HasPrefix(lit.Value, `"knowledge.`) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names an owner's knowledge command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
