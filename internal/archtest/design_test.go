package archtest

import (
	"go/ast"
	"path"
	"slices"
	"strings"
	"testing"
)

const maxConstructorDependencies = 4

var catchAllNames = []string{"util", "utils", "common", "helpers", "base", "shared", "models", "types"}

func TestDesign_NoPackageIsNamedForNothing(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if slices.Contains(catchAllNames, f.Package) || slices.Contains(catchAllNames, path.Base(path.Dir(f.Path))) {
			t.Errorf("%s: a package named %q says nothing about what it does for the product", f.Path, f.Package)
		}
	}
}

func TestDesign_UsecaseConstructorsTakeAtMostFourDependencies(t *testing.T) {
	t.Parallel()
	for _, f := range production(loadSources(t)) {
		if f.Layer != "usecases" {
			continue
		}
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			if n := parameterCount(fn.Type.Params); n > maxConstructorDependencies {
				t.Errorf("%s: %s takes %d dependencies, the cap is %d, split the capability", f.Path, fn.Name.Name, n, maxConstructorDependencies)
			}
		}
	}
}

func parameterCount(params *ast.FieldList) int {
	count := 0
	for _, field := range params.List {
		count += max(1, len(field.Names))
	}
	return count
}

func TestDesign_EveryDomainEventHasASampleInTheContractSuite(t *testing.T) {
	t.Parallel()
	files := loadSources(t)
	declared := map[string]bool{}
	sampled := map[string]bool{}
	for _, f := range production(files) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if f.Layer == "domain" && n.Name.Name == "EventName" && n.Recv != nil {
					declared[receiverName(n.Recv)] = true
				}
			case *ast.SelectorExpr:
				if id, ok := n.X.(*ast.Ident); ok && id.Name == "domain" && f.Path == "internal/contract/events.go" {
					sampled[n.Sel.Name] = true
				}
			}
			return true
		})
	}
	for name := range declared {
		if !sampled[name] {
			t.Errorf("domain event %s has no sample in internal/contract/events.go, so no store, wire or client test covers it", name)
		}
	}
}

func receiverName(recv *ast.FieldList) string {
	typ := recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	if id, ok := typ.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

var ownerOnlyPersonaMethods = []string{"ChangeRole", "SetBrief", "SetLook", "SetJobTitle", "SetDeskProps", "Hire", "SendHome", "Rehire", "HirePersona", "DismissPersona", "GoHome", "SetDesk", "SwapDesks", "SetPersonaDesk", "SwapPersonaDesks", "SetModel", "Rename", "SetNotesEnabled", "SetNotes", "SetOwnSetup", "SetChrome", "WaitToGoHome", "StayOnFloor", "WaitToHost", "SetRole", "WaitForRole", "DropRoleChange", "DropHostSwap", "CancelPending"}

func TestDesign_OnlyTheRosterServiceChangesAPersonasRoleBriefLookModelNotesOrPlaceOnTheFloor(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "domain/") || strings.HasPrefix(rel, "usecases/roster/") || strings.HasPrefix(rel, "internal/contract/") || rel == "drivers/httpapi/commands.go"
	}
	for _, f := range production(loadSources(t)) {
		if allowed(f.Path) {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if name, ok := changesAPersona(n); ok {
				t.Errorf("%s: %s changes a persona's name, role, brief, look, title, desk props, model, notes switch or place on the floor, which only the roster service does for the owner's commands", f.Path, name)
			}
			return true
		})
	}
}

const rename = "Rename"

func changesAPersona(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return renameIntoTwo(len(n.Lhs), n.Rhs)
	case *ast.ValueSpec:
		return renameIntoTwo(len(n.Names), n.Values)
	case *ast.CallExpr:
		name := calledName(n)
		return name, name != rename && slices.Contains(ownerOnlyPersonaMethods, name)
	}
	return "", false
}

func renameIntoTwo(targets int, values []ast.Expr) (string, bool) {
	if targets != 2 || len(values) != 1 {
		return "", false
	}
	call, ok := values[0].(*ast.CallExpr)
	return rename, ok && calledName(call) == rename
}

func calledName(call *ast.CallExpr) string {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return ""
}

func TestDesign_EveryOwnerOnlyPersonaNameIsStillDeclaredSoARenameCannotQuietlyDropTheGuard(t *testing.T) {
	t.Parallel()
	declared := map[string]bool{}
	for _, f := range production(loadSources(t)) {
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			inDomain := f.Layer == "domain" && (fn.Recv == nil || receiverName(fn.Recv) == "Persona")
			inRoster := strings.HasPrefix(f.Path, "usecases/roster/") && fn.Recv != nil && receiverName(fn.Recv) == "Service"
			if inDomain || inRoster {
				declared[fn.Name.Name] = true
			}
		}
	}
	for _, name := range ownerOnlyPersonaMethods {
		if !declared[name] {
			t.Errorf("%s is guarded but is no method of domain.Persona, no function of domain and no method of the roster service; it was renamed or removed, so guard its new name", name)
		}
	}
}

