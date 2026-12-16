package skillfs_test

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
)

func TestCatalogue_EveryEntryIsWellFormedAndNamedOnce(t *testing.T) {
	entries, err := skillfs.Catalogue()
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	for _, e := range entries {
		require.NotEmpty(t, e.Description, e.Ref.Name())
		require.NotContains(t, domain.ShippedSkillIDs(), e.Ref.Name(), "a platform skill is not in the catalogue")
	}
}

func TestCatalogue_EverySkillTheRoleTableRecommendsIsInTheCatalogue(t *testing.T) {
	entries, err := skillfs.Catalogue()
	require.NoError(t, err)
	byName := map[domain.SkillID]domain.CatalogueSkill{}
	for _, e := range entries {
		byName[e.Ref.Name()] = e
	}
	require.Contains(t, byName["ponytail"].Roles, domain.SkillRecommendation{Role: domain.RoleBuilder, Tier: domain.TierCore}, "an entry's roles come from the role table")
	for _, role := range domain.Roles() {
		r := domain.SkillsOfRole(role)
		for _, id := range append(slices.Clone(r.Core), r.Also...) {
			require.Contains(t, byName, id, "%s names %s, which the catalogue does not have", role, id)
		}
		require.NotEmpty(t, r.Core, role)
	}
}

func TestCatalogue_EveryPlatformSkillTheRoleTableNamesIsShipped(t *testing.T) {
	shipped, err := fs.ReadDir(skillfs.Shipped(), ".")
	require.NoError(t, err)
	var names []domain.SkillID
	for _, e := range shipped {
		if e.IsDir() {
			names = append(names, domain.SkillID(e.Name()))
		}
	}
	for _, role := range domain.Roles() {
		for _, id := range domain.SkillsOfRole(role).Platform {
			require.Contains(t, names, id, "%s names the platform skill %s, which is not in drivers/skillfs/skills", role, id)
		}
	}
}
