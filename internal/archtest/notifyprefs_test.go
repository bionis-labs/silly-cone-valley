package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const notifyPrefsPackage = modulePath + "/usecases/notifyprefs"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheNotificationChoices(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/notifyprefs/") || strings.HasPrefix(rel, "drivers/prefsfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/notifyprefs.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, notifyPrefsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the notification choices, which only the owner's command and snapshot (drivers/httpapi) and their wiring reach, never a run's tools", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/notifyprefs.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheNotificationCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "notify.set") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's notification command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