var projectRootsNames = []string{"WithRootsOf", "RestoreRoot", "AddRoot", "RemoveRoot", "ChangeRoot", "SetRoot"}

func TestDesign_OnlyTheTaskServiceTheStoresTheWireAndTheHostsOwnChatChangeTheRootsAProjectKeepsSoNoTaskCanChangeWhatItWorksOn(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "domain/") || strings.HasPrefix(rel, "usecases/task/") || strings.HasPrefix(rel, "internal/contract/") ||
			strings.HasPrefix(rel, "drivers/sqlite/") || strings.HasPrefix(rel, "drivers/memory/") ||
			rel == "drivers/httpapi/projectrootsapi.go" || rel == "drivers/mcpgateway/projecttools.go"
	}
	var seen int
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || !slices.Contains(projectRootsNames, sel.Sel.Name) {
				return true
			}
			seen++
			if !allowed(f.Path) {
				t.Errorf("%s: %s changes the roots a project keeps, which only the task service, the stores, the owner's commands and the project tools of the host's own chat do; a task, a review or a prompt never does", f.Path, sel.Sel.Name)
			}
			return true
		})
	}
	if seen == 0 {
		t.Error("the scan found no use of the names it guards")
	}
}

func TestDesign_OnlyTheTaskServiceAndTheGoalServicesSettingsReadAndRewriteAProjectThroughTheAtomicUpdateSoNoStaleSaveCanRevertRoots(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/task/") || rel == "usecases/goal/holds.go" || strings.HasPrefix(rel, "internal/contract/") ||
			strings.HasPrefix(rel, "drivers/sqlite/") || strings.HasPrefix(rel, "drivers/memory/")
	}
	var seen int
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "UpdateProject" {
				return true
			}
			seen++
			if !allowed(f.Path) {
				t.Errorf("%s: UpdateProject rewrites a whole project, which only the task service (roots) and the goal service's settings do", f.Path)
			}
			return true
		})
	}
	if seen == 0 {
		t.Error("the scan found no use of UpdateProject")
	}
}

var deskDressNames = []string{"JobTitle", "DeskProps", "RestoreJobTitle", "ParseJobTitle", "ParseDeskProps", "RestoreDeskProps", "DeskPropList"}

func TestDesign_OnlyTheRosterTheStoresAndTheWireReadAPersonasTitleOrDeskPropsSoNoPromptCanHoldThem(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "domain/") || strings.HasPrefix(rel, "usecases/roster/") || strings.HasPrefix(rel, "internal/contract/") ||
			strings.HasPrefix(rel, "drivers/sqlite/") || strings.HasPrefix(rel, "drivers/memory/") || strings.HasPrefix(rel, "drivers/httpapi/")
	}
	for _, f := range production(loadSources(t)) {
		if allowed(f.Path) {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(deskDressNames, sel.Sel.Name) {
				t.Errorf("%s: %s reads a persona's title or desk props, which only the roster, the stores and the wire do; they are for the page and never for a prompt", f.Path, sel.Sel.Name)
			}
			return true
		})
	}
}

func TestDesign_OnlyTheEnginesOwnRunPathsMakeARunARegularSession(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/run/") || strings.HasPrefix(rel, "usecases/work/") || rel == "bridges/memory.go" || rel == "bridges/work.go" || rel == "bridges/room.go" || rel == "bridges/goal.go"
	}
	for _, f := range production(loadSources(t)) {
		if allowed(f.Path) {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if !runSpec(n.Type) {
					return true
				}
				for _, elt := range n.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Regular" {
							t.Errorf("%s: a literal sets Regular, which only the task, review, war room, planning and conversation paths hand to a run", f.Path)
						}
					}
				}
			case *ast.AssignStmt:
				for _, left := range n.Lhs {
					if sel, ok := left.(*ast.SelectorExpr); ok && sel.Sel.Name == "Regular" {
						t.Errorf("%s: an assignment sets Regular, which only the task, review, war room, planning and conversation paths hand to a run", f.Path)
					}
				}
			}
			return true
		})
	}
}

func runSpec(expr ast.Expr) bool {
	name := ""
	switch e := expr.(type) {
	case *ast.Ident:
		name = e.Name
	case *ast.SelectorExpr:
		name = e.Sel.Name
	}
	return name == "TaskRun" || name == "SessionSpec"
}
