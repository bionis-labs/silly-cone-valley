package work_test

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func pullRequestOf(goal domain.GoalID, root domain.RootID) string {
	return "https://github.com/o/" + string(root) + "/pull/" + goal.String()[:4]
}

func (r *rig) shippedGoal(t *testing.T, uid string, roots ...domain.RootID) domain.Goal {
	t.Helper()
	id, err := domain.ParseGoalID(uid)
	require.NoError(t, err)
	brief, _ := domain.ParseBrief("Add a thing " + uid[:1])
	base, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(id, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: base}}, at)
	r.saveRunningGoal(t, goal, events)
	landings := make([]domain.RootLanding, 0, len(roots))
	for _, root := range roots {
		landing, err := domain.ParseLanding(goal.Branch(), true, pullRequestOf(id, root), "")
		require.NoError(t, err)
		landings = append(landings, domain.RootLanding{Root: root, Landing: landing})
	}
	_, err = r.store.UpdateGoal(t.Context(), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		ready, finished, err := g.Finish([]domain.GoalTaskOutcome{{State: domain.TaskStateDone, Kind: domain.KindCode}}, at)
		if err != nil {
			return g, nil, err
		}
		shipped, more, err := ready.Ship(landings, at)
		return shipped, append(finished, more...), err
	})
	require.NoError(t, err)
	return goal
}

func pullRequest(t *testing.T, state, head string) domain.PullRequest {
	t.Helper()
	pr, err := domain.ParsePullRequest(state, head)
	require.NoError(t, err)
	return pr
}

func hash(t *testing.T, s string) domain.GitHash {
	t.Helper()
	h, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return h
}

func TestTidy_AGoalBranchGoesOnlyWhenItsPullRequestIsMergedAtItsTipAndOnlyOnce(t *testing.T) {
	r := newRig(t)
	var logs bytes.Buffer
	r.svc.WithSettings(work.Settings{Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	fake := r.tidying(t)
	home := r.project.Home().ID()
	merged := r.shippedGoal(t, "1c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home)
	open := r.shippedGoal(t, "2c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home)
	closed := r.shippedGoal(t, "3c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home)
	unreadable := r.shippedGoal(t, "4c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home)
	moved := r.shippedGoal(t, "5c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home)
	fake.branches = []domain.Branch{merged.Branch(), open.Branch(), closed.Branch(), unreadable.Branch(), moved.Branch()}
	fake.tips = map[domain.Branch]domain.GitHash{merged.Branch(): hash(t, commitA), open.Branch(): hash(t, commitA), closed.Branch(): hash(t, commitA), unreadable.Branch(): hash(t, commitA), moved.Branch(): hash(t, commitB)}
	fake.answers = map[string]answer{
		pullRequestOf(merged.ID(), home):     {pr: pullRequest(t, "MERGED", commitA)},
		pullRequestOf(open.ID(), home):       {pr: pullRequest(t, "OPEN", commitA)},
		pullRequestOf(closed.ID(), home):     {pr: pullRequest(t, "CLOSED", commitA)},
		pullRequestOf(unreadable.ID(), home): {err: errors.New("githost: gh is not installed")},
		pullRequestOf(moved.ID(), home):      {pr: pullRequest(t, "MERGED", commitA)},
	}

	require.NoError(t, r.svc.Tidy(t.Context(), true))
	r.svc.Wait()

	require.Equal(t, []domain.Branch{merged.Branch()}, fake.goals)
	require.ElementsMatch(t, []domain.Branch{open.Branch(), closed.Branch(), unreadable.Branch(), moved.Branch()}, fake.branches)
	require.Len(t, fake.asked, 5)
	require.NotContains(t, logs.String(), "level=WARN")
	require.NotContains(t, logs.String(), "level=ERROR")
	require.Contains(t, logs.String(), "could not be read")

	fake.asked = nil
	require.NoError(t, r.svc.Tidy(t.Context(), false))
	r.svc.Wait()

	require.Equal(t, []domain.Branch{merged.Branch()}, fake.goals, "a second pass deletes nothing more")
	require.NotContains(t, fake.asked, pullRequestOf(merged.ID(), home), "a branch that is gone is not asked about again")
	require.Len(t, fake.asked, 4)
}

func TestTidy_AFolderRootAGoalNotShippedAndAGoalWithNoPullRequestAreNeverAskedAbout(t *testing.T) {
	r := newRig(t)
	r.withNotesFolder(t, domain.FolderChanges{})
	fake := r.tidying(t)
	home := r.project.Home().ID()
	both := r.shippedGoal(t, "1c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", home, "notes")
	running, _ := domain.ParseGoalID("2c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	goal, events := domain.SubmitGoal(running, r.project.ID(), brief, []domain.RootCommit{{Root: home, Commit: hash(t, commitB)}}, at)
	r.saveRunningGoal(t, goal, events)
	fake.branches = []domain.Branch{both.Branch(), goal.Branch()}
	fake.answers = map[string]answer{pullRequestOf(both.ID(), home): {pr: pullRequest(t, "OPEN", commitA)}}

	require.NoError(t, r.svc.Tidy(t.Context(), false))
	r.svc.Wait()

	require.Equal(t, []string{pullRequestOf(both.ID(), home)}, fake.asked)
	require.Empty(t, fake.goals)
}
