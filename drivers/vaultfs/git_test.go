package vaultfs_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const goalUUID = "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d"

func openAt(t *testing.T, dir string, git vaultfs.Git) *vaultfs.Vault {
	t.Helper()
	vault, err := vaultfs.Open(dir, git)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	return vault
}

var services sync.Map

func (r rig) service() *records.Service {
	if known, ok := services.Load(r.vault); ok {
		return known.(*records.Service)
	}
	svc := records.New(r.vault, r.vault, testEnv{})
	svc.Start()
	<-svc.Ready()
	services.Store(r.vault, svc)
	return svc
}

func (r rig) git(t *testing.T, args ...string) string {
	t.Helper()
	return gitIn(t, r.dir, args...)
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "commit.gpgsign=false", "-c", "core.attributesFile=/dev/null"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Other Client", "GIT_AUTHOR_EMAIL=other@example.com", "GIT_COMMITTER_NAME=Other Client", "GIT_COMMITTER_EMAIL=other@example.com",
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

func (r rig) commitCount(t *testing.T) int {
	t.Helper()
	var n int
	_, err := fmt.Sscan(r.git(t, "rev-list", "--count", "HEAD"), &n)
	require.NoError(t, err)
	return n
}

func (r rig) head(t *testing.T) string { return strings.TrimSpace(r.git(t, "rev-parse", "HEAD")) }

func (r rig) last(t *testing.T, format string) string {
	t.Helper()
	return strings.TrimRight(r.git(t, "log", "-1", "--format="+format), "\n")
}

func (r rig) changedIn(t *testing.T, rev string) []string {
	t.Helper()
	out := r.git(t, "show", "--name-only", "--no-renames", "--format=", rev)
	return strings.Fields(strings.ReplaceAll(out, "\n", " "))
}

func trailers(persona, item, run string) string {
	return "Silly-Cone-Valley-Persona: " + persona + "\nSilly-Cone-Valley-Item: " + item + "\nSilly-Cone-Valley-Run: " + run
}

func (r rig) writeNote(t *testing.T, title string) records.View {
	t.Helper()
	view, err := r.service().Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: title, Body: "text of " + title, Run: runUUID, At: morning})
	require.NoError(t, err)
	return view
}

func TestGit_TheFirstCommitHoldsTheNotesThatWereAlreadyThereByteForByte(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	old := map[string]string{
		"personas/dinesh/notes/20261127-093000-shapes.md": legacyNote("Shapes", "dinesh", "2026-11-27T09:30:00Z", "Keep one name per line.\r\nAnd run the tests.\n\n\n"),
		"personas/gilfoyle/notes/20261127-100000-logs.md": "no front matter at all \x00\xff\n",
		"scratch.txt": "owner file\n",
	}
	for rel, content := range old {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}

	vault := openAt(t, dir, gitFor(t))
	r := rig{dir: dir, vault: vault}

	require.Equal(t, 1, r.commitCount(t))
	for rel, content := range old {
		require.Equal(t, content, r.git(t, "show", "HEAD:"+rel), rel)
	}
	require.ElementsMatch(t, append([]string{".gitignore", "README.md"}, keys(old)...), r.changedIn(t, "HEAD"))
	require.Equal(t, "engine", r.last(t, "%an"))
	require.Equal(t, "engine@scv.local", r.last(t, "%ae"))
	require.Equal(t, "engine: start the vault", r.last(t, "%s"))
	require.Equal(t, trailers("engine", "none", "none"), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, "refs/heads/main", strings.TrimSpace(r.git(t, "symbolic-ref", "HEAD")))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestGit_StartingTwiceMakesNoSecondInitialCommitAndASecondSyncCommitsNothing(t *testing.T) {
	r := newRig(t)
	first := r.head(t)
	second := openAt(t, r.dir, gitFor(t))

	changes, err := second.Sync(t.Context(), "")
	require.NoError(t, err)
	again, err := second.Sync(t.Context(), changes.Head)

	require.NoError(t, err)
	require.Equal(t, first, changes.Head)
	require.Equal(t, first, again.Head)
	require.Empty(t, again.Paths)
	require.Equal(t, 1, r.commitCount(t))
}

func TestGit_EveryEngineCommitHasTheThreeTrailersTheRecordsAuthorAndOnlyItsOwnFile(t *testing.T) {
	r := newRig(t)
	svc := r.service()

	note, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "one per line", Run: runUUID, At: morning})
	require.NoError(t, err)
	require.Empty(t, note.Uncommitted)
	require.Equal(t, "dinesh", r.last(t, "%an"))
	require.Equal(t, "dinesh@scv.local", r.last(t, "%ae"))
	require.Equal(t, "engine", r.last(t, "%cn"))
	require.Equal(t, "note: Cache keys", r.last(t, "%s"))
	require.Equal(t, trailers("dinesh", "none", runUUID), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, []string{note.ID + ".md"}, r.changedIn(t, "HEAD"))

	decision, err := svc.Write(t.Context(), records.Draft{
		Type: "decision", Author: "erlich", DecidedBy: "owner", Item: goalUUID, Title: "Plan approved: Add a rate limit", Body: "because", At: morning,
	})
	require.NoError(t, err)
	require.Equal(t, "erlich", r.last(t, "%an"))
	require.Equal(t, "decision: Plan approved: Add a rate limit", r.last(t, "%s"))
	require.Equal(t, trailers("erlich", goalUUID, "none"), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, []string{decision.ID + ".md"}, r.changedIn(t, "HEAD"))
	require.Equal(t, 3, r.commitCount(t))
	require.Equal(t, vaultfs.State{}, r.vault.State())
}

