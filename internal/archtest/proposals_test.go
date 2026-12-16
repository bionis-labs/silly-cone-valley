package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const proposalsPackage = modulePath + "/usecases/proposals"

func TestDesign_OnlyTheOwnersAPIItsWiringAndTheStoresReachTheNoteProposals(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/proposals/") || strings.HasPrefix(rel, "drivers/httpapi/") || strings.HasPrefix(rel, "drivers/memory/") ||
			strings.HasPrefix(rel, "drivers/sqlite/") || strings.HasPrefix(rel, "internal/contract/") || rel == "bridges/bridges.go" || rel == "bridges/notes.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, proposalsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the note proposals, which only the owner's commands, the stores and their wiring reach, never a run's tool or the memory service", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/notes.go")
	require.Contains(t, importers, "drivers/httpapi/proposalsapi.go")
	require.Contains(t, importers, "drivers/sqlite/proposals.go")
}

var proposalOwnerMethods = map[string]func(rel string) bool{
	"AcceptProposal": proposalOwnersAPI,
	"RejectProposal": proposalOwnersAPI,
	"ListProposals":  proposalOwnersAPI,
	"AddProposal":    proposalStores,
	"UpdateProposal": proposalStores,
	"GetProposal":    proposalStores,
	"SaveAccepted": func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/proposals/") || rel == "bridges/notes.go"
	},
}

func proposalStores(rel string) bool {
	return strings.HasPrefix(rel, "usecases/proposals/") || strings.HasPrefix(rel, "drivers/memory/") || strings.HasPrefix(rel, "drivers/sqlite/") || strings.HasPrefix(rel, "internal/contract/")
}

func proposalOwnersAPI(rel string) bool {
	return strings.HasPrefix(rel, "usecases/proposals/") || strings.HasPrefix(rel, "drivers/httpapi/")
}

func TestDesign_NoNameForDecidingListingOrWritingAProposedNoteAppearsOutsideTheOwnersPath(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			allowed, pinned := proposalOwnerMethods[id.Name]
			if !pinned {
				return true
			}
			seen[id.Name] = true
			if !allowed(f.Path) {
				t.Errorf("%s: %s accepts, rejects, lists or writes a proposed note, which only the owner's commands reach, so no run's tool, adapter or interface may name it", f.Path, id.Name)
			}
			return true
		})
	}
	for name := range proposalOwnerMethods {
		require.True(t, seen[name], "%s is not named anywhere, so this pin guards nothing", name)
	}
}

func TestDesign_OnlyTheOwnersAPINamesTheNoteDecisionCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (lit.Value == `"memory.accept"` || lit.Value == `"memory.reject"`) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names the owner's note decisions, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}

func inRecordPackages(rel string) bool {
	return strings.HasPrefix(rel, "domain/") || strings.HasPrefix(rel, "usecases/records/") || strings.HasPrefix(rel, "drivers/vaultfs/")
}

func TestDesign_OnlyTheMemoryServiceAndTheOwnersAcceptPathWriteANoteRecord(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool { return rel == "bridges/notes.go" }
	var writers []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			if inRecordPackages(f.Path) {
				return true
			}
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if n.Sel.Name == "RecordNote" {
					writers = append(writers, f.Path)
				}
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Type" {
					if lit, ok := n.Value.(*ast.BasicLit); ok && lit.Value == `"note"` {
						writers = append(writers, f.Path)
					}
				}
			}
			return true
		})
	}
	for _, path := range writers {
		require.Truef(t, allowed(path), "%s writes a note record, which only bridges/notes.go does for the memory service and the owner's accept", path)
	}
	require.Equal(t, []string{"bridges/notes.go"}, slices.Compact(writers))
}
