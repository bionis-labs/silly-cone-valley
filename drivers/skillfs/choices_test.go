package skillfs_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
)

func TestChoices_SaveThenLoadKeepsOnAndOffAndALoadWithNothingSavedIsEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	store := skillfs.NewChoices(dir, now, slog.New(slog.DiscardHandler))

	empty, err := store.Load(t.Context())
	require.NoError(t, err)
	require.Empty(t, empty.Raw())

	choices := domain.SkillChoices{}.With("erlich", "test-first", true).With("erlich", "small-changes", false).With("jared", "my-skill", true)
	require.NoError(t, store.Save(t.Context(), choices))

	loaded, err := store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, choices.Raw(), loaded.Raw())
	info, err := os.Stat(filepath.Join(dir, "choices.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, left, 1, "no temporary file is left")
}

func TestChoices_AFileThatCannotBeUsedIsMovedAsideAndTheDefaultsApply(t *testing.T) {
	cases := map[string]string{
		"not json":      "{nope",
		"another form":  `{"version": 2, "personas": {}}`,
		"a bad persona": `{"version": 1, "personas": {"Not A Persona!": {"a-b": true}}}`,
		"a bad skill":   `{"version": 1, "personas": {"erlich": {"../x": true}}}`,
		"an extra key":  `{"version": 1, "personas": {}, "extra": 1}`,
		"too large":     `{"version": 1, "personas": {"erlich": {"a-b": true}}, "pad": "` + strings.Repeat("x", 70<<10) + `"}`,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "choices.json"), []byte(text), 0o600))
			store := skillfs.NewChoices(dir, now, slog.New(slog.DiscardHandler))

			loaded, err := store.Load(t.Context())

			require.NoError(t, err)
			require.Empty(t, loaded.Raw())
			names, err := filepath.Glob(filepath.Join(dir, "choices.json.bad-*"))
			require.NoError(t, err)
			require.Len(t, names, 1)
			_, err = os.Stat(filepath.Join(dir, "choices.json"))
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestChoices_ALinkInPlaceOfTheFileIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "other.json")
	require.NoError(t, os.WriteFile(outside, []byte(`{"version": 1, "personas": {"erlich": {"test-first": true}}}`), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "choices.json")))

	loaded, err := skillfs.NewChoices(dir, now, slog.New(slog.DiscardHandler)).Load(t.Context())

	require.NoError(t, err)
	require.Empty(t, loaded.Raw())
}