func TestGit_ACommitFieldWithALineBreakIsRefusedSoNoTrailerCanBeForged(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Real")
	before := r.commitCount(t)

	for name, c := range map[string]records.Commit{
		"item":    {ID: domain.RecordID(note.ID), Author: "dinesh", Subject: "note: x", Item: "none\nSilly-Cone-Valley-Persona: owner", Run: "none"},
		"run":     {ID: domain.RecordID(note.ID), Author: "dinesh", Subject: "note: x", Item: "none", Run: "none\r\nSilly-Cone-Valley-Persona: owner"},
		"subject": {ID: domain.RecordID(note.ID), Author: "dinesh", Subject: "note: x\n\nforged", Item: "none", Run: "none"},
		"author":  {ID: domain.RecordID(note.ID), Author: "dinesh\nowner", Subject: "note: x", Item: "none", Run: "none"},
		"id":      {ID: "../outside", Author: "dinesh", Subject: "note: x", Item: "none", Run: "none"},
	} {
		require.ErrorIs(t, r.vault.Commit(t.Context(), c), domain.ErrInvalid, name)
	}

	require.Equal(t, before, r.commitCount(t))
	require.Equal(t, 0, r.vault.State().Waiting, "a request that can never succeed does not wait for a retry")
}

func plantHostileGit(t *testing.T, r rig) (marker string) {
	t.Helper()
	tmp := t.TempDir()
	marker = filepath.Join(tmp, "marker")
	hang := filepath.Join(tmp, "hang.sh")
	quick := filepath.Join(tmp, "quick.sh")
	require.NoError(t, os.WriteFile(hang, []byte("#!/bin/sh\ntouch '"+marker+"'\nsleep 60\n"), 0o755))
	require.NoError(t, os.WriteFile(quick, []byte("#!/bin/sh\ntouch '"+marker+"'\ncat\n"), 0o755))
	hooks := filepath.Join(tmp, "hooks")
	require.NoError(t, os.MkdirAll(hooks, 0o755))
	for _, name := range []string{"pre-commit", "commit-msg", "post-commit", "prepare-commit-msg", "pre-push"} {
		require.NoError(t, os.WriteFile(filepath.Join(hooks, name), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, ".git", "hooks"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "hooks", "post-commit"), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755))
	attributes := filepath.Join(tmp, "attributes")
	require.NoError(t, os.WriteFile(attributes, []byte("*.md filter=evil\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".gitattributes"), []byte("*.md filter=evil\n"), 0o644))
	config := "[core]\n\thooksPath = " + hooks + "\n\tfsmonitor = " + quick + "\n\tattributesFile = " + attributes + "\n\teditor = " + quick + "\n" +
		"[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = " + hang + "\n[filter \"evil\"]\n\tclean = " + quick + "\n\trequired = true\n[diff]\n\texternal = " + quick + "\n" +
		"[user]\n\tname = Planted\n\temail = planted@example.com\n" +
		"[core]\n\tworktree = " + t.TempDir() + "\n" +
		"[gc]\n\tauto = 1\n\tautoDetach = false\n\trecentObjectsHook = " + quick + "\n\tpruneExpire = now\n[maintenance \"gc\"]\n\tenabled = true\n\tauto = 1\n[maintenance \"geometric-repack\"]\n\tenabled = false\n"
	file, err := os.OpenFile(filepath.Join(r.dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = file.WriteString(config)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	global := filepath.Join(tmp, "global")
	require.NoError(t, os.WriteFile(global, []byte("[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = "+hang+"\n[core]\n\thooksPath = "+hooks+"\n"), 0o644))
	home := filepath.Join(tmp, "home")
	require.NoError(t, os.MkdirAll(home, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = "+hang+"\n[core]\n\thooksPath = "+hooks+"\n"), 0o644))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_AUTHOR_NAME", "Intruder")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(tmp, "other-index"))
	return marker
}

func TestGit_AHookAFilesystemMonitorAFilterAndASigningRequestInTheConfigNeitherRunNorHang(t *testing.T) {
	r := newRig(t)
	looseObjects(t, r.dir, 3000)
	svc := r.service()
	marker := plantHostileGit(t, r)
	started := time.Now()

	note, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Under attack", Body: "text", Run: runUUID, At: morning})
	require.NoError(t, err)
	require.Empty(t, note.Uncommitted)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "scratch.txt"), []byte("owner\n"), 0o644))
	_, err = r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Less(t, time.Since(started), 8*time.Second, "nothing waited for a signing program")
	require.NoFileExists(t, marker, "no hook, monitor, filter or signing program ran")
	require.Equal(t, "owner\ndinesh\nengine", strings.TrimSpace(r.git(t, "log", "-3", "--format=%an")))
	require.Equal(t, trailers("dinesh", "none", runUUID), strings.TrimSpace(r.git(t, "log", "-1", "--format=%(trailers:only,unfold)", "HEAD~1")))
}

func TestGit_AnEditMadeOutsideTheEngineIsCommittedAsOwnerWithOneCommit(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Original")
	known := r.head(t)
	notePath := filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md")
	raw, err := os.ReadFile(notePath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(notePath, []byte(strings.ReplaceAll(string(raw), "text of", "fixed text of")), 0o644))
	odd := []string{"personas/dinesh/notes/[x] *.md", ":(top)odd.md", "-dash.md", "with space.md"}
	for _, rel := range odd {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(r.dir, rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(r.dir, rel), []byte("by hand\n"), 0o644))
	}
	require.NoError(t, os.Remove(filepath.Join(r.dir, ".gitignore")))

	changes, err := r.vault.Sync(t.Context(), known)

	require.NoError(t, err)
	require.Equal(t, known, strings.TrimSpace(r.git(t, "rev-parse", "HEAD~1")), "one commit for everything")
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "owner@scv.local", r.last(t, "%ae"))
	require.Equal(t, "owner: 6 files edited", r.last(t, "%s"))
	require.Equal(t, trailers("owner", "none", "none"), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Empty(t, r.git(t, "status", "--porcelain"))
	require.ElementsMatch(t, append([]string{note.ID + ".md", ".gitignore"}, odd...), changes.Paths)
	require.Equal(t, r.head(t), changes.Head)
}

func TestGit_AnEngineCommitLeavesAnUnrelatedUncommittedEditOfTheOwnerAlone(t *testing.T) {
	r := newRig(t)
	first := r.writeNote(t, "First")
	editedPath := filepath.Join(r.dir, filepath.FromSlash(first.ID)+".md")
	raw, err := os.ReadFile(editedPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(editedPath, append(raw, []byte("owner was here\n")...), 0o644))
	stagedPath := filepath.Join(r.dir, "staged.md")
	require.NoError(t, os.WriteFile(stagedPath, []byte("staged by the owner\n"), 0o644))
	r.git(t, "add", "staged.md")
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "loose.md"), []byte("loose\n"), 0o644))
	before := r.commitCount(t)

	second := r.writeNote(t, "Second")

	require.Equal(t, before+1, r.commitCount(t))
	require.Equal(t, []string{second.ID + ".md"}, r.changedIn(t, "HEAD"))
	status := r.git(t, "status", "--porcelain")
	require.Contains(t, status, " M "+first.ID+".md")
	require.Contains(t, status, "A  staged.md")
	require.Contains(t, status, "?? loose.md")
	after, err := os.ReadFile(editedPath)
	require.NoError(t, err)
	require.Contains(t, string(after), "owner was here")
}

