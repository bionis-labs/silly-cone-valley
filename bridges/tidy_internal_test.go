package bridges

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderlist"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func TestWorktreeTidier_ACancelledTaskWhoseFolderWasDeletedByHandStillKeepsItsCommittedWork(t *testing.T) {
	for name, forgotten := range map[string]bool{"the folder is still listed by git": false, "only the branch is left": true} {
		t.Run(name, func(t *testing.T) {
			w := newSourceWorld(t)
			prepared, err := w.source.Prepare(t.Context(), w.task, w.project, w.persona, domain.Goal{})
			require.NoError(t, err)
			git(t, prepared.Root, "commit", "--quiet", "--allow-empty", "-m", "work")
			committed := git(t, prepared.Root, "rev-parse", "HEAD")
			require.NoError(t, os.RemoveAll(prepared.Root))
			retire := work.Retirement{Dir: prepared.Root, Keep: domain.KeptRef(w.task.ID()), Always: true, Branch: w.task.Branch()}
			if forgotten {
				git(t, w.repo, "worktree", "prune")
				retire.Dir = ""
			}

			err = worktreeTidier{git: w.git}.Retire(t.Context(), w.project.Home().Repository(), retire)

			require.NoError(t, err)
			require.Equal(t, committed, git(t, w.repo, "rev-parse", domain.KeptRef(w.task.ID())+"^"))
			require.Empty(t, git(t, w.repo, "branch", "--list", w.task.Branch().String()), "the branch is gone, its work is not")
		})
	}
}

type tidyClock struct{ now time.Time }

func (c *tidyClock) Now() time.Time { return c.now }

func (c *tidyClock) NewID() string { return "" }

func TestTidy_OldWorkKeptByATidyIsKeptForThirtyDaysFromTheKeepNotFromItsCommit(t *testing.T) {
	for name, onBoard := range map[string]bool{"a task this engine does not know": false, "a task cancelled sixty days ago": true} {
		t.Run(name, func(t *testing.T) {
			w := newSourceWorld(t)
			now := time.Now()
			long := now.Add(-60 * 24 * time.Hour)
			store := memory.NewStore()
			require.NoError(t, store.SaveProject(t.Context(), w.project))
			prepared, err := w.source.Prepare(t.Context(), w.task, w.project, w.persona, domain.Goal{})
			require.NoError(t, err)
			t.Setenv("GIT_COMMITTER_DATE", long.Format(time.RFC3339))
			git(t, prepared.Root, "commit", "--quiet", "--allow-empty", "-m", "old work")
			old := git(t, prepared.Root, "rev-parse", "HEAD")
			if onBoard {
				cancelled, events, err := w.task.Cancel(long)
				require.NoError(t, err)
				require.NoError(t, store.SaveTask(t.Context(), cancelled, events...))
			}
			clock := &tidyClock{now: now}
			svc := work.New(store, nil, nil, clock).WithTidier(worktreeTidier{git: w.git, lists: folderlist.New(t.TempDir())})
			ref := domain.KeptRef(w.task.ID())

			require.NoError(t, svc.Tidy(t.Context(), false))
			require.NoDirExists(t, prepared.Root)
			require.Equal(t, old, git(t, w.repo, "rev-parse", ref+"^"), "the tidy that kept the work did not prune it")

			clock.now = now.Add(domain.KeptFor + 24*time.Hour)
			require.NoError(t, svc.Tidy(t.Context(), false))
			kept := git(t, w.repo, "for-each-ref", "--format=%(refname)", domain.KeptRefPrefix)
			if onBoard {
				require.Empty(t, kept, "thirty days after the keep, the work of a finished task goes")
			} else {
				require.Equal(t, ref, kept, "work of a task this engine does not know is never dropped")
			}
		})
	}
}

func TestWorktreeTidier_ADoneTaskWhoseFolderWasDeletedKeepsNothing(t *testing.T) {
	w := newSourceWorld(t)
	prepared, err := w.source.Prepare(t.Context(), w.task, w.project, w.persona, domain.Goal{})
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(prepared.Root))

	err = worktreeTidier{git: w.git}.Retire(t.Context(), w.project.Home().Repository(), work.Retirement{Dir: prepared.Root, Keep: domain.KeptRef(w.task.ID()), Branch: w.task.Branch()})

	require.NoError(t, err)
	require.Empty(t, git(t, w.repo, "for-each-ref", "refs/scv/kept"))
}
