package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	phonesPackage  = modulePath + "/usecases/phones"
	sshfilePackage = modulePath + "/drivers/sshfile"
)

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachThePhoneKeyService(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/phones/") || strings.HasPrefix(rel, "usecases/pairing/") || strings.HasPrefix(rel, "drivers/httpapi/") || rel == "bridges/phones.go" || rel == "bridges/pairing.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, phonesPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the phone key service, which only the owner's command and its wiring reach", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/phones.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyThePhoneWiringOpensTheSSHKeyFile(t *testing.T) {
	t.Parallel()
	var importers []string
	for _, f := range production(loadSources(t)) {
		if slices.Contains(f.ImportPath, sshfilePackage) {
			importers = append(importers, f.Path)
		}
	}
	require.Equal(t, []string{"bridges/phones.go"}, importers, "only the wiring of the phone key service may touch the file that lets someone log in to this Mac")
}

func TestDesign_OnlyTheOwnersAPIAndTheConfirmationTextNameThePhoneKeyCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (strings.Contains(lit.Value, "phone.pair_allow") || strings.Contains(lit.Value, "phone.remove")) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/") || path == "domain/guarded.go", "%s names a phone key command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_OnlyTheSSHKeyFileDriverNamesTheFileThatLetsSomeoneLogIn(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "authorized_keys") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/sshfile/"), "%s names the file that lets someone log in to this Mac, which only the key file driver opens", path)
	}
	require.NotEmpty(t, named)
}
