package archtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDesign_OnlyTheOwnersAPIAndTheWiringReadTheWeeklyWrap(t *testing.T) {
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, modulePath+"/usecases/wrap") {
			continue
		}
		importers = append(importers, f.Path)
		allowed := strings.HasPrefix(f.Path, "usecases/wrap/") || strings.HasPrefix(f.Path, "drivers/httpapi/") || f.Path == "bridges/bridges.go"
		require.Truef(t, allowed, "%s imports the weekly wrap, which counts the event log for the owner's page and no run's tool or prompt may reach", f.Path)
	}
	require.Contains(t, importers, "drivers/httpapi/server.go")
}
