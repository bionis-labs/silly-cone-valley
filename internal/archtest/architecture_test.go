package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var allowedLayerImports = map[string][]string{
	"domain":   {},
	"usecases": {"domain", "usecases"},
	"config":   {},
	"frontend": {},
	"drivers":  {"domain", "usecases", "drivers"},
	"bridges":  {"domain", "usecases", "drivers", "config", "bridges"},
	"cmd":      {"domain", "usecases", "drivers", "config", "bridges", "frontend", "cmd"},
	"internal": {"domain", "usecases", "drivers", "config", "bridges", "internal"},
}

var purelyStdlibLayers = []string{"domain", "usecases", "config", "frontend"}

var ioPackages = []string{"os", "net", "net/http", "database/sql", "io/ioutil", "os/exec"}

func TestLayers_InnerLayersDoNotImportOuterOnes(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		allowed, known := allowedLayerImports[f.Layer]
		if !known {
			continue
		}
		for _, imp := range f.ImportPath {
			layer, ok := inModule(imp)
			if !ok {
				continue
			}
			require.Truef(t, slices.Contains(allowed, layer), "%s (layer %s) must not import %s", f.Path, f.Layer, imp)
		}
	}
}

func TestLayers_DriversDoNotImportEachOther(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer != "drivers" {
			continue
		}
		own := strings.Join(strings.Split(f.Path, "/")[:2], "/")
		for _, imp := range f.ImportPath {
			rest, ok := strings.CutPrefix(imp, modulePath+"/drivers/")
			if !ok {
				continue
			}
			driver, _, _ := strings.Cut(rest, "/")
			if "drivers/"+driver == sharedEngineClient {
				continue
			}
			require.Equalf(t, own, "drivers/"+driver, "%s imports another driver %s", f.Path, imp)
		}
	}
}

const sharedEngineClient = "drivers/enginehttp"

func TestLayers_OnlyTheTwoShellDriversShareTheEngineClientAndItReachesNoOtherDriver(t *testing.T) {
	t.Parallel()
	var importers []string
	var checked int
	for _, f := range production(loadSources(t)) {
		if strings.HasPrefix(f.Path, sharedEngineClient+"/") {
			checked++
			for _, imp := range f.ImportPath {
				if layer, ok := inModule(imp); ok {
					require.Containsf(t, []string{"domain"}, layer, "%s imports %s, but the shared engine client is a leaf that knows only the domain", f.Path, imp)
				}
				require.NotContainsf(t, []string{"os", "os/exec", "io/ioutil", "path/filepath", "syscall", "log", "log/slog"}, imp, "%s imports %s, but the client holds the launch token and neither logs nor touches files", f.Path, imp)
			}
			continue
		}
		for _, imp := range f.ImportPath {
			if imp == modulePath+"/"+sharedEngineClient {
				importers = append(importers, strings.Join(strings.Split(f.Path, "/")[:2], "/"))
			}
		}
	}
	require.NotZero(t, checked)
	slices.Sort(importers)
	require.Equal(t, []string{"drivers/shellnotify"}, slices.Compact(importers))
}

func TestLayers_ProductionCodeNeverImportsInternalTestSupport(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer == "internal" {
			continue
		}
		for _, imp := range f.ImportPath {
			layer, ok := inModule(imp)
			require.Falsef(t, ok && layer == "internal", "%s imports test support %s", f.Path, imp)
		}
	}
}

func TestLayers_OnlyTheEntryPointImportsTheFrontend(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer == "cmd" {
			continue
		}
		for _, imp := range f.ImportPath {
			layer, ok := inModule(imp)
			require.Falsef(t, ok && layer == "frontend", "%s imports the frontend package", f.Path)
		}
	}
}

func TestPurity_InnerLayersUseOnlyTheStandardLibrary(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(purelyStdlibLayers, f.Layer) {
			continue
		}
		for _, imp := range f.ImportPath {
			if _, ok := inModule(imp); ok {
				continue
			}
			require.Truef(t, isStdlib(imp), "%s imports third-party package %s", f.Path, imp)
		}
	}
}

