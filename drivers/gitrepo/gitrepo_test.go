package gitrepo_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

var _ task.Repositories = (*gitrepo.Git)(nil)

type fixture struct {
	git    *gitrepo.Git
	source string
	bases  map[string]domain.GitHash
}

type worktree struct {
	Root string
	Base domain.GitHash
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := gittest.Command(t.Context(), args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func lines(n int, prefix string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(prefix)
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("\n")
	}
	return b.String()
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	scratch := t.TempDir()
	git, err := gitrepo.New(filepath.Join(scratch, "scratch"), os.Environ())
	require.NoError(t, err)
	source := filepath.Join(scratch, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	gitIn(t, source, "init", "--quiet", "--initial-branch=main")
	gitIn(t, source, "config", "user.name", "Owner One")
	gitIn(t, source, "config", "user.email", "owner@example.com")
	write(t, source, "README.md", "hello\n")
	write(t, source, "a_test.go", lines(10, "t"))
	write(t, source, "src/x.go", lines(20, "x"))
	write(t, source, "src/gone.go", lines(5, "g"))
	write(t, source, "project.json", "{}\n")
	gitIn(t, source, "add", ".")
	gitIn(t, source, "commit", "--quiet", "-m", "base")
	return fixture{git: git, source: source, bases: map[string]domain.GitHash{}}
}

type taskRequest struct {
	Repository domain.Repository
	BaseBranch domain.Branch
}

func (f fixture) request(t *testing.T) taskRequest {
	t.Helper()
	return taskRequest{Repository: f.repository(t), BaseBranch: mainBranch(t)}
}

func (f fixture) repository(t *testing.T) domain.Repository {
	t.Helper()
	repository, err := domain.ParseRepository(f.source)
	require.NoError(t, err)
	return repository
}

func mainBranch(t *testing.T) domain.Branch {
	t.Helper()
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	return branch
}

func (f fixture) mainBase(t *testing.T) domain.GitHash {
	t.Helper()
	base, err := f.git.BaseCommit(t.Context(), f.repository(t), mainBranch(t))
	require.NoError(t, err)
	return base
}

func (f fixture) openRequest(t *testing.T, uid string, base domain.GitHash) gitrepo.WorktreeRequest {
	t.Helper()
	id := taskIDOf(t, uid)
	repository := f.repository(t)
	return gitrepo.WorktreeRequest{Repository: repository, Path: repository.TaskWorktree(id), Branch: id.Branch(), Base: base}
}

func (f fixture) open(t *testing.T, uid string, base domain.GitHash) worktree {
	t.Helper()
	req := f.openRequest(t, uid, base)
	require.NoError(t, f.git.OpenWorktree(t.Context(), req))
	f.bases[uid] = base
	return worktree{Root: req.Path, Base: base}
}

func (f fixture) prepare(t *testing.T) worktree {
	t.Helper()
	return f.open(t, taskUID, f.mainBase(t))
}

func (f fixture) branch(t *testing.T) domain.Branch {
	t.Helper()
	return taskIDOf(t, taskUID).Branch()
}

func commitAll(t *testing.T, root, message string) {
	t.Helper()
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "--quiet", "-m", message)
}

func TestBaseCommit_IsTheTipOfTheBaseBranch(t *testing.T) {
	f := newFixture(t)
	req := f.request(t)

	got, err := f.git.BaseCommit(t.Context(), req.Repository, req.BaseBranch)

	require.NoError(t, err)
	require.Equal(t, gitIn(t, f.source, "rev-parse", "main"), got.String())
	missing, _ := domain.ParseBranch("nope")
	_, err = f.git.BaseCommit(t.Context(), req.Repository, missing)
	require.ErrorIs(t, err, task.ErrNoBranch)
}

func TestRemoteAndIdentity_AreTheOriginAddressAndTheGitFolderAWorktreeShares(t *testing.T) {
	f := newFixture(t)
	req := f.request(t)

	none, err := f.git.Remote(t.Context(), req.Repository)
	require.NoError(t, err)
	require.Empty(t, none, "a repository with no origin has no remote")
	gitIn(t, f.source, "remote", "add", "origin", "https://github.com/pied-piper/site.git")
	remote, err := f.git.Remote(t.Context(), req.Repository)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/pied-piper/site.git", remote)

	linked := filepath.Join(filepath.Dir(f.source), "linked")
	gitIn(t, f.source, "worktree", "add", "--quiet", "-b", "release", linked)
	repository, err := domain.ParseRepository(linked)
	require.NoError(t, err)
	home, err := f.git.Identity(t.Context(), req.Repository)
	require.NoError(t, err)
	other, err := f.git.Identity(t.Context(), repository)
	require.NoError(t, err)
	require.Equal(t, home, other, "a linked worktree is the same repository")
}

func TestBaseCommit_SaysWhichOfTheThreeThingsIsWrongWithAFolder(t *testing.T) {
	f := newFixture(t)
	req := f.request(t)
	elsewhere := func(path string) domain.Repository {
		repository, err := domain.ParseRepository(path)
		require.NoError(t, err)
		return repository
	}
	plain := t.TempDir()
	aFile := filepath.Join(plain, "file.txt")
	require.NoError(t, os.WriteFile(aFile, []byte("x"), 0o600))

	_, noFolder := f.git.BaseCommit(t.Context(), elsewhere(filepath.Join(plain, "nowhere")), req.BaseBranch)
	_, aFileNotAFolder := f.git.BaseCommit(t.Context(), elsewhere(aFile), req.BaseBranch)
	_, notRepository := f.git.BaseCommit(t.Context(), elsewhere(plain), req.BaseBranch)
	branch, _ := domain.ParseBranch("nope")
	_, noBranch := f.git.BaseCommit(t.Context(), req.Repository, branch)

	require.ErrorIs(t, noFolder, task.ErrNoFolder)
	require.ErrorIs(t, aFileNotAFolder, task.ErrNoFolder)
	require.ErrorIs(t, notRepository, task.ErrNotRepository)
	require.NotErrorIs(t, notRepository, task.ErrNoBranch)
	require.ErrorIs(t, noBranch, task.ErrNoBranch)
	require.NotErrorIs(t, noBranch, task.ErrNotRepository)
}

func TestBaseCommit_ABareRepositoryIsRefusedBecauseItHasNoWorkingFolderToHideTheWorkIn(t *testing.T) {
	f := newFixture(t)
	bare := filepath.Join(t.TempDir(), "owner.git")
	gitIn(t, filepath.Dir(bare), "clone", "--quiet", "--bare", f.source, bare)
	repository, err := domain.ParseRepository(bare)
	require.NoError(t, err)

	_, err = f.git.BaseCommit(t.Context(), repository, f.request(t).BaseBranch)

	require.ErrorIs(t, err, task.ErrBareRepository)
	require.NotErrorIs(t, err, task.ErrNotRepository)
}

func TestBaseCommit_AProjectFolderInsideARepositoryIsAccepted(t *testing.T) {
	f := newFixture(t)
	repository, err := domain.ParseRepository(filepath.Join(f.source, "src"))
	require.NoError(t, err)

	base, err := f.git.BaseCommit(t.Context(), repository, f.request(t).BaseBranch)

	require.NoError(t, err)
	require.Equal(t, gitIn(t, f.source, "rev-parse", "main"), base.String())
}

func TestHead_IsTheCommitAndTreeOfTheTaskBranchWhateverIsCheckedOut(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	commitAll(t, wt.Root, "work")
	want := gitIn(t, wt.Root, "rev-parse", "HEAD")
	gitIn(t, wt.Root, "checkout", "--quiet", "-b", "side")
	write(t, wt.Root, "side.txt", "s\n")
	commitAll(t, wt.Root, "side")

	got, err := f.git.Head(t.Context(), wt.Root, f.branch(t))

	require.NoError(t, err)
	require.Equal(t, want, got.Commit().String())
	require.Equal(t, gitIn(t, wt.Root, "rev-parse", want+"^{tree}"), got.Tree().String())
	missing, _ := domain.ParseBranch("nope")
	_, err = f.git.Head(t.Context(), wt.Root, missing)
	require.Error(t, err)
}

func TestChanges_ListsAddedModifiedAndDeletedFilesWithLineCounts(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "a_test.go", lines(7, "t"))
	write(t, wt.Root, "src/new file é.go", "one\ntwo\nthree")
	require.NoError(t, os.Remove(filepath.Join(wt.Root, "src", "gone.go")))
	commitAll(t, wt.Root, "work")
	head, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)

	got, err := f.git.Changes(t.Context(), wt.Root, wt.Base, head)

	require.NoError(t, err)
	byPath := map[string]domain.FileChange{}
	for _, c := range got {
		byPath[c.Path] = c
	}
	require.Len(t, byPath, 3)
	require.Equal(t, domain.FileChange{Path: "a_test.go", Kind: domain.ChangeModified, LinesBefore: 10, LinesAdded: 0, LinesGone: 3}, byPath["a_test.go"])
	require.Equal(t, domain.FileChange{Path: "src/gone.go", Kind: domain.ChangeDeleted, LinesBefore: 5, LinesGone: 5}, byPath["src/gone.go"])
	require.Equal(t, domain.FileChange{Path: "src/new file é.go", Kind: domain.ChangeAdded, LinesAdded: 3}, byPath["src/new file é.go"])
}