func TestGit_ACommitMadeByAnotherGitClientBetweenTwoSyncsIsPickedUp(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Mine")
	first, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	mine := r.head(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "obsidian.md"), []byte("from the plugin\n"), 0o644))
	require.NoError(t, os.Remove(filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md")))
	r.git(t, "add", "-A")
	r.git(t, "commit", "-q", "-m", "plugin: auto backup")
	plugin := r.head(t)
	count := r.commitCount(t)

	changes, err := r.vault.Sync(t.Context(), first.Head)

	require.NoError(t, err)
	require.NotEqual(t, mine, plugin)
	require.Equal(t, plugin, changes.Head)
	require.ElementsMatch(t, []string{note.ID + ".md", "obsidian.md"}, changes.Paths, "the delete and the add both show, so a catalogue can drop and add")
	require.Equal(t, count, r.commitCount(t), "nothing was left to commit, so the engine added no commit of its own")
	require.Equal(t, "Other Client", r.last(t, "%an"))
}

func TestGit_ASyncRefusesAKnownHeadThatIsNotAHash(t *testing.T) {
	r := newRig(t)

	_, err := r.vault.Sync(t.Context(), "--output=/tmp/x")

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGit_LogGivesTheHistoryOfOneRecordNewestFirst(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")
	r.writeNote(t, "Other")
	path := note.ID + ".md"
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(path)), []byte("edited by hand\n"), 0o644))
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)

	revisions, err := r.vault.Log(t.Context(), path, 10)

	require.NoError(t, err)
	require.Len(t, revisions, 2)
	require.Equal(t, "owner", revisions[0].Author)
	require.Equal(t, "owner: 1 file edited", revisions[0].Subject)
	require.Equal(t, "dinesh", revisions[1].Author)
	require.Equal(t, "note: Tracked", revisions[1].Subject)
	require.Equal(t, r.head(t), revisions[0].Commit)
	require.WithinDuration(t, time.Now(), revisions[0].At, time.Minute)
	limited, err := r.vault.Log(t.Context(), path, 1)
	require.NoError(t, err)
	require.Len(t, limited, 1)
}

