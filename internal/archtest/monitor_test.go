package archtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const monitorPackage = modulePath + "/usecases/monitor"

func TestDesign_OnlyTheOwnersAPIAndTheWiringReachTheMonitorsDiff(t *testing.T) {
	t.Parallel()
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, monitorPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !strings.HasPrefix(f.Path, "usecases/monitor/") && !strings.HasPrefix(f.Path, "drivers/httpapi/") && !strings.HasPrefix(f.Path, "bridges/") {
			t.Errorf("%s: imports the monitor, whose diff text only the owner's API reads", f.Path)
		}
	}
	require.Contains(t, importers, "drivers/httpapi/server.go")
}
