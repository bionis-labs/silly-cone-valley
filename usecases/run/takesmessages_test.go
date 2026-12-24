package run_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestLiveOf_ATaskRunAndAChatTakeTheOwnersMessagesAndAReviewDoesNot(t *testing.T) {
	r := newRig(t)
	taskID, builder := r.builderRun(t, "dinesh", taskWorktree)
	r.goLive(t, "erlich")
	r.addPersona(t, "gilfoyle", domain.RoleReviewer)
	_, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "gilfoyle", Workspace: "/repo/.scv/worktrees/review-1", Prompt: "review it", Task: run.TaskRun{Regular: true}})
	require.NoError(t, err)

	task, _, err := r.svc.LiveOf(t.Context(), "dinesh")
	require.NoError(t, err)
	chat, _, err := r.svc.LiveOf(t.Context(), "erlich")
	require.NoError(t, err)
	review, _, err := r.svc.LiveOf(t.Context(), "gilfoyle")
	require.NoError(t, err)

	require.True(t, task.TakesMessages)
	require.False(t, task.Chat)
	require.True(t, chat.TakesMessages)
	require.False(t, review.TakesMessages)
	require.NoError(t, r.svc.Send(t.Context(), taskID, "use the v2 endpoint"))
	require.Equal(t, []string{"build it", "use the v2 endpoint"}, builder.sentTexts())
}

func TestLiveOf_ATaskRunThatIsStillStartingDoesNotTakeMessagesYet(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "dinesh", domain.RoleBuilder)
	_, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "dinesh", Workspace: taskWorktree, Prompt: "build it", Task: run.TaskRun{Regular: true, ForTask: true}})
	require.NoError(t, err)

	starting, held, err := r.svc.LiveOf(t.Context(), "dinesh")

	require.NoError(t, err)
	require.True(t, held)
	require.Equal(t, string(domain.RunStateStarting), starting.State)
	require.False(t, starting.TakesMessages)
}

func TestStart_ARunIsNeverSeenLiveAndIdleBeforeItsFirstTurnHasRun(t *testing.T) {
	r := newRig(t)
	repo := &watchedRepository{Repository: r.store}
	r.svc = run.New(repo, r.rt, r.ws, r.env).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me", StopGrace: 2 * time.Second, StartGap: time.Nanosecond})

	r.goLive(t, "erlich")

	require.False(t, repo.sawIdle.Load())
}

type watchedRepository struct {
	run.Repository
	sawIdle atomic.Bool
}

func (r *watchedRepository) SaveRun(ctx context.Context, saved domain.Run, events ...domain.Event) error {
	if saved.State() == domain.RunStateLive && !saved.TurnRunning() {
		r.sawIdle.Store(true)
	}
	return r.Repository.SaveRun(ctx, saved, events...)
}