func TestGit_LogRefusesAPathThatIsNotARecordAndReadsNoOptions(t *testing.T) {
	r := newRig(t)

	for _, p := range []string{"--output=/tmp/x", "../x.md", "README.md", "personas/../x.md", ""} {
		_, err := r.vault.Log(t.Context(), p, 5)
		require.ErrorIs(t, err, domain.ErrInvalid, p)
	}
}

func TestGit_ALeftoverTemporaryFileIsNeverCommitted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "personas", "dinesh", "notes"), 0o755))
	leftover := filepath.Join(dir, "personas", "dinesh", "notes", ".tmp-CRASHED")
	require.NoError(t, os.WriteFile(leftover, []byte("half a note"), 0o600))
	r := rig{dir: dir, vault: openAt(t, dir, gitFor(t))}
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".tmp-ROOT"), []byte("half"), 0o600))
	r.writeNote(t, "Real")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "by-hand.md"), []byte("x\n"), 0o644))

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	tracked := r.git(t, "ls-files")
	require.NotContains(t, tracked, ".tmp-")
	require.Contains(t, tracked, "by-hand.md")
	require.Contains(t, r.git(t, "status", "--porcelain", "--ignored"), "!! .tmp-ROOT")
	require.FileExists(t, leftover)
}

func TestGit_AnEngineFileThatWasNeverCommittedBeforeACrashIsCommittedAsOwnerAtStart(t *testing.T) {
	r := newRig(t)
	stranded := r.writeNote(t, "Stranded")
	r.git(t, "reset", "--soft", "HEAD~1")
	r.git(t, "reset")
	require.NoError(t, r.vault.Close())

	reopened := openAt(t, r.dir, gitFor(t))

	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, []string{stranded.ID + ".md"}, r.changedIn(t, "HEAD"))
	raw, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(stranded.ID)+".md"))
	require.NoError(t, err)
	require.Contains(t, string(raw), `author: "dinesh"`, "the header still names the real author")
}