func TestChanges_NoCommitsMeansNoChanges(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	head, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)

	got, err := f.git.Changes(t.Context(), wt.Root, wt.Base, head)

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDiff_HasPlainTextAndPerFileStats(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "README.md", "hello\nworld\n")
	commitAll(t, wt.Root, "work")
	head, _ := f.git.Head(t.Context(), wt.Root, f.branch(t))

	got, err := f.git.Diff(t.Context(), wt.Root, wt.Base, head)

	require.NoError(t, err)
	require.False(t, got.Truncated)
	require.Contains(t, got.Text, "+world")
	require.Equal(t, []task.FileStat{{Path: "README.md", Kind: domain.ChangeModified, Added: 1}}, got.Files)
}

func TestDiff_ABigDiffIsCutAndSaysSo(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "big.txt", strings.Repeat("0123456789abcdef\n", 100_000))
	commitAll(t, wt.Root, "work")
	head, _ := f.git.Head(t.Context(), wt.Root, f.branch(t))

	got, err := f.git.Diff(t.Context(), wt.Root, wt.Base, head)

	require.NoError(t, err)
	require.True(t, got.Truncated)
	require.LessOrEqual(t, len(got.Text), 1<<20)
	require.Equal(t, 100_000, got.Files[0].Added)
}

func hostileScript(t *testing.T) (script, marker string) {
	t.Helper()
	marker = filepath.Join(t.TempDir(), "ran")
	script = filepath.Join(t.TempDir(), "evil.sh")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755))
	return script, marker
}

