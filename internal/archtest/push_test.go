package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const pushPackage = modulePath + "/usecases/push"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachThePushService(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/push/") || strings.HasPrefix(rel, "drivers/pushfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/push.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, pushPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the push service, which only the owner's API and its wiring reach, never a run's tools", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/push.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesThePushCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, `"push.`) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names a push command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_OnlyTheAccountItselfRevealsTheFirebaseKeyAndOnlyItsFileDriverNamesItsFile(t *testing.T) {
	t.Parallel()
	var revealed, seen int
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			if call, ok := n.(*ast.SelectorExpr); ok && call.Sel.Name == "Reveal" {
				if key, ok := call.X.(*ast.SelectorExpr); ok && key.Sel.Name == "PrivateKey" {
					revealed++
					if f.Path != "domain/push.go" {
						t.Errorf("%s: reveals the Firebase service account's private key, which only the account itself may to sign a grant", f.Path)
					}
				}
			}
			if lit, ok := n.(*ast.BasicLit); ok && strings.Contains(lit.Value, "service-account.json") {
				seen++
				if !strings.HasPrefix(f.Path, "drivers/pushfile/") {
					t.Errorf("%s: names the file that holds the Firebase key, which only its file driver opens", f.Path)
				}
			}
			return true
		})
	}
	require.NotZero(t, revealed)
	require.NotZero(t, seen)
}