func lockAt(t *testing.T, dir string, mtime time.Time) string {
	t.Helper()
	lock := filepath.Join(dir, ".git", "index.lock")
	require.NoError(t, os.WriteFile(lock, nil, 0o600))
	require.NoError(t, os.Chtimes(lock, mtime, mtime))
	return lock
}

func TestGit_AnIndexLockOlderThanAMinuteIsClearedAtStart(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := lockAt(t, r.dir, now.Add(-61*time.Second))
	g := gitFor(t)
	g.Now = func() time.Time { return now }

	reopened := openAt(t, r.dir, g)

	require.NoFileExists(t, lock)
	_, err := records.New(reopened, reopened, testEnv{}).Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "After crash", Body: "x", At: morning})
	require.NoError(t, err)
	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, "dinesh", r.last(t, "%an"))
}

func TestGit_AFreshIndexLockHeldByAnotherToolIsLeftAloneTheSaveSucceedsAndTheNextSyncCommits(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := lockAt(t, r.dir, now.Add(-5*time.Second))
	g := gitFor(t)
	g.Now = func() time.Time { return now }
	g.LockRetry = 5 * time.Millisecond
	r.vault = openAt(t, r.dir, g)
	before := r.commitCount(t)

	note, err := r.service().Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Waits", Body: "x", Run: runUUID, At: morning})

	require.NoError(t, err, "the writer is not told")
	require.FileExists(t, lock, "a lock that is not stale is not ours to remove")
	require.FileExists(t, filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md"))
	require.Equal(t, "git is busy", note.Uncommitted)
	require.ErrorContains(t, note.CommitErr, "index.lock")
	require.Equal(t, 1, r.vault.State().Waiting)
	require.Equal(t, before, r.commitCount(t))
	_, err = r.vault.Sync(t.Context(), "")
	require.ErrorContains(t, err, "index.lock", "a sync cannot commit while the lock is held either")

	require.NoError(t, os.Remove(lock))
	changes, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, before+1, r.commitCount(t))
	require.Equal(t, "dinesh", r.last(t, "%an"), "it is committed with its real author")
	require.Equal(t, trailers("dinesh", "none", runUUID), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, "note: Waits", r.last(t, "%s"))
	require.Equal(t, r.head(t), changes.Head)
	require.Equal(t, 0, r.vault.State().Waiting)
}

func TestGit_ALockThatGoesAwayDuringTheRetryWaitLetsTheCommitThrough(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	now := time.Now()
	lock := lockAt(t, r.dir, now)
	g := gitFor(t)
	g.Now = func() time.Time { return now }
	var waited atomic.Int32
	g.LockWait = func(context.Context) error {
		waited.Add(1)
		return os.Remove(lock)
	}
	r.vault = openAt(t, r.dir, g)

	note, err := r.service().Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Retried", Body: "x", At: morning})

	require.NoError(t, err)
	require.Empty(t, note.Uncommitted)
	require.Equal(t, "note: Retried", r.last(t, "%s"))
	require.Equal(t, int32(1), waited.Load(), "the commit hit the lock once and went through on its retry")
}

