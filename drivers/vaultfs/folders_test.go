package vaultfs_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

func caseInsensitive(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Probe"), nil, 0o600))
	_, err := os.Stat(filepath.Join(dir, "probe"))
	return err == nil
}

func foldersOf(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != ".git" {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names
}

func TestFolders_AFreshVaultHasThePersonasDecisionsStandupsResearchAndKnowledgeFoldersPrivateAndNothingCommittedForThem(t *testing.T) {
	r := newRig(t)

	require.Equal(t, []string{"decisions", "knowledge", "personas", "research", "standups"}, foldersOf(t, r.dir))
	for _, name := range []string{"decisions", "knowledge", "personas", "research", "standups"} {
		info, err := os.Stat(filepath.Join(r.dir, name))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o700), info.Mode().Perm(), name)
	}
	require.Empty(t, r.vault.State().Problem)
	require.Equal(t, 1, r.commitCount(t))
}

func TestFolders_AFolderTheOwnerDeletedWhileTheEngineWasStoppedComesBackWithTheNextStart(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.Remove(filepath.Join(r.dir, "standups")))

	reopened := openAt(t, r.dir, gitFor(t))

	require.Equal(t, []string{"decisions", "knowledge", "personas", "research", "standups"}, foldersOf(t, r.dir))
	require.Empty(t, reopened.State().Problem)
}

func TestFolders_ACapitalisedFolderBlockingAnEngineFolderOnACaseInsensitiveDiskIsLeftAloneAndSurfacedAsAProblem(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells Personas and personas apart, so one cannot take the place of the other")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Personas", "dinesh", "notes"), 0o700))
	keep := filepath.Join(dir, "Personas", "dinesh", "notes", "x.md")
	require.NoError(t, os.WriteFile(keep, []byte("mine"), 0o600))

	vault := openAt(t, dir, gitFor(t))

	require.Contains(t, foldersOf(t, dir), "Personas")
	require.NotContains(t, foldersOf(t, dir), "personas")
	require.Contains(t, vault.State().Problem, "Personas")
	require.Contains(t, vault.State().Problem, "Rename it to personas")
	content, err := os.ReadFile(keep)
	require.NoError(t, err)
	require.Equal(t, "mine", string(content))
}

func TestFolders_ARenameToACapitalisedNameBetweenTwoStartsIsSurfacedAtTheSecondOne(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells Personas and personas apart, so a rename cannot hide the folder")
	}
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.Rename(filepath.Join(r.dir, "personas"), filepath.Join(r.dir, "Personas")))

	reopened := openAt(t, r.dir, gitFor(t))

	require.Contains(t, foldersOf(t, r.dir), "Personas")
	require.Contains(t, reopened.State().Problem, "Personas")
}

func TestFolders_OnADiskThatTellsCasesApartACapitalisedFolderIsJustAnotherFolderAndNoProblem(t *testing.T) {
	if caseInsensitive(t) {
		t.Skip("this disk does not tell Personas and personas apart")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Personas"), 0o700))

	vault := openAt(t, dir, gitFor(t))

	require.Equal(t, []string{"Personas", "decisions", "knowledge", "personas", "research", "standups"}, foldersOf(t, dir))
	require.Empty(t, vault.State().Problem)
}

func TestFolders_AGitProblemKeepsItsOwnReasonOverAFolderProblem(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("needs a folder problem, which a case-sensitive disk never has")
	}
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.Rename(filepath.Join(r.dir, "personas"), filepath.Join(r.dir, "Personas")))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "commondir"), []byte("../x"), 0o600))

	reopened := openAt(t, r.dir, gitFor(t))

	require.Equal(t, "git folder is not trusted", reopened.State().Problem)
}

func TestFolders_SeveralBlockedFoldersAreNamedTogetherInOneShortMessageWithNoPath(t *testing.T) {
	for name, blocked := range map[string][]string{
		"two":   {"decisions", "personas"},
		"three": {"decisions", "personas", "standups"},
		"four":  {"decisions", "personas", "standups", "research"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			v := reopen(t, r, func(dir string) {
				for _, folder := range blocked {
					require.NoError(t, os.Remove(filepath.Join(dir, folder)))
					require.NoError(t, os.WriteFile(filepath.Join(dir, folder), []byte("x"), 0o600))
				}
			})

			state := v.State()

			want := map[string]string{
				"two":   "the folders personas and decisions cannot hold records. Replace them with plain folders named in lower case",
				"three": "the folders personas, decisions and standups cannot hold records. Replace them with plain folders named in lower case",
				"four":  "the folders personas, decisions, standups and research cannot hold records. Replace them with plain folders named in lower case",
			}[name]
			require.Equal(t, want, state.Problem)
			require.NotContains(t, state.Problem, r.dir)
			require.NotEmpty(t, state.Detail)
		})
	}
}
