package archtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDesign_OnlyTheWiringUpdatesTheCLIsAndTheOwnersAPIOnlyReadsHowItWent(t *testing.T) {
	t.Parallel()
	const useCase, driver = modulePath + "/usecases/cliupdate", modulePath + "/drivers/cliupdater"
	allowed := map[string][]string{
		useCase: {"bridges/bridges.go", "bridges/cliupdate.go", "bridges/runtimes.go", "drivers/httpapi/runtimeapi.go"},
		driver:  {"bridges/cliupdate.go"},
	}
	importers := map[string][]string{}
	for _, f := range production(loadSources(t)) {
		for _, target := range []string{useCase, driver} {
			own := strings.TrimPrefix(target, modulePath+"/") + "/"
			if slices.Contains(f.ImportPath, target) && !strings.HasPrefix(f.Path, own) {
				importers[target] = append(importers[target], f.Path)
			}
		}
	}
	for target, want := range allowed {
		slices.Sort(importers[target])
		require.Equal(t, want, importers[target], "%s is reached by no gateway tool, prompt or run", target)
	}
}
