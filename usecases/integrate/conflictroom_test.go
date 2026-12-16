package integrate_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const forkPoint = 1800

type mergedAsk struct {
	Root     string
	From, To domain.GitHash
	Paths    []string
}

func (g *fakeGit) MergedTasks(_ context.Context, root string, from, to domain.GitHash, paths []string) ([]integrate.MergedTask, error) {
	g.mu.Lock()
	g.mergedAsk = append(g.mergedAsk, mergedAsk{root, from, to, append([]string(nil), paths...)})
	by := g.mergedBy
	g.mu.Unlock()
	if by == nil {
		return nil, nil
	}
	return by(root, from, to, paths)
}

func (g *fakeGit) asked() []mergedAsk {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]mergedAsk(nil), g.mergedAsk...)
}

type roomCall struct {
	Task, Other domain.Task
	Tip         domain.GitHash
	Conflicts   []string
	Report      string
	StateAtCall domain.TaskState
	Failures    int
}

type fakeRooms struct {
	mu    sync.Mutex
	r     *rig
	calls []roomCall
	err   error
}

func (f *fakeRooms) MergeConflict(ctx context.Context, t, other domain.Task, _ domain.RootID, tip domain.GitHash, conflicts []string, report string) error {
	stored, err := f.r.store.GetTask(ctx, t.ID())
	if err != nil {
		return err
	}
	history, err := task.WholeHistory(ctx, f.r.store, t.ID())
	if err != nil {
		return err
	}
	failures := 0
	for _, e := range history {
		if _, ok := e.(domain.TaskMergeFailed); ok {
			failures++
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, roomCall{Task: t, Other: other, Tip: tip, Conflicts: conflicts, Report: report, StateAtCall: stored.State(), Failures: failures})
	return f.err
}

func (f *fakeRooms) asked() []roomCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]roomCall(nil), f.calls...)
}

type conflictRig struct {
	*rig
	rooms *fakeRooms
	goal  domain.Goal
}

func newConflictRig(t *testing.T, tasks ...int) *conflictRig {
	t.Helper()
	r := newRig(t)
	rooms := &fakeRooms{r: r}
	r.svc.WithRooms(rooms)
	goal := r.runningGoal(t, goalUID, tasks...)
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"src/a.go", "src/b.go"}, Report: "CONFLICT (content): Merge conflict in src/a.go\nCONFLICT (content): Merge conflict in src/b.go", ForkPoint: hash(forkPoint)}, nil
	}
	return &conflictRig{rig: r, rooms: rooms, goal: goal}
}

func (c *conflictRig) builtBy(t *testing.T, n int, persona domain.PersonaID) domain.Task {
	t.Helper()
	verified := withPersona(t, c.rig, n, persona)
	require.NoError(t, c.store.SaveTask(t.Context(), verified))
	return verified
}

