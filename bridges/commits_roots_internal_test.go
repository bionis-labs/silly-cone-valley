package bridges

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	memoryuc "github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

func repositoryWithCommit(t *testing.T, dir, file string) (domain.Repository, domain.GitHash, domain.GitHash) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	git(t, dir, "init", "--quiet", "--initial-branch=main")
	git(t, dir, "config", "user.name", "Builder")
	git(t, dir, "config", "user.email", "builder@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644))
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "-m", "base")
	base := gitHash(t, dir, "HEAD")
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644))
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "-m", "work on "+file)
	repository, err := domain.ParseRepository(dir)
	require.NoError(t, err)
	return repository, base, gitHash(t, dir, "HEAD")
}

func TestCommitRead_ACommitOfASecondRootIsReadFromThatRootAndTheWorkLogNamesEachRootsCommit(t *testing.T) {
	store := memory.NewStore()
	b, err := New(t.Context(), teamConfig(t, t.TempDir()), slog.New(slog.DiscardHandler), WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	scratch := t.TempDir()
	home, homeBase, homeWork := repositoryWithCommit(t, filepath.Join(scratch, "source"), "server.txt")
	web, webBase, webWork := repositoryWithCommit(t, filepath.Join(scratch, "web"), "page.txt")
	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	mainBranch, _ := domain.ParseBranch("main")
	name, _ := domain.ParseName("Demo")
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot("source", home, mainBranch), fixtureAt)
	project, more, err := project.AddRoot(domain.NewRepositoryRoot("web", web, mainBranch), fixtureAt)
	require.NoError(t, err)
	require.NoError(t, store.SaveProject(t.Context(), project, slices.Concat(events, more)...))
	id := fixtureTaskID(7)
	created, events := domain.CreateTask(id, projectID, fixtureContract(t), fixtureAt)
	ready, more, err := created.MakeReady(fixtureAt)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), ready, slices.Concat(events, more)...))
	subject := func(dir string, commit domain.GitHash) domain.Subject {
		s, err := domain.ParseSubject(commit.String(), gitHash(t, dir, commit.String()+"^{tree}").String())
		require.NoError(t, err)
		return s
	}
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "source", Subject: subject(home.String(), homeWork)}, {Root: "web", Subject: subject(web.String(), webWork)}})
	require.NoError(t, err)
	pin := domain.NewPin([]domain.RootCommit{{Root: "source", Commit: homeBase}, {Root: "web", Commit: webBase}})
	_, err = store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		started, e1, err := current.Start("dinesh", "11111111-1111-4111-8111-111111111111", pin, fixtureAt)
		if err != nil {
			return current, nil, err
		}
		submitted, e2, err := started.SubmitDelivery("11111111-1111-4111-8111-111111111111", delivery, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "page.txt"}}, fixtureAt)
		return submitted, slices.Concat(e1, e2), err
	})
	require.NoError(t, err)
	reader := commitReader{tasks: b.Task, projects: store, git: b.Git}

	page, err := reader.Read(t.Context(), webWork.String()[:10], "page.txt")
	require.NoError(t, err, "a commit of the web root is read from the web repository")
	server, err := reader.Read(t.Context(), homeWork.String()[:10], "")
	require.NoError(t, err)
	_, err = reader.Read(t.Context(), delivery.Subject().Commit().String()[:10], "")

	require.Equal(t, "page.txt\n", page)
	require.Contains(t, server, "work on server.txt")
	require.ErrorIs(t, err, domain.ErrNotFound, "the digest of a delivery names no commit in any repository")
	log := memoryuc.WorkLog{Tasks: b.Task, Goals: b.Goal, Histories: store, Rooms: b.Room}
	entries, err := log.Entries(t.Context(), "dinesh", domain.RoleBuilder)
	require.NoError(t, err)
	require.Contains(t, texts(entries), "submitted commits "+homeWork.String()[:10]+" in source, "+webWork.String()[:10]+" in web")
}
