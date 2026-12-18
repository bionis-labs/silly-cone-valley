package sshfile_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshfile"
)

const (
	blob = "AAAAC3NzaC1lZDI1NTE5AAAAIPhoneKeyBlobForTests0000000000000000000"
	line = `restrict,port-forwarding,permitopen="127.0.0.1:7777",command="/bin/scv-ssh" ssh-ed25519 ` + blob + " phone\n"
)

func keysPath(home string) string { return filepath.Join(home, ".ssh", "authorized_keys") }

func readKeys(t *testing.T, home string) string {
	t.Helper()
	data, err := os.ReadFile(keysPath(home))
	require.NoError(t, err)
	return string(data)
}

func seed(t *testing.T, home, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(keysPath(home), []byte(content), 0o600))
}

func TestAppend_CreatesSSHFolderAt0700AndFileAt0600(t *testing.T) {
	home := t.TempDir()

	added, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.NoError(t, err)
	require.True(t, added)
	folder, err := os.Stat(filepath.Join(home, ".ssh"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), folder.Mode().Perm())
	file, err := os.Stat(keysPath(home))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), file.Mode().Perm())
	require.Equal(t, line, readKeys(t, home))
}

func TestAppend_LeavesOtherLinesByteForByte(t *testing.T) {
	home := t.TempDir()
	old := "ssh-rsa AAAAB3one a@b\n# a comment\n\tssh-ed25519 AAAAC3two c@d"
	seed(t, home, old)

	added, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.NoError(t, err)
	require.True(t, added)
	require.Equal(t, old+"\n"+line, readKeys(t, home))
}

func TestAppend_AddsNoBlankLineWhenTheFileEndsInANewline(t *testing.T) {
	home := t.TempDir()
	old := "ssh-rsa AAAAB3one a@b\n"
	seed(t, home, old)

	_, err := sshfile.New(home).Append(t.Context(), strings.TrimSuffix(line, "\n"), blob)

	require.NoError(t, err)
	require.Equal(t, old+line, readKeys(t, home))
}

func TestAppend_SameKeyTwiceAppendsOnce(t *testing.T) {
	home := t.TempDir()
	store := sshfile.New(home)
	_, err := store.Append(t.Context(), line, blob)
	require.NoError(t, err)

	added, err := store.Append(t.Context(), line, blob)

	require.NoError(t, err)
	require.False(t, added)
	require.Equal(t, line, readKeys(t, home))
}

func TestAppend_SameBlobUnderOtherOptionsIsNotAppended(t *testing.T) {
	home := t.TempDir()
	old := `command="/usr/bin/other" ssh-ed25519 ` + blob + " old-comment\n"
	seed(t, home, old)

	added, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.NoError(t, err)
	require.False(t, added)
	require.Equal(t, old, readKeys(t, home))
}

func TestAppend_ACommentedOutCopyDoesNotCount(t *testing.T) {
	home := t.TempDir()
	old := "# ssh-ed25519 " + blob + " phone\n"
	seed(t, home, old)

	added, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.NoError(t, err)
	require.True(t, added)
	require.Equal(t, old+line, readKeys(t, home))
}

func TestAppend_RefusesALineWithAnEmbeddedNewline(t *testing.T) {
	home := t.TempDir()

	_, err := sshfile.New(home).Append(t.Context(), "one\ntwo", blob)

	require.ErrorIs(t, err, domain.ErrInvalid)
	invalid, ok := errors.AsType[*domain.ValidationError](err)
	require.True(t, ok)
	require.Equal(t, "line", invalid.Field)
	require.Equal(t, "must be one line", invalid.Reason)
	require.NoFileExists(t, keysPath(home))
}

func TestAppend_RefusesASymlinkedSSHFolder(t *testing.T) {
	home := t.TempDir()
	elsewhere := t.TempDir()
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(home, ".ssh")))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.ErrorIs(t, err, domain.ErrConflict)
	requireLinked(t, err, filepath.Join(home, ".ssh"))
	require.NoFileExists(t, filepath.Join(elsewhere, "authorized_keys"))
}