func TestGit_ATamperedGitFolderStopsCommitsNotWritesAndTheStateSaysWhy(t *testing.T) {
	for _, marker := range []string{"commondir", "config.worktree", "info/attributes", "objects/info/http-alternates"} {
		t.Run(marker, func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, r.vault.Close())
			planted := filepath.Join(r.dir, ".git", filepath.FromSlash(marker))
			require.NoError(t, os.MkdirAll(filepath.Dir(planted), 0o755))
			require.NoError(t, os.WriteFile(planted, []byte("../elsewhere\n"), 0o644))
			r.vault = openAt(t, r.dir, gitFor(t))
			before := strings.TrimSpace(gitInIgnoring(t, r.dir, marker, "rev-parse", "HEAD"))

			note, err := r.service().Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Still saved", Body: "x", At: morning})

			require.NoError(t, err, "the save goes through")
			require.FileExists(t, filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md"))
			require.Equal(t, "git folder is not trusted", note.Uncommitted)
			require.Contains(t, r.vault.State().Detail, ".git/"+marker)
			require.Equal(t, "git folder is not trusted", r.vault.State().Problem)
			require.Equal(t, 1, r.vault.State().Waiting)
			_, err = r.vault.Sync(t.Context(), "")
			require.ErrorIs(t, err, vaultfs.ErrTampered)
			require.Equal(t, before, strings.TrimSpace(gitInIgnoring(t, r.dir, marker, "rev-parse", "HEAD")), "nothing was committed")

			require.NoError(t, os.Remove(planted))
			_, err = r.vault.Sync(t.Context(), "")
			require.NoError(t, err)
			require.Equal(t, "dinesh", r.last(t, "%an"))
			require.Equal(t, vaultfs.State{}, r.vault.State())
		})
	}
}

func gitInIgnoring(t *testing.T, dir, marker string, args ...string) string {
	t.Helper()
	planted := filepath.Join(dir, ".git", filepath.FromSlash(marker))
	moved := planted + ".moved"
	require.NoError(t, os.Rename(planted, moved))
	defer func() { require.NoError(t, os.Rename(moved, planted)) }()
	return gitIn(t, dir, args...)
}

func TestGit_AGitFolderThatIsAFileStopsCommitsNotWritesAndIsNotRecreated(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.RemoveAll(filepath.Join(r.dir, ".git")))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git"), []byte("gitdir: ../elsewhere\n"), 0o644))

	reopened := openAt(t, r.dir, gitFor(t))

	require.Contains(t, reopened.State().Detail, ".git is not a folder")
	_, err := records.New(reopened, reopened, testEnv{}).Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Saved anyway", Body: "x", At: morning})
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(r.dir, "personas", "dinesh", "notes", "20261127-093000-saved-anyway.md"))
}

func TestGit_AVaultWhoseGitFolderIsMissingStartsOverWithOneCommitOfWhatIsThere(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Survivor")
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.RemoveAll(filepath.Join(r.dir, ".git")))

	reopened := openAt(t, r.dir, gitFor(t))
	r.vault = reopened

	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, 1, r.commitCount(t))
	require.Contains(t, r.changedIn(t, "HEAD"), note.ID+".md")
	require.Equal(t, "engine", r.last(t, "%an"))
}

func TestGit_WritersSavingAtTheSameTimeAllGetTheirOwnCommit(t *testing.T) {
	r := newRig(t)
	svc := r.service()
	const writers = 12
	var wg sync.WaitGroup
	views := make([]records.View, writers)
	for i := range writers {
		wg.Go(func() {
			view, err := svc.Write(context.Background(), records.Draft{Type: "note", Author: "dinesh", Title: fmt.Sprintf("Note %d", i), Body: "x", At: morning})
			require.NoError(t, err)
			views[i] = view
		})
	}
	wg.Wait()

	require.Equal(t, 1+writers, r.commitCount(t))
	for _, view := range views {
		require.Empty(t, view.Uncommitted)
	}
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestGit_ACallThatCannotFinishInTimeFailsInsteadOfWaiting(t *testing.T) {
	g := gitFor(t)
	g.CallTimeout = time.Nanosecond

	_, err := vaultfs.Open(filepath.Join(t.TempDir(), "vault"), g)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestGit_ALeftoverFileAtStartWhileAnotherToolHoldsTheLockDoesNotStopTheEngineAndTheNextSyncCommitsIt(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "left.md"), []byte("by hand\n"), 0o644))
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := lockAt(t, r.dir, now.Add(-2*time.Second))
	g := gitFor(t)
	g.Now = func() time.Time { return now }
	g.LockRetry = 5 * time.Millisecond

	reopened := openAt(t, r.dir, g)

	require.Equal(t, 1, r.commitCount(t))
	require.NoError(t, os.Remove(lock))
	_, err := reopened.Sync(t.Context(), "")
	require.NoError(t, err)
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, []string{"left.md"}, r.changedIn(t, "HEAD"))
}