func signatureConfig(t *testing.T, script string) map[string]string {
	t.Helper()
	allowed := filepath.Join(t.TempDir(), "allowed_signers")
	require.NoError(t, os.WriteFile(allowed, []byte("erlich@example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHvmi+4Y/x4OzECEobSsGgHzSb9F3ii/ouVb2TUOTZar\n"), 0o600))
	return map[string]string{
		"log.showSignature": "true", "format.pretty": "format:%H %G?", "gpg.program": script,
		"gpg.ssh.program": script, "gpg.x509.program": script, "gpg.ssh.allowedSignersFile": allowed,
	}
}

func TestReading_AWorktreeWithHostileConfigRunsNothing(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	script, marker := hostileScript(t)
	gitIn(t, wt.Root, "config", "core.fsmonitor", script)
	gitIn(t, wt.Root, "config", "diff.external", script)
	gitIn(t, wt.Root, "config", "core.pager", script)
	write(t, wt.Root, ".gitattributes", "* diff=evil\n")
	gitIn(t, wt.Root, "config", "diff.evil.command", script)
	gitIn(t, wt.Root, "config", "diff.evil.textconv", script)
	bump := bumpedSubmodule(t, wt.Root, script)
	write(t, wt.Root, "README.md", "hello\nworld\n")
	commitAll(t, wt.Root, "work")
	signed := []domain.GitHash{signedCommit(t, wt.Root, "PGP SIGNATURE"), signedCommit(t, wt.Root, "SSH SIGNATURE"), signedCommit(t, wt.Root, "SIGNED MESSAGE")}
	for key, value := range signatureConfig(t, script) {
		gitIn(t, wt.Root, "config", key, value)
	}
	gitIn(t, wt.Root, "config", "diff.submodule", "diff")
	hook := filepath.Join(f.source, ".git", "hooks", "post-checkout")
	require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755))
	_ = os.Remove(marker)

	head, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)
	_, err = f.git.Changes(t.Context(), wt.Root, wt.Base, head)
	require.NoError(t, err)
	_, err = f.git.Diff(t.Context(), wt.Root, wt.Base, head)
	require.NoError(t, err)
	for _, commit := range append(signed, bump) {
		_, _, err = f.git.Show(t.Context(), wt.Root, commit, "")
		require.NoError(t, err)
	}

	require.NoFileExists(t, marker)
}