func TestAppend_RefusesASymlinkedFile(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, ".ssh"), 0o700))
	target := filepath.Join(t.TempDir(), "keys")
	require.NoError(t, os.WriteFile(target, []byte("ssh-rsa AAAAB3one a@b\n"), 0o600))
	require.NoError(t, os.Symlink(target, keysPath(home)))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	requireLinked(t, err, keysPath(home))
	data, readErr := os.ReadFile(target)
	require.NoError(t, readErr)
	require.Equal(t, "ssh-rsa AAAAB3one a@b\n", string(data))
}

func TestAppend_RefusesAGroupWritableSSHFolder(t *testing.T) {
	home := t.TempDir()
	seed(t, home, "")
	folder := filepath.Join(home, ".ssh")
	require.NoError(t, os.Chmod(folder, 0o770))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.ErrorIs(t, err, domain.ErrConflict)
	loose, ok := errorsAsLoose(err)
	require.True(t, ok)
	require.Equal(t, folder, loose.Path)
	require.Contains(t, err.Error(), folder)
	require.Contains(t, err.Error(), "0770")
	require.Equal(t, looseSentence(folder, "0770"), conflictReason(t, err))
	require.Empty(t, readKeys(t, home))
}

func TestAppend_RefusesAGroupWritableFile(t *testing.T) {
	home := t.TempDir()
	seed(t, home, "ssh-rsa AAAAB3one a@b\n")
	require.NoError(t, os.Chmod(keysPath(home), 0o662))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Contains(t, err.Error(), keysPath(home))
	require.Contains(t, err.Error(), "0662")
	require.Equal(t, looseSentence(keysPath(home), "0662"), conflictReason(t, err))
	require.Equal(t, "ssh-rsa AAAAB3one a@b\n", readKeys(t, home))
	info, statErr := os.Stat(keysPath(home))
	require.NoError(t, statErr)
	require.Equal(t, os.FileMode(0o662), info.Mode().Perm())
}

func TestAppend_AcceptsTheUsualModesAndLeavesThemAlone(t *testing.T) {
	for _, modes := range []struct{ folder, file os.FileMode }{{0o700, 0o644}, {0o755, 0o600}, {0o755, 0o644}} {
		home := t.TempDir()
		seed(t, home, "ssh-rsa AAAAB3one a@b\n")
		folder := filepath.Join(home, ".ssh")
		require.NoError(t, os.Chmod(folder, modes.folder))
		require.NoError(t, os.Chmod(keysPath(home), modes.file))

		added, err := sshfile.New(home).Append(t.Context(), line, blob)

		require.NoError(t, err)
		require.True(t, added)
		require.Equal(t, "ssh-rsa AAAAB3one a@b\n"+line, readKeys(t, home))
		folderInfo, err := os.Stat(folder)
		require.NoError(t, err)
		require.Equal(t, modes.folder, folderInfo.Mode().Perm())
		fileInfo, err := os.Stat(keysPath(home))
		require.NoError(t, err)
		require.Equal(t, modes.file, fileInfo.Mode().Perm())
	}
}

func TestAppend_RefusesAFileOverOneMiB(t *testing.T) {
	home := t.TempDir()
	seed(t, home, strings.Repeat("a", 1<<20+1))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.ErrorIs(t, err, sshfile.ErrTooLarge)
	require.NotErrorIs(t, err, domain.ErrTooLarge)
	refusal, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, "~/.ssh/authorized_keys is over 1 MiB, so the app leaves it alone", refusal.Reason)
}

func TestAppend_RefusesAMissingHome(t *testing.T) {
	_, err := sshfile.New(filepath.Join(t.TempDir(), "nobody")).Append(t.Context(), line, blob)

	require.Error(t, err)
}

func TestAppend_StopsOnACancelledContext(t *testing.T) {
	home := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := sshfile.New(home).Append(ctx, line, blob)

	require.ErrorIs(t, err, context.Canceled)
	require.NoDirExists(t, filepath.Join(home, ".ssh"))
}