func withPersona(t *testing.T, r *rig, n int, persona domain.PersonaID) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goalID(goalUID), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	started, _, err := created.Start(persona, runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}}), at)
	require.NoError(t, err)
	submitted, _, err := started.Submit(runUID, subject(100+n, 600+n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, _ := r.settle(t, submitted)
	return verified
}

func (c *conflictRig) resubmit(t *testing.T, n int) {
	t.Helper()
	current := c.task(t, n)
	started, _, err := current.Start(current.Persona(), runUID, current.Pin(), at)
	require.NoError(t, err)
	submitted, _, err := started.Submit(runUID, subject(200+n+started.Attempts(), 700+n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, _ := c.settle(t, submitted)
	_, err = c.store.UpdateTask(t.Context(), current.ID(), func(domain.Task) (domain.Task, []domain.Event, error) {
		return verified, nil, nil
	})
	require.NoError(t, err)
}

func (c *conflictRig) failures(t *testing.T, n int) []domain.TaskMergeFailed {
	t.Helper()
	history, err := task.WholeHistory(t.Context(), c.store, taskID(n))
	require.NoError(t, err)
	var out []domain.TaskMergeFailed
	for _, e := range history {
		if failed, ok := e.(domain.TaskMergeFailed); ok {
			out = append(out, failed)
		}
	}
	return out
}

func TestIntegrate_TheFirstConflictCarriesItsFilesAndAsksNoRoomAndNoMergedTasks(t *testing.T) {
	c := newConflictRig(t, 1, 2)
	c.verifiedTask(t, c.goal, 1)

	got, err := c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Equal(t, []string{"src/a.go", "src/b.go"}, c.failures(t, 1)[0].Conflicts)
	require.Empty(t, c.rooms.asked(), "the first conflict keeps today's path: the builder runs git merge as the report says")
	require.Empty(t, c.git.asked())
}

func TestIntegrate_EveryOtherReasonForASendBackCarriesNoConflictsSoItNeverCountsAsOne(t *testing.T) {
	reasons := map[string]func(c *conflictRig){
		"the branch moved": func(c *conflictRig) { c.git.moved[taskID(1)] = true },
		"the fork moved":   func(c *conflictRig) { c.git.forkMoved[taskID(1)] = true },
		"unrelated histories": func(c *conflictRig) {
			c.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
				return integrate.MergeResult{}, fmt.Errorf("%w: x", integrate.ErrUnrelatedHistory)
			}
		},
	}
	for name, arrange := range reasons {
		t.Run(name, func(t *testing.T) {
			c := newConflictRig(t, 1, 2)
			c.verifiedTask(t, c.goal, 1)
			c.git.merge = func(_ domain.GoalID, _ domain.TaskID, _ domain.Subject) (integrate.MergeResult, error) {
				return integrate.MergeResult{Merged: subject(5000, 5000)}, nil
			}
			arrange(c)

			_, err := c.svc.Integrate(t.Context(), taskID(1))

			require.NoError(t, err)
			require.Empty(t, c.failures(t, 1)[0].Conflicts)
			require.Empty(t, c.rooms.asked())
		})
	}
}

func TestIntegrate_TheSecondConflictInARowAsksForARoomBeforeTheTaskIsSentBackWithTheTaskThatMergedTheMostConflictingPaths(t *testing.T) {
	c := newConflictRig(t, 1, 2, 3)
	c.builtBy(t, 1, "dinesh")
	c.builtBy(t, 2, "gilfoyle")
	c.builtBy(t, 3, "jared")
	_, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
		return []integrate.MergedTask{{ID: taskID(3), Paths: []string{"src/a.go"}}, {ID: taskID(2), Paths: []string{"src/a.go", "src/b.go"}}}, nil
	}

	got, err := c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	asks := c.git.asked()
	require.Len(t, asks, 1)
	require.Equal(t, goalsDir+goalUID, asks[0].Root)
	require.Equal(t, hash(forkPoint), asks[0].From, "from the commit the stuck task and the goal tip meet at, so a task the stuck task holds is never blamed")
	require.Equal(t, hash(rootCommit), asks[0].To, "to the goal tip the merge failed on")
	require.Equal(t, []string{"src/a.go", "src/b.go"}, asks[0].Paths)
	calls := c.rooms.asked()
	require.Len(t, calls, 1)
	require.Equal(t, taskID(2), calls[0].Other.ID(), "the task whose merge touched the most conflicting paths")
	require.Equal(t, taskID(1), calls[0].Task.ID())
	require.Equal(t, domain.TaskStateVerified, calls[0].StateAtCall, "the room is written first, the task second")
	require.Equal(t, 1, calls[0].Failures, "the second failure was not written yet")
	require.Equal(t, hash(rootCommit), calls[0].Tip)
	require.Equal(t, []string{"src/a.go", "src/b.go"}, calls[0].Conflicts)
	require.Contains(t, calls[0].Report, "CONFLICT (content): Merge conflict in src/a.go")
	require.NotContains(t, calls[0].Report, "What to do", "the room gets git's report, not the builder's instructions")
	require.Len(t, c.failures(t, 1), 2)
}

func TestIntegrate_OnATieOfConflictingPathsTheNewestMergeIsTheOtherParty(t *testing.T) {
	c := newConflictRig(t, 1, 2, 3)
	c.builtBy(t, 1, "dinesh")
	c.builtBy(t, 2, "gilfoyle")
	c.builtBy(t, 3, "jared")
	_, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
		return []integrate.MergedTask{{ID: taskID(3), Paths: []string{"src/a.go"}}, {ID: taskID(2), Paths: []string{"src/b.go"}}}, nil
	}

	_, err = c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, taskID(3), c.rooms.asked()[0].Other.ID())
}

