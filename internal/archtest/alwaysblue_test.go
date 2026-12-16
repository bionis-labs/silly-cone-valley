package archtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const alwaysBluePackage = modulePath + "/usecases/alwaysblue"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheAlwaysBlueBoard(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/alwaysblue/") || strings.HasPrefix(rel, "drivers/boardfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/alwaysblue.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, alwaysBluePackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the Always Blue board, which only the owner's commands and snapshot (drivers/httpapi) and their wiring reach, never a run's tools", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/alwaysblue.go")
	require.Contains(t, importers, "drivers/httpapi/alwaysblueapi.go")
}