func TestPurity_DomainAndUsecasesDoNoIO(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer != "domain" && f.Layer != "usecases" {
			continue
		}
		for _, imp := range f.ImportPath {
			require.Falsef(t, slices.Contains(ioPackages, imp), "%s imports %s, I/O belongs in a driver", f.Path, imp)
		}
	}
}

var clockFunctions = map[string]bool{
	"Now": true, "After": true, "AfterFunc": true, "NewTimer": true, "NewTicker": true, "Tick": true, "Sleep": true, "Since": true, "Until": true,
}

func clockCalls(file *ast.File) []token.Pos {
	names := map[string]bool{}
	var found []token.Pos
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err != nil || path != "time" {
			continue
		}
		name := "time"
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." {
			found = append(found, spec.Pos())
		}
		names[name] = true
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || !clockFunctions[sel.Sel.Name] {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && names[id.Name] && id.Obj == nil {
			found = append(found, sel.Pos())
		}
		return true
	})
	return found
}

func TestClock_DomainAndUsecasesNeverReadTheClockOrWaitOnIt(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer != "domain" && f.Layer != "usecases" {
			continue
		}
		for _, pos := range clockCalls(f.File) {
			t.Errorf("%s reads or waits on the real clock, inject it (env.Now, env.After) instead", f.Fset.Position(pos))
		}
	}
}

func TestClock_TheRuleSeesEveryWayToReadOrWaitOnTheRealClock(t *testing.T) {
	t.Parallel()
	cases := map[string]int{
		"import \"time\"\nfunc f() { time.Now() }":                                                           1,
		"import \"time\"\nfunc f() { <-time.After(time.Second) }":                                            1,
		"import \"time\"\nfunc f() { time.AfterFunc(time.Second, nil) }":                                     1,
		"import \"time\"\nfunc f() { time.NewTimer(time.Second) }":                                           1,
		"import \"time\"\nfunc f() { time.NewTicker(time.Second) }":                                          1,
		"import \"time\"\nfunc f() { <-time.Tick(time.Second) }":                                             1,
		"import \"time\"\nfunc f() { time.Sleep(time.Second) }":                                              1,
		"import \"time\"\nfunc f(s time.Time) { time.Since(s) }":                                             1,
		"import \"time\"\nfunc f(s time.Time) { time.Until(s) }":                                             1,
		"import clk \"time\"\nfunc f() { clk.Sleep(1) }":                                                     1,
		"import . \"time\"\nfunc f() { Sleep(1) }":                                                           1,
		"import \"time\"\nfunc f() { time.Now(); time.Sleep(1) }":                                            2,
		"import \"time\"\nfunc f(d time.Duration) time.Duration { return d + time.Second }":                  0,
		"import \"time\"\nfunc f(t time.Time) time.Time { return t.Add(time.Hour) }":                         0,
		"type clock struct{}\nfunc (clock) Now() int { return 0 }\nfunc f() { time := clock{}; time.Now() }": 0,
		"func f(env interface{ After(int) <-chan int }) { <-env.After(1) }":                                  0,
	}
	for body, want := range cases {
		file, err := parser.ParseFile(token.NewFileSet(), "p.go", "package p\n\n"+body+"\n", 0)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if got := len(clockCalls(file)); got != want {
			t.Errorf("%s: found %d clock calls, want %d", body, got, want)
		}
	}
}

func TestEnvironment_OnlyTheEdgesReadIt(t *testing.T) {
	t.Parallel()
	banned := map[string]bool{"Getenv": true, "LookupEnv": true, "Environ": true}
	for _, f := range production(loadSources(t)) {
		if f.Layer == "cmd" || f.Layer == "config" {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" && banned[sel.Sel.Name] {
					t.Errorf("%s reads the environment, only config and cmd may", f.Fset.Position(sel.Pos()))
				}
			}
			return true
		})
	}
}

func TestTags_PersistenceAndWireTagsLiveOnlyInDrivers(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer != "domain" && f.Layer != "usecases" {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if field, ok := n.(*ast.Field); ok && field.Tag != nil {
				t.Errorf("%s has a struct tag, tags belong to driver types", f.Fset.Position(field.Pos()))
			}
			return true
		})
	}
}
