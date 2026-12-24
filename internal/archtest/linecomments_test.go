package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const lineCommentsPackage = modulePath + "/usecases/linecomments"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheOwnersLineComments(t *testing.T) {
	t.Parallel()
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, lineCommentsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !strings.HasPrefix(f.Path, "drivers/httpapi/") && f.Path != "bridges/bridges.go" {
			t.Errorf("%s: imports the owner's line comments, which only the owner's command and its wiring send", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/bridges.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheLineCommentCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "task.comment") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's comment command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
