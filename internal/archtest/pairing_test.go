package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	pairingPackage  = modulePath + "/usecases/pairing"
	pairnetPackage  = modulePath + "/drivers/pairnet"
	sshprobePackage = modulePath + "/drivers/sshprobe"
)

func importersOf(t *testing.T, pkg string) []string {
	t.Helper()
	var importers []string
	for _, f := range production(loadSources(t)) {
		if slices.Contains(f.ImportPath, pkg) {
			importers = append(importers, f.Path)
		}
	}
	return importers
}

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachThePairingSession(t *testing.T) {
	t.Parallel()
	importers := importersOf(t, pairingPackage)
	for _, path := range importers {
		allowed := strings.HasPrefix(path, "usecases/pairing/") || strings.HasPrefix(path, "drivers/httpapi/") || path == "bridges/pairing.go" || path == "bridges/bridges.go"
		require.Truef(t, allowed, "%s imports the pairing session, which only the owner's commands and their wiring reach", path)
	}
	require.Contains(t, importers, "bridges/pairing.go")
	require.Contains(t, importers, "drivers/httpapi/pairingapi.go")
}

func TestDesign_OnlyThePairingWiringOpensThePairingWireAndTheSSHProbe(t *testing.T) {
	t.Parallel()
	pairnet := importersOf(t, pairnetPackage)
	for _, path := range pairnet {
		require.Truef(t, strings.HasPrefix(path, "drivers/pairnet/") || path == "bridges/pairing.go" || strings.HasPrefix(path, "bridges/mobilelink/"), "%s imports the pairing wire, which only the pairing wiring and the phone's link may", path)
	}
	require.Contains(t, pairnet, "bridges/pairing.go")
	require.Equal(t, []string{"bridges/pairing.go"}, importersOf(t, sshprobePackage), "only the pairing wiring may ask the running sshd for its host keys")
}

func TestDesign_OnlyTheOwnersAPIAndTheConfirmationTextNameThePairingCommands(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"phone.pair_start", "phone.pair_cancel", "phone.pair_allow"} {
		var named []string
		for _, f := range production(loadSources(t)) {
			ast.Inspect(f.File, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if ok && strings.Contains(lit.Value, command) {
					named = append(named, f.Path)
				}
				return true
			})
		}
		for _, path := range named {
			require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/") || (command == "phone.pair_allow" && path == "domain/guarded.go"), "%s names %s, which no run's tool may reach", path, command)
		}
		require.NotEmpty(t, named, command)
	}
}
