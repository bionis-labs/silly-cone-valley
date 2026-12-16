package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const weatherPackage = modulePath + "/usecases/weather"

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheWeatherLookup(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/weather/") || strings.HasPrefix(rel, "drivers/prefsfile/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			strings.HasPrefix(rel, "drivers/openmeteo/") || rel == "bridges/weather.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, weatherPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the weather lookup, which only the owner's API and its wiring reach (no gateway tool, prompt or run)", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/weather.go")
	require.Contains(t, importers, "drivers/httpapi/server.go")
}

func TestDesign_OnlyTheOwnersAPINamesTheWeatherCommand(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "weather.set") {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's weather command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func TestDesign_OnlyTheWeatherDriverNamesTheWeatherHosts(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && strings.Contains(lit.Value, "open-meteo.com") {
				require.Truef(t, strings.HasPrefix(f.Path, "drivers/openmeteo/"), "%s names the weather hosts", f.Path)
			}
			return true
		})
	}
}
