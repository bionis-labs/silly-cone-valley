package archtest

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const wailsModule = "github.com/wailsapp/wails/v3"

func importsAny(f sourceFile, prefix string) bool {
	return slices.ContainsFunc(f.ImportPath, func(p string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") })
}

func TestMobile_WailsIsImportedOnlyByTheDesktopAndMobileShells(t *testing.T) {
	t.Parallel()
	allowed := []string{"drivers/desktop/", "drivers/mobile/", "cmd/scv-mobile/"}
	var importers []string
	for _, f := range loadSources(t) {
		if !importsAny(f, wailsModule) {
			continue
		}
		importers = append(importers, f.Path)
		require.Truef(t, slices.ContainsFunc(allowed, func(a string) bool { return strings.HasPrefix(f.Path, a) }), "%s imports Wails, which only the desktop and mobile shells may", f.Path)
	}
	require.NotEmpty(t, importers, "the rule guards nothing")
}

func TestMobile_TheMobileDriverImportsNoUseCase(t *testing.T) {
	t.Parallel()
	var checked int
	for _, f := range production(loadSources(t)) {
		if !strings.HasPrefix(f.Path, "drivers/mobile/") {
			continue
		}
		checked++
		require.Falsef(t, importsAny(f, modulePath+"/usecases"), "%s imports a use case, and the mobile driver speaks only through its own ports", f.Path)
	}
	require.NotZero(t, checked)
}

func moduleImportGraph(files []sourceFile) map[string][]string {
	graph := map[string][]string{}
	for _, f := range files {
		dir := path.Dir(f.Path)
		if _, known := graph[dir]; !known {
			graph[dir] = nil
		}
		for _, imported := range f.ImportPath {
			if rest, ok := strings.CutPrefix(imported, modulePath+"/"); ok && !slices.Contains(graph[dir], rest) {
				graph[dir] = append(graph[dir], rest)
			}
		}
	}
	return graph
}

func reachable(graph map[string][]string, from string) map[string]bool {
	seen := map[string]bool{}
	pending := []string{from}
	for len(pending) > 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, imported := range graph[next] {
			if !seen[imported] {
				seen[imported] = true
				pending = append(pending, imported)
			}
		}
	}
	return seen
}

func TestMobile_ThePhoneSideClosureIsExactlyTheNamedSet(t *testing.T) {
	t.Parallel()
	graph := moduleImportGraph(production(loadSources(t)))
	roots := []string{"bridges/mobilelink", "cmd/scv-mobile", "drivers/mobile", "usecases/connect"}
	closure := map[string]bool{}
	for _, root := range roots {
		require.Containsf(t, graph, root, "%s has no production files", root)
		closure[root] = true
		for name := range reachable(graph, root) {
			closure[name] = true
		}
	}
	got := slices.Sorted(maps.Keys(closure))
	require.Equal(t, []string{"bridges/mobilelink", "cmd/scv-mobile", "domain", "drivers/mobile", "drivers/pairnet", "drivers/sshtunnel", "usecases/connect"}, got)
	app := reachable(graph, "cmd/scv-mobile")
	for _, forbidden := range []string{"bridges", "drivers/sqlite", "drivers/httpapi", "usecases/run", "drivers/claudecli"} {
		require.Falsef(t, app[forbidden], "the phone app reaches %s, which belongs to the engine", forbidden)
	}
	require.True(t, reachable(graph, "bridges")["usecases/run"], "the walk finds nothing, so it guards nothing")
}
