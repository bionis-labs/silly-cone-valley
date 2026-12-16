package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	skillsPackage  = modulePath + "/usecases/skills"
	skillfsPackage = modulePath + "/drivers/skillfs"
)

func TestDesign_OnlyTheOwnersAPIAndItsWiringReachTheSkillLibrary(t *testing.T) {
	t.Parallel()
	allowed := func(rel string) bool {
		return strings.HasPrefix(rel, "usecases/skills/") || strings.HasPrefix(rel, "drivers/skillfs/") || strings.HasPrefix(rel, "drivers/httpapi/") ||
			rel == "bridges/skills.go" || rel == "bridges/bridges.go"
	}
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, skillsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if !allowed(f.Path) {
			t.Errorf("%s: imports the skill library, which only the owner's commands and snapshots (drivers/httpapi) and their wiring reach, never a run's tools or the run service", f.Path)
		}
	}
	require.Contains(t, importers, "bridges/skills.go")
	require.Contains(t, importers, "drivers/httpapi/skillsapi.go")
	require.Contains(t, importers, "drivers/skillfs/library.go")
}

func TestDesign_OnlyTheWiringImportsTheSkillFiles(t *testing.T) {
	t.Parallel()
	var importers []string
	for _, f := range production(loadSources(t)) {
		if !slices.Contains(f.ImportPath, skillfsPackage) {
			continue
		}
		importers = append(importers, f.Path)
		if f.Path != "bridges/skills.go" {
			t.Errorf("%s: imports the skill files, which only bridges/skills.go opens", f.Path)
		}
	}
	require.Equal(t, []string{"bridges/skills.go"}, importers)
}

var skillOwnerMethods = map[string]func(rel string) bool{
	"InstallSkill":       skillOwnersAPI,
	"RemoveSkill":        skillOwnersAPI,
	"SetSkillEnabled":    skillOwnersAPI,
	"PreviewSkill":       skillOwnersAPI,
	"GlobalSkills":       skillOwnersAPI,
	"PreviewRecommended": skillOwnersAPI,
	"InstallRecommended": skillOwnersAPI,
	"OfferSkills": func(rel string) bool {
		return skillOwnersAPI(rel) || strings.HasPrefix(rel, "usecases/run/") || rel == "bridges/bridges.go"
	},
	"RestoreSkills": func(rel string) bool {
		return skillOwnersAPI(rel) || strings.HasPrefix(rel, "usecases/run/") || rel == "bridges/bridges.go"
	},
	"DiscardSkills": func(rel string) bool {
		return skillOwnersAPI(rel) || strings.HasPrefix(rel, "usecases/run/") || rel == "bridges/bridges.go"
	},
}

func skillOwnersAPI(rel string) bool {
	return strings.HasPrefix(rel, "usecases/skills/") || strings.HasPrefix(rel, "drivers/httpapi/")
}

func TestDesign_NoNameForInstallingRemovingOrSwitchingASkillAppearsOutsideTheOwnersPath(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			allowed, pinned := skillOwnerMethods[id.Name]
			if !pinned {
				return true
			}
			seen[id.Name] = true
			if !allowed(f.Path) {
				t.Errorf("%s: %s changes or reads the skill library, which only the owner's commands reach (and the run service for the copies a run reads), so no run's tool, adapter or interface may name it", f.Path, id.Name)
			}
			return true
		})
	}
	for name := range skillOwnerMethods {
		require.True(t, seen[name], "%s is not named anywhere, so this pin guards nothing", name)
	}
}

func TestDesign_OnlyTheOwnersAPINamesTheSkillCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (strings.Contains(lit.Value, `"skill.`) || strings.Contains(lit.Value, "persona.set_skill")) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/") || path == "domain/guarded.go", "%s names the owner's skill commands, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