func TestIntegrate_ASecondConflictThatNoMergeExplainsOrThatTheSamePersonaMadeOpensNoRoomAndSendsTheTaskBackAsToday(t *testing.T) {
	cases := map[string]func(c *conflictRig){
		"no merge touched the paths": func(c *conflictRig) {
			c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
				return nil, nil
			}
		},
		"the merge was of the task itself": func(c *conflictRig) {
			c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
				return []integrate.MergedTask{{ID: taskID(1), Paths: []string{"src/a.go"}}}, nil
			}
		},
		"the task of that merge is gone": func(c *conflictRig) {
			c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
				return []integrate.MergedTask{{ID: taskID(9), Paths: []string{"src/a.go"}}}, nil
			}
		},
		"the same persona built it": func(c *conflictRig) {
			c.builtBy(t, 2, "dinesh")
			c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
				return []integrate.MergedTask{{ID: taskID(2), Paths: []string{"src/a.go"}}}, nil
			}
		},
		"git could not tell": func(c *conflictRig) {
			c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
				return nil, errors.New("git log failed")
			}
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			c := newConflictRig(t, 1, 2)
			c.builtBy(t, 1, "dinesh")
			_, err := c.svc.Integrate(t.Context(), taskID(1))
			require.NoError(t, err)
			c.resubmit(t, 1)
			arrange(c)

			got, err := c.svc.Integrate(t.Context(), taskID(1))

			require.NoError(t, err)
			require.Equal(t, domain.TaskStateChangesRequested, got.State())
			require.Empty(t, c.rooms.asked())
			require.Len(t, c.failures(t, 1), 2)
		})
	}
}

func TestIntegrate_ASendBackForAnotherReasonBetweenTwoConflictsBreaksTheStreak(t *testing.T) {
	c := newConflictRig(t, 1, 2)
	c.builtBy(t, 1, "dinesh")
	_, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.moved[taskID(1)] = true
	_, err = c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.moved[taskID(1)] = false
	c.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"src/a.go"}, Report: "CONFLICT", ForkPoint: hash(forkPoint)}, nil
	}
	c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
		return []integrate.MergedTask{{ID: taskID(2), Paths: []string{"src/a.go"}}}, nil
	}

	_, err = c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Empty(t, c.rooms.asked(), "conflict, moved branch, conflict: the moved branch broke the streak")
	require.Empty(t, c.git.asked())
}

func TestIntegrate_ARoomThatCannotBeWrittenStallsTheMergeAndWritesNoSendBackSoTheReplayAsksAgain(t *testing.T) {
	c := newConflictRig(t, 1, 2)
	c.builtBy(t, 1, "dinesh")
	c.builtBy(t, 2, "gilfoyle")
	_, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
		return []integrate.MergedTask{{ID: taskID(2), Paths: []string{"src/a.go"}}}, nil
	}
	c.rooms.err = errors.New("the store is down")

	_, err = c.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "the store is down")
	require.Equal(t, domain.TaskStateVerified, c.task(t, 1).State())
	require.Equal(t, "integrate", c.task(t, 1).Stalled())
	require.Len(t, c.failures(t, 1), 1, "the second failure is not written, the first stays")

	c.rooms.err = nil
	got, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Len(t, c.failures(t, 1), 2)
	require.Len(t, c.rooms.asked(), 2, "the replay asks again and the room service finds the same room by its id")
}

func TestIntegrate_ConflictingPathsAreBoundedToWhatATaskCanStore(t *testing.T) {
	c := newConflictRig(t, 1)
	c.verifiedTask(t, c.goal, 1)
	var paths []string
	for i := range 200 {
		paths = append(paths, fmt.Sprintf("src/%03d.go", i))
	}
	paths = append(paths, strings.Repeat("p", 501), "")
	c.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: paths, Report: "CONFLICT"}, nil
	}

	_, err := c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	recorded := c.failures(t, 1)[0].Conflicts
	require.Len(t, recorded, 50)
	require.Equal(t, "src/000.go", recorded[0])
}

func TestIntegrate_AServiceWithNoRoomsSendsASecondConflictBackAsToday(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"a.go"}, Report: "CONFLICT"}, nil
	}

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
}

func TestIntegrate_ASecondConflictWhoseMergeReportedNoForkPointAsksNoRoom(t *testing.T) {
	c := newConflictRig(t, 1, 2)
	c.builtBy(t, 1, "dinesh")
	c.builtBy(t, 2, "gilfoyle")
	_, err := c.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	c.resubmit(t, 1)
	c.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"src/a.go"}, Report: "CONFLICT"}, nil
	}
	c.git.mergedBy = func(string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
		return []integrate.MergedTask{{ID: taskID(2), Paths: []string{"src/a.go"}}}, nil
	}

	_, err = c.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Empty(t, c.git.asked())
	require.Empty(t, c.rooms.asked())
}