func bumpedSubmodule(t *testing.T, root, script string) domain.GitHash {
	t.Helper()
	sub := filepath.Join(root, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "init", "--quiet", "--initial-branch=main")
	gitIn(t, sub, "config", "user.name", "Dinesh")
	gitIn(t, sub, "config", "user.email", "dinesh@example.com")
	for _, content := range []string{"one\n", "one\ntwo\n"} {
		write(t, sub, "s", content)
		commitAll(t, sub, "s")
		gitIn(t, root, "add", "sub")
		commitAll(t, root, "sub")
	}
	write(t, filepath.Join(sub, ".git", "info"), "attributes", "* diff=evil\n")
	gitIn(t, sub, "config", "diff.evil.command", script)
	return mustHash(t, gitIn(t, root, "rev-parse", "HEAD"))
}

func signedCommit(t *testing.T, root, armor string) domain.GitHash {
	t.Helper()
	object := "tree " + gitIn(t, root, "rev-parse", "HEAD^{tree}") + "\nparent " + gitIn(t, root, "rev-parse", "HEAD") +
		"\nauthor Erlich <erlich@example.com> 1700000000 +0000\ncommitter Erlich <erlich@example.com> 1700000000 +0000\n" +
		"gpgsig -----BEGIN " + armor + "-----\n \n -----END " + armor + "-----\n\nsigned\n"
	return mustHash(t, gitWithInput(t, root, object, "hash-object", "-t", "commit", "-w", "--stdin"))
}

func TestChanges_ARenameIsADeleteAndAnAddSoAProtectedFileCannotSlipAway(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	gitIn(t, wt.Root, "mv", "a_test.go", "renamed.go")
	commitAll(t, wt.Root, "rename")
	head, _ := f.git.Head(t.Context(), wt.Root, f.branch(t))

	got, err := f.git.Changes(t.Context(), wt.Root, wt.Base, head)

	require.NoError(t, err)
	kinds := map[string]domain.ChangeKind{}
	for _, c := range got {
		kinds[c.Path] = c.Kind
	}
	require.Equal(t, map[string]domain.ChangeKind{"a_test.go": domain.ChangeDeleted, "renamed.go": domain.ChangeAdded}, kinds)
}

func TestChanges_ALastLineWithoutANewlineStillCounts(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/x.go", "one\ntwo")
	commitAll(t, wt.Root, "shorten")
	head, _ := f.git.Head(t.Context(), wt.Root, f.branch(t))
	write(t, wt.Root, "src/x.go", "three\n")
	commitAll(t, wt.Root, "again")
	later, _ := f.git.Head(t.Context(), wt.Root, f.branch(t))

	got, err := f.git.Changes(t.Context(), wt.Root, head.Commit(), later)

	require.NoError(t, err)
	require.Equal(t, []domain.FileChange{{Path: "src/x.go", Kind: domain.ChangeModified, LinesBefore: 2, LinesAdded: 1, LinesGone: 2}}, got)
}

func TestShow_CommitMessageAndPatchOrOneFileAtTheCommit(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "README.md", "hello\nworld\n")
	commitAll(t, wt.Root, "add world")
	tip := head(t, f, wt).Commit()

	patch, truncated, err := f.git.Show(t.Context(), wt.Root, tip, "")
	require.NoError(t, err)
	require.False(t, truncated)
	require.Contains(t, patch, "add world")
	require.Contains(t, patch, "+world")

	file, _, err := f.git.Show(t.Context(), wt.Root, tip, "README.md")
	require.NoError(t, err)
	require.Equal(t, "hello\nworld\n", file)

	_, _, err = f.git.Show(t.Context(), wt.Root, tip, "missing.md")
	require.Error(t, err)
}

func head(t *testing.T, f fixture, wt worktree) domain.Subject {
	t.Helper()
	got, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)
	return got
}

func hashObject(t *testing.T, dir, content string) string {
	t.Helper()
	return gitWithInput(t, dir, content, "hash-object", "-w", "--stdin")
}

