package skillfs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func installedFolder(t *testing.T, dir, id string) string {
	t.Helper()
	return filepath.Join(dir, "installed", id)
}

func damageCases(t *testing.T) map[string]func(dir string) {
	t.Helper()
	return map[string]func(dir string){
		"a garbage origin record": func(dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(installedFolder(t, dir, "my-skill"), ".origin.json"), []byte("{not json"), 0o600))
		},
		"no origin record": func(dir string) {
			require.NoError(t, os.Remove(filepath.Join(installedFolder(t, dir, "my-skill"), ".origin.json")))
		},
		"a SKILL.md that no longer parses": func(dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(installedFolder(t, dir, "my-skill"), "SKILL.md"), []byte("---\nname: my-skill\n"), 0o600))
		},
		"a link added": func(dir string) {
			require.NoError(t, os.Symlink("/etc/hosts", filepath.Join(installedFolder(t, dir, "my-skill"), "link.md")))
		},
		"a name in the file that differs from the folder": func(dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(installedFolder(t, dir, "my-skill"), "SKILL.md"), []byte(md("other-name", "d", "b")), 0o600))
		},
	}
}

func TestEntries_AnInstalledSkillThatCannotBeReadIsListedAsDamagedAndNeverBlocksTheOthers(t *testing.T) {
	for name, damage := range damageCases(t) {
		t.Run(name, func(t *testing.T) {
			lib, dir := newLibrary(t, shippedOf(map[string]string{"test-first": md("test-first", "d", "b")}))
			require.NoError(t, lib.Sync(t.Context()))
			require.NoError(t, lib.Install(t.Context(), packageOf(t, "my-skill", "mine", "x"), domain.SkillOrigin{Kind: domain.OriginText, At: at}))
			require.NoError(t, lib.Install(t.Context(), packageOf(t, "fine-skill", "fine", "x"), domain.SkillOrigin{Kind: domain.OriginText, At: at}))
			damage(dir)

			entries, err := lib.Entries(t.Context())

			require.NoError(t, err)
			byID := map[string]string{}
			for _, e := range entries {
				byID[e.ID().String()] = e.Damaged
			}
			require.Contains(t, byID, "test-first")
			require.Empty(t, byID["fine-skill"])
			require.NotEmpty(t, byID["my-skill"], "the damaged skill is listed with a reason")
			for _, e := range entries {
				if e.ID() == "my-skill" {
					require.Equal(t, domain.SkillInstalled, e.Source)
				}
			}
			_, err = lib.Package(t.Context(), "my-skill")
			require.Error(t, err, "nothing can read a damaged skill")
		})
	}
}

func TestRemove_DeletesADamagedInstalledSkillWithoutParsingIt(t *testing.T) {
	for name, damage := range damageCases(t) {
		t.Run(name, func(t *testing.T) {
			lib, dir := newLibrary(t, shippedOf(nil))
			require.NoError(t, lib.Install(t.Context(), packageOf(t, "my-skill", "mine", "x"), domain.SkillOrigin{Kind: domain.OriginText, At: at}))
			damage(dir)

			require.NoError(t, lib.Remove(t.Context(), "my-skill"))

			_, err := os.Stat(installedFolder(t, dir, "my-skill"))
			require.ErrorIs(t, err, os.ErrNotExist)
			require.NoError(t, lib.Install(t.Context(), packageOf(t, "my-skill", "mine", "x"), domain.SkillOrigin{Kind: domain.OriginText, At: at}), "the name is free again")
		})
	}
}

func TestEntries_AFolderThatIsNotNamedLikeASkillIsLeftOutAndCannotBeRemovedByName(t *testing.T) {
	lib, dir := newLibrary(t, shippedOf(nil))
	require.NoError(t, lib.Install(t.Context(), packageOf(t, "my-skill", "mine", "x"), domain.SkillOrigin{Kind: domain.OriginText, At: at}))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "installed", "Not A Skill"), 0o700))

	entries, err := lib.Entries(t.Context())

	require.NoError(t, err)
	require.Len(t, entries, 1)
	_, err = domain.ParseSkillID("../my-skill")
	require.Error(t, err, "a path is never a skill id, so Remove cannot be pointed outside installed/")
	_, err = domain.ParseSkillID(strings.Repeat("a", 65))
	require.Error(t, err)
}
