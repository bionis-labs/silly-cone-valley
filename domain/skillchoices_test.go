package domain_test

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var updateSkillRoles = flag.Bool("update-skill-roles", false, "rewrite testdata/skill_roles.txt")

func TestShippedSkills_TheGoldenTableTheSkillsByRolePageReads(t *testing.T) {
	orDash := func(parts []string) string {
		if len(parts) == 0 {
			return "-"
		}
		return strings.Join(parts, ",")
	}
	var lines []string
	for _, role := range domain.Roles() {
		var kinds, cast []string
		for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch} {
			if slices.Contains(kind.Roles(), role) {
				kinds = append(kinds, kind.String())
			}
		}
		for _, p := range domain.Cast() {
			if p.Role() == role {
				cast = append(cast, p.Name().String())
			}
		}
		lines = append(lines, "role\t"+role.String()+"\t"+orDash(kinds)+"\t"+orDash(cast))
	}
	for _, tier := range []string{"platform", "core", "also"} {
		for _, role := range domain.Roles() {
			r := domain.SkillsOfRole(role)
			list := map[string][]domain.SkillID{"platform": r.Platform, "core": r.Core, "also": r.Also}[tier]
			names := make([]string, len(list))
			for i, id := range list {
				names[i] = id.String()
			}
			lines = append(lines, tier+"\t"+role.String()+"\t"+orDash(names))
		}
	}
	got := strings.Join(lines, "\n") + "\n"
	if *updateSkillRoles {
		require.NoError(t, os.WriteFile("testdata/skill_roles.txt", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/skill_roles.txt")
	require.NoError(t, err, "run: go test ./domain -run ShippedSkills -update-skill-roles, then node scripts/skills-catalogue.mjs --write")
	require.Equal(t, string(want), got, "the role defaults changed: run go test ./domain -run ShippedSkills -update-skill-roles, then node scripts/skills-catalogue.mjs --write")
}

func TestRoleSkills_TheTableIsWellFormed(t *testing.T) {
	used := map[domain.SkillID]bool{}
	for _, role := range domain.Roles() {
		r := domain.SkillsOfRole(role)
		seen := map[domain.SkillID]bool{}
		require.NotEmpty(t, r.Platform, role)
		require.NotEmpty(t, r.Core, role)
		for _, list := range [][]domain.SkillID{r.Platform, r.Core, r.Also} {
			for _, id := range list {
				_, err := domain.ParseSkillID(id.String())
				require.NoError(t, err, "%s: %s", role, id)
				require.False(t, seen[id], "%s lists %s twice", role, id)
				seen[id] = true
			}
		}
		for _, id := range r.Platform {
			require.Contains(t, domain.ShippedSkillIDs(), id, role)
			used[id] = true
		}
		for _, id := range append(slices.Clone(r.Core), r.Also...) {
			require.NotContains(t, domain.ShippedSkillIDs(), id, "%s: %s is a platform skill and is not recommended from the catalogue", role, id)
		}
	}
	for _, id := range domain.ShippedSkillIDs() {
		require.True(t, used[id], "%s is shipped and on for no role", id)
	}
}

func TestSkillChoices_ADefaultIsAPlatformSkillOrACoreSkillTheOwnerInstalledAndAnExplicitChoiceWinsEitherWay(t *testing.T) {
	candidates := []domain.SkillCandidate{{ID: "ask-the-owner", Shipped: true}, {ID: "plan-for-the-floor", Shipped: true}, {ID: "ponytail"}, {ID: "security-audit"}, {ID: "hallmark"}}
	require.Equal(t, []domain.SkillID{"ask-the-owner", "ponytail"}, domain.SkillChoices{}.Enabled("dinesh", domain.RoleBuilder, candidates), "the tier also is offered, not enabled")

	shadow := []domain.SkillCandidate{{ID: "ask-the-owner", Shipped: false}, {ID: "change-safely", Shipped: true}}
	require.Equal(t, []domain.SkillID{"change-safely"}, domain.SkillChoices{}.Enabled("dinesh", domain.RoleBuilder, shadow), "an installed skill named like a platform skill is off until the owner switches it on")

	chosen := domain.SkillChoices{}.With("dinesh", "hallmark", true).With("dinesh", "ponytail", false)
	require.Equal(t, []domain.SkillID{"ask-the-owner", "hallmark"}, chosen.Enabled("dinesh", domain.RoleBuilder, append(candidates[:1:1], candidates[2:]...)))
	require.Empty(t, chosen.Enabled("gilfoyle", domain.RoleReviewer, candidates[:3]), "another persona is not affected")
}