func errorsAsLoose(err error) (*sshfile.ErrLooseMode, bool) {
	return errors.AsType[*sshfile.ErrLooseMode](err)
}

func conflictReason(t *testing.T, err error) string {
	t.Helper()
	refusal, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	return refusal.Reason
}

func looseSentence(path, mode string) string {
	return path + " has mode " + mode + " and group or others can write it, so sshd would ignore the key; run chmod go-w on it and try again"
}

func requireLinked(t *testing.T, err error, path string) {
	t.Helper()
	linked, ok := errors.AsType[*sshfile.ErrLinkedPath](err)
	require.True(t, ok)
	require.Equal(t, path, linked.Path)
	require.Equal(t, path+" is a link or a special file, so the app leaves it alone; add the line from the card to ~/.ssh/authorized_keys by hand", conflictReason(t, err))
}

func TestLines_AFolderWithNoKeysIsEmptyAndIsNotCreated(t *testing.T) {
	home := t.TempDir()

	lines, err := sshfile.New(home).Lines(t.Context())

	require.NoError(t, err)
	require.Empty(t, lines)
	_, err = os.Stat(filepath.Join(home, ".ssh"))
	require.True(t, os.IsNotExist(err))
}

func TestLines_AreTheFilesLinesAsTheyAre(t *testing.T) {
	home := t.TempDir()
	seed(t, home, "ssh-rsa AAAAB3one a@b\n# note\n"+line)

	lines, err := sshfile.New(home).Lines(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"ssh-rsa AAAAB3one a@b", "# note", strings.TrimSuffix(line, "\n"), ""}, lines)
}

func TestRemove_DropsOnlyTheLinesTheTestSaysAndKeepsEveryOtherByteAndTheMode(t *testing.T) {
	home := t.TempDir()
	old := "ssh-rsa AAAAB3one a@b\n\n# a comment\n\tssh-ed25519 AAAAC3two c@d\n"
	seed(t, home, old+line)
	require.NoError(t, os.Chmod(keysPath(home), 0o640))

	removed, err := sshfile.New(home).Remove(t.Context(), func(l string) bool { return strings.Contains(l, blob) })

	require.NoError(t, err)
	require.Equal(t, 1, removed)
	require.Equal(t, old, readKeys(t, home))
	info, err := os.Stat(keysPath(home))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Join(home, ".ssh"))
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary copy is left behind")
}

func TestRemove_TheOnlyLineLeavesAnEmptyFile(t *testing.T) {
	home := t.TempDir()
	seed(t, home, line)

	removed, err := sshfile.New(home).Remove(t.Context(), func(l string) bool { return strings.Contains(l, blob) })

	require.NoError(t, err)
	require.Equal(t, 1, removed)
	require.Empty(t, readKeys(t, home))
}

func TestRemove_NothingToDropWritesNothingAndCreatesNothing(t *testing.T) {
	home := t.TempDir()
	removed, err := sshfile.New(home).Remove(t.Context(), func(string) bool { return true })
	require.NoError(t, err)
	require.Zero(t, removed)
	_, err = os.Stat(filepath.Join(home, ".ssh"))
	require.True(t, os.IsNotExist(err))

	seed(t, home, line)
	before, err := os.Stat(keysPath(home))
	require.NoError(t, err)
	removed, err = sshfile.New(home).Remove(t.Context(), func(string) bool { return false })
	require.NoError(t, err)
	require.Zero(t, removed)
	after, err := os.Stat(keysPath(home))
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "the file was not replaced")
}

func TestRemove_RefusesALooseFileLikeAppend(t *testing.T) {
	home := t.TempDir()
	seed(t, home, line)
	require.NoError(t, os.Chmod(keysPath(home), 0o664))
	_, err := sshfile.New(home).Remove(t.Context(), func(string) bool { return true })
	var loose *sshfile.ErrLooseMode
	require.ErrorAs(t, err, &loose)
	require.Equal(t, line, readKeys(t, home))
}