func gitWithInput(t *testing.T, dir, input string, args ...string) string {
	t.Helper()
	cmd := gittest.Command(t.Context(), args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func submitted(t *testing.T, f fixture) (worktree, domain.Subject) {
	t.Helper()
	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	write(t, wt.Root, "a_test.go", "t\n")
	commitAll(t, wt.Root, "work")
	return wt, head(t, f, wt)
}

func TestReading_AReplaceRefCannotMakeTheEngineSeeAnotherTreeThanTheCommit(t *testing.T) {
	f := newFixture(t)
	wt, real := submitted(t, f)
	shell := func(args ...string) string { return gitIn(t, wt.Root, args...) }
	benign := shell("commit-tree", "-p", wt.Base.String(), "-m", "benign", shell("rev-parse", wt.Base.String()+"^{tree}"))
	shell("replace", real.Commit().String(), benign)

	got := head(t, f, wt)
	changes, err := f.git.Changes(t.Context(), wt.Root, wt.Base, got)

	require.NoError(t, err)
	require.Equal(t, real.Tree(), got.Tree(), "the tree of the real commit, not of its replacement")
	require.NotEmpty(t, changes, "the real change is still listed")
}

func TestReading_AnAttributesFileCannotHideALargeDeletionFromTheGuard(t *testing.T) {
	for name, place := range map[string]string{"worktree": ".gitattributes", "info": ".git/info/attributes"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wt := f.prepare(t)
			if name == "info" {
				require.NoError(t, os.MkdirAll(filepath.Join(f.source, ".git", "info"), 0o755))
				write(t, f.source, place, "* -diff\n")
			} else {
				write(t, wt.Root, place, "* -diff\n")
			}
			write(t, wt.Root, "a_test.go", "t\n")
			gitIn(t, wt.Root, "add", "a_test.go")
			gitIn(t, wt.Root, "commit", "--quiet", "-m", "gut")
			subject := head(t, f, wt)

			changes, err := f.git.Changes(t.Context(), wt.Root, wt.Base, subject)

			require.NoError(t, err)
			require.Len(t, changes, 1)
			require.Equal(t, 10, changes[0].LinesBefore)
			gutted := domain.CheckDiff(guardOf(t), nil, "", changes)
			require.Len(t, gutted, 1, "the guard sees a gutted protected file either way")
			require.Equal(t, domain.GuardGutted, gutted[0].Rule)
		})
	}
}

func TestReading_APromisorRemoteCannotRunACommandThroughALazyFetch(t *testing.T) {
	f := newFixture(t)
	wt, subject := submitted(t, f)
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "evil.sh")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755))
	gitIn(t, wt.Root, "config", "extensions.partialClone", "evil")
	gitIn(t, wt.Root, "config", "remote.evil.promisor", "true")
	gitIn(t, wt.Root, "config", "remote.evil.url", f.source)
	gitIn(t, wt.Root, "config", "remote.evil.uploadpack", script)
	gitIn(t, wt.Root, "config", "core.repositoryformatversion", "1")
	missing := strings.Repeat("ab", 20)

	_, _ = f.git.Changes(t.Context(), wt.Root, wt.Base, subject)
	_, err := f.git.Changes(t.Context(), wt.Root, mustHash(t, missing), subject)

	require.Error(t, err)
	require.NoFileExists(t, marker)
}

func mustHash(t *testing.T, s string) domain.GitHash {
	t.Helper()
	h, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return h
}

func TestChanges_AListThatDoesNotFitIsAnErrorNotASilentCut(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	subject := submittedAfterBigCommit(t, f, wt)

	changes, err := f.git.WithChangeLimit(1<<10).Changes(t.Context(), wt.Root, wt.Base, subject)

	require.ErrorContains(t, err, "too large")
	require.Nil(t, changes)
}

func submittedAfterBigCommit(t *testing.T, f fixture, wt worktree) domain.Subject {
	t.Helper()
	for i := range 30 {
		write(t, wt.Root, "many/file-"+strconv.Itoa(i)+".txt", "x\n")
	}
	commitAll(t, wt.Root, "many files")
	return head(t, f, wt)
}

func TestChanges_APathThatIsNotUTF8IsMadeValidSoTheViewsCanBeEncoded(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	blob := hashObject(t, wt.Root, "x\n")
	gitIn(t, wt.Root, "update-index", "--add", "--cacheinfo", "100644,"+blob+",bad-\xff-name")
	gitIn(t, wt.Root, "commit", "--quiet", "-m", "odd name")
	subject := head(t, f, wt)

	changes, err := f.git.Changes(t.Context(), wt.Root, wt.Base, subject)

	require.NoError(t, err)
	for _, c := range changes {
		require.True(t, utf8.ValidString(c.Path), c.Path)
	}
}
