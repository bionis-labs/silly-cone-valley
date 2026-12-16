package bridges

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	memoryuc "github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

func teamConfig(t *testing.T, root string) config.Config {
	t.Helper()
	cfg := config.Defaults(root, t.TempDir())
	cfg.Team = config.TeamFull
	return cfg
}

type handedOverTask struct {
	b      *Bridges
	store  *memory.Store
	id     domain.TaskID
	first  string
	second string
}

func gitHash(t *testing.T, dir, rev string) domain.GitHash {
	t.Helper()
	hash, err := domain.ParseGitHash(git(t, dir, "rev-parse", rev))
	require.NoError(t, err)
	return hash
}

func newHandedOverTask(t *testing.T) *handedOverTask { return newHandedOverTaskWith(t, false) }

func newHandedOverTaskWith(t *testing.T, resubmitFirst bool) *handedOverTask {
	t.Helper()
	store := memory.NewStore()
	b, err := New(t.Context(), teamConfig(t, t.TempDir()), slog.New(slog.DiscardHandler), WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	id := fixtureTaskID(9)
	root := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(root, 0o755))
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "config", "user.name", "Builder")
	git(t, root, "config", "user.email", "builder@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644))
	git(t, root, "add", "-A")
	git(t, root, "commit", "--quiet", "-m", "first attempt")
	first := gitHash(t, root, "HEAD")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("two\n"), 0o644))
	git(t, root, "commit", "--quiet", "-am", "second attempt")
	second := gitHash(t, root, "HEAD")

	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	repository, err := domain.ParseRepository(root)
	require.NoError(t, err)
	mainBranch, _ := domain.ParseBranch("main")
	name, _ := domain.ParseName("Demo")
	project, projectEvents := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, mainBranch), fixtureAt)
	require.NoError(t, store.SaveProject(t.Context(), project, projectEvents...))
	ready, events := domain.CreateTask(id, projectID, fixtureContract(t), fixtureAt)
	ready, more, err := ready.MakeReady(fixtureAt)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), ready, append(events, more...)...))

	profile := fixtureProfile(t)
	base := gitHash(t, root, "HEAD~1")
	pin := domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: base}})
	checklist := []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "a.txt"}}
	attempt := func(persona domain.PersonaID, run domain.RunID, commit domain.GitHash, verdict domain.ReceiptVerdict) {
		subject, err := domain.ParseSubject(commit.String(), gitHash(t, root, commit.String()+"^{tree}").String())
		require.NoError(t, err)
		_, err = store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
			started, e1, err := current.Start(persona, run, pin, fixtureAt)
			if err != nil {
				return current, nil, err
			}
			submitted, e2, err := started.Submit(run, subject, checklist, fixtureAt)
			if err != nil {
				return current, nil, err
			}
			var receipts []domain.Receipt
			for _, g := range profile.Gates() {
				receipt, err := domain.NewReceipt(id, g.ID(), subject, verdict, nil, fixtureAt, fixtureAt.Add(time.Second))
				if err != nil {
					return current, nil, err
				}
				receipts = append(receipts, receipt)
			}
			settled, e3, err := submitted.Settle(profile, receipts, fixtureAt)
			return settled, slices.Concat(e1, e2, e3), err
		})
		require.NoError(t, err)
	}
	attempt("dinesh", "11111111-1111-4111-8111-111111111111", first, domain.VerdictFail)
	next := second
	if resubmitFirst {
		next = first
	}
	attempt("bighead", "22222222-2222-4222-8222-222222222222", next, domain.VerdictPass)
	return &handedOverTask{b: b, store: store, id: id, first: first.String(), second: second.String()}
}

func texts(entries []memoryuc.LogEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Text)
	}
	return out
}

func TestAttempts_ABuildersWorkLogHoldsOnlyTheAttemptsItAuthoredNotTheCommitsOfWhoeverCameAfter(t *testing.T) {
	w := newHandedOverTask(t)
	log := memoryuc.WorkLog{Tasks: w.b.Task, Goals: w.b.Goal, Histories: w.store, Rooms: w.b.Room}

	dinesh, err := log.Entries(t.Context(), "dinesh", domain.RoleBuilder)
	require.NoError(t, err)
	bighead, err := log.Entries(t.Context(), "bighead", domain.RoleBuilder)
	require.NoError(t, err)

	require.Contains(t, texts(dinesh), "submitted commit "+w.first[:10])
	require.NotContains(t, texts(dinesh), "submitted commit "+w.second[:10])
	require.Contains(t, texts(bighead), "submitted commit "+w.second[:10])
	require.NotContains(t, texts(bighead), "submitted commit "+w.first[:10])
}

func TestAttempts_EveryPersonaReadsTheCommitOfEveryAttempt(t *testing.T) {
	w := newHandedOverTask(t)
	reader := commitReader{tasks: w.b.Task, projects: w.store, git: w.b.Git}

	first, err := reader.Read(t.Context(), w.first[:10], "")
	require.NoError(t, err)
	second, err := reader.Read(t.Context(), w.second[:10], "")
	require.NoError(t, err, "the commit of the builder who came after is a teammate's commit and is readable")
	require.Contains(t, first, w.first[:7])
	require.Contains(t, second, w.second[:7])
	_, err = reader.Read(t.Context(), "0000000", "")
	require.ErrorIs(t, err, domain.ErrNotFound, "a commit that is in no work log does not exist")
}

func TestAttempts_EveryBuilderWhoWorkedATaskKeepsItsCardInItsThread(t *testing.T) {
	w := newHandedOverTask(t)
	cards := taskCards{tasks: w.b.Task, histories: w.store}

	dinesh, err := cards.Cards(t.Context(), "dinesh", domain.RoleBuilder)
	require.NoError(t, err)
	bighead, err := cards.Cards(t.Context(), "bighead", domain.RoleBuilder)
	require.NoError(t, err)
	gilfoyle, err := cards.Cards(t.Context(), "gilfoyle", domain.RoleBuilder)
	require.NoError(t, err)

	require.Len(t, dinesh, 1)
	require.Len(t, bighead, 1)
	require.Empty(t, gilfoyle)
	require.Equal(t, "code", dinesh[0].Kind, "a card says what kind of task it is, so a page can say published for research")
}

func TestAttempts_AnUnchangedCommitResubmittedByTheNextBuilderIsReadable(t *testing.T) {
	w := newHandedOverTaskWith(t, true)
	reader := commitReader{tasks: w.b.Task, projects: w.store, git: w.b.Git}

	_, err := reader.Read(t.Context(), w.first[:10], "")
	require.NoError(t, err)
}
