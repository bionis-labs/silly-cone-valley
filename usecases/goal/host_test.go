package goal_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestSubmit_PinsTheBaseCommitSavesTheGoalAsPlanningAndStartsTheHostRunOnTheHostPersona(t *testing.T) {
	r := newRig(t)
	r.proposes(validPlan())

	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	require.Equal(t, hash(7).String(), view.RootBase)
	require.Equal(t, "planning", view.State)
	require.Equal(t, hash(7).String(), r.goalState(t, view.ID).RootBase().String())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
	require.Equal(t, domain.PersonaID("erlich"), started[0].Persona)
	require.Contains(t, started[0].Prompt, goal.PromptMarker)
	require.Contains(t, started[0].Prompt, "Add a /version endpoint with a test")
	require.Contains(t, started[0].Prompt, "Demo")
	require.Equal(t, []domain.GitHash{hash(7)}, r.clones.asked, "the summary is of the pinned base commit")
	require.Equal(t, "/home/me/repo", started[0].Repository.String(), "the host plans in a copy of the project's own repository")
	require.Equal(t, hash(7), started[0].Base, "checked out at the pinned base commit")
	require.Contains(t, started[0].Prompt, "read files and run read-only commands when they help you plan, and change nothing")
}

func TestSubmit_AFolderRootHasNoBaseAndAProjectWhoseHomeIsAFolderIsPlannedInThatFolderInPlace(t *testing.T) {
	r := newRig(t)
	r.proposes(validPlan())
	notes, err := domain.ParseRepository("/home/me/notes")
	require.NoError(t, err)
	_, err = r.store.Store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.AddRoot(domain.NewFolderRoot("notes", notes), at)
	})
	require.NoError(t, err)
	mixed := r.submit(t)
	r.awaitGoal(t, mixed.ID, domain.GoalStateProposed)
	name, _ := domain.ParseName("Notes")
	folderProject, events := domain.AddProject(domain.ProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77"), name, domain.NewFolderRoot("notes", notes), at)
	require.NoError(t, r.store.Store.SaveProject(t.Context(), folderProject, events...))

	folderGoal, err := r.svc.Submit(t.Context(), folderProject.ID().String(), "Tidy the notes")
	require.NoError(t, err)
	r.awaitGoal(t, folderGoal.ID, domain.GoalStateProposed)

	require.Equal(t, []domain.RootCommit{{Root: "repo", Commit: hash(7)}}, r.goalState(t, mixed.ID).RootBases(), "a folder root has no base commit")
	require.Empty(t, r.goalState(t, folderGoal.ID).RootBases())
	r.runs.mu.Lock()
	started := slices.Clone(r.runs.started)
	r.runs.mu.Unlock()
	require.False(t, started[0].InPlace)
	require.Contains(t, started[0].Prompt, "- notes: /home/me/notes, a folder changed in place")
	require.True(t, started[1].InPlace, "the host reads the owner's folder itself")
	require.Equal(t, "/home/me/notes", started[1].Repository.String())
	require.Contains(t, started[1].Prompt, "You work in the owner's own folder, the home root of this project, as it is now")
	require.Contains(t, started[1].Prompt, "plan no research task")
}

func TestSubmit_RefusesWhatIsNotAProjectOrABriefAndSavesNothing(t *testing.T) {
	r := newRig(t)
	cases := map[string][2]string{
		"unknown project": {"11111111-1111-4111-8111-111111111111", "do it"},
		"bad project id":  {"nope", "do it"},
		"empty brief":     {projectUID, "   "},
	}
	for name, in := range cases {
		_, err := r.svc.Submit(t.Context(), in[0], in[1])
		require.Error(t, err, name)
	}
	board, err := r.store.Board(t.Context())
	require.NoError(t, err)
	require.Empty(t, board.Goals)
}

func TestHost_AnAcceptedPlanProposesTheGoalAndTheRunIsStoppedAndItsToolsClosed(t *testing.T) {
	r := newRig(t)
	r.proposes(validPlan())

	view := r.submit(t)
	g := r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	require.Len(t, g.Plan().Items(), 3)
	require.Equal(t, "three parts", g.Plan().Rationale())
	started, stopped, closed := r.runs.snapshot()
	require.Equal(t, []domain.RunID{started[0].RunID}, stopped)
	require.Equal(t, []domain.RunID{started[0].RunID}, closed)
	require.Empty(t, g.Tasks(), "proposing creates no task")
}

func TestHost_ARejectedPlanComesBackWithEveryProblemAndTheModelFixesItInTheSameRun(t *testing.T) {
	r := newRig(t)
	reasonCh := make(chan string, 2)
	r.runs.script = func(req goal.StartRun) {
		for _, plan := range []domain.PlanInput{cyclicPlan(), validPlan()} {
			if _, err := req.Agent.Propose(context.Background(), req.RunID, plan); err != nil {
				reasonCh <- err.Error()
			}
		}
		close(reasonCh)
	}

	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()
	reasons := slices.Collect(func(yield func(string) bool) {
		for reason := range reasonCh {
			if !yield(reason) {
				return
			}
		}
	})

	require.Len(t, reasons, 1)
	require.Contains(t, reasons[0], "the plan has")
	require.Contains(t, reasons[0], "dependency cycle")
	require.Contains(t, reasons[0], "2 tries left")
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1, "one run, not two")
}

func TestHost_AResearchTaskThatWaitsForCodeComesBackRejectedAndTheModelFixesItInTheSameRun(t *testing.T) {
	r := newRig(t)
	reasonCh := make(chan string, 2)
	r.runs.script = func(req goal.StartRun) {
		researched := validPlan()
		researched.Items[1].Kind = "research"
		researched.Items[1].Role = "researcher"
		researched.Items[1].DependsOn = []string{"a"}
		for _, plan := range []domain.PlanInput{researched, validPlan()} {
			if _, err := req.Agent.Propose(context.Background(), req.RunID, plan); err != nil {
				reasonCh <- err.Error()
			}
		}
		close(reasonCh)
	}

	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	reason := <-reasonCh
	require.Contains(t, reason, `item "b" depends_on: a research task waits only for other research tasks`)
	require.Contains(t, reason, "2 tries left")
}

func TestHost_ThreeRejectedTriesStopTheRunAndTheGoalRecordsWhyItFailed(t *testing.T) {
	r := newRig(t)
	lastCall := make(chan error, 1)
	r.runs.script = func(req goal.StartRun) {
		var last error
		for range 4 {
			_, last = req.Agent.Propose(context.Background(), req.RunID, cyclicPlan())
		}
		lastCall <- last
	}

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)
	r.svc.Wait()
	last := <-lastCall

	require.Equal(t, domain.GoalStatePlanning, g.State())
	require.True(t, strings.HasPrefix(g.Problem(), "the host could not produce a valid plan: the plan has"), g.Problem())
	require.Contains(t, g.Problem(), "dependency cycle")
	require.ErrorIs(t, last, domain.ErrConflict, "the fourth call is refused")
	require.Regexp(t, "no tries left|planning run is closed", last.Error(), "the fourth call is refused, either by the spent tries or by the run already being closed")
	_, stopped, _ := r.runs.snapshot()
	require.Len(t, stopped, 1)
}

func TestHost_ARunThatEndsItsTurnWithoutCallingTheToolFailsThePlan(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) { r.svc.TurnCompleted(req.RunID) }

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)
	r.svc.Wait()

	require.Equal(t, "the host ended its turn without proposing a plan", g.Problem())
	_, stopped, closed := r.runs.snapshot()
	require.Len(t, stopped, 1)
	require.Len(t, closed, 1)
}

func TestHost_ARunThatEndsWithoutAPlanFailsThePlan(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) { r.svc.RunEnded(req.RunID, domain.OutcomeStopped) }

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Equal(t, "the host ended its turn without proposing a plan", g.Problem())
}

func TestHost_AHostStoppedByACircuitBreakerFailsThePlanWithTheTripInTheReason(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) {
		r.svc.RunBreakerTripped(req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolFailure, Action: domain.BreakerStop, Detail: "10 tool calls failed or were refused in a row"})
		r.svc.RunEnded(req.RunID, domain.OutcomeStopped)
	}

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Equal(t, "the host run was stopped by a circuit breaker: Stopped: 10 tool calls failed or were refused in a row", g.Problem())
}

func TestHost_AHostProcessThatDiesFailsThePlanAtOnceAndSaysTheProcessStopped(t *testing.T) {
	for name, signal := range map[string]func(r *rig, req goal.StartRun){
		"a live process that exits":    func(r *rig, req goal.StartRun) { r.svc.RunInterrupted(req.RunID, domain.InterruptProcessExit) },
		"a process that never came up": func(r *rig, req goal.StartRun) { r.svc.RunEnded(req.RunID, domain.OutcomeStartFailed) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.runs.script = func(req goal.StartRun) { signal(r, req) }

			view := r.submit(t)
			g := r.awaitProblem(t, view.ID)

			require.Equal(t, "the host process stopped before it proposed a plan", g.Problem())
		})
	}
}

func TestHost_AHostProcessThatDiesAfterARefusedPlanKeepsTheRefusalInTheReason(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) {
		_, _ = req.Agent.Propose(context.Background(), req.RunID, cyclicPlan())
		r.svc.RunInterrupted(req.RunID, domain.InterruptProcessExit)
	}

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Contains(t, g.Problem(), "the host process stopped before it proposed a valid plan")
	require.Contains(t, g.Problem(), "cycle")
}

func TestHost_ARunThatEndsAfterARejectedTryReportsTheLastReason(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) {
		_, _ = req.Agent.Propose(context.Background(), req.RunID, cyclicPlan())
		r.svc.TurnCompleted(req.RunID)
	}

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Contains(t, g.Problem(), "the host could not produce a valid plan:")
	require.Contains(t, g.Problem(), "dependency cycle")
}

func TestHost_AHostThatTakesHoursIsNotCutOffAndItsPlanIsProposed(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(goal.StartRun) {}

	view := r.submit(t)
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 1 }, 5*time.Second, time.Millisecond, "the host run starts")
	r.clock.Advance(10 * time.Hour)
	time.Sleep(50 * time.Millisecond)

	require.Empty(t, r.goalState(t, view.ID).Problem(), "ten hours of planning is not a failure")
	started, stopped, _ := r.runs.snapshot()
	require.Empty(t, stopped)
	_, err := started[0].Agent.Propose(context.Background(), started[0].RunID, validPlan())
	require.NoError(t, err)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
}

func TestHost_CancellingAGoalWhileItsHostPlansStopsAndClosesTheRunAndNothingIsLeftWaiting(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(goal.StartRun) {}
	view := r.submit(t)
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 1 }, 5*time.Second, time.Millisecond, "the host run starts")

	_, err := r.svc.Cancel(t.Context(), view.ID)
	require.NoError(t, err)

	eventually.Until(t, func() bool { _, stopped, closed := r.runs.snapshot(); return len(stopped) == 1 && len(closed) == 1 }, 5*time.Second, time.Millisecond, "the host run is stopped and closed")
	require.Equal(t, domain.GoalStateCancelled, r.goalState(t, view.ID).State())
	require.Empty(t, r.goalState(t, view.ID).Problem())
}

func TestHost_WithoutAHostPersonaTheGoalSaysSoAndNothingStarts(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder))

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Equal(t, "no persona has the role host, so nobody can plan this goal", g.Problem())
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
}

func TestHost_ABusyHostIsWaitedForAndThePlanStartsWhenItIsFree(t *testing.T) {
	r := newRig(t)
	r.runs.busy["erlich"] = true
	r.proposes(validPlan())

	view := r.submit(t)
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the host asks for a slot")
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
	r.runs.mu.Lock()
	delete(r.runs.busy, "erlich")
	r.runs.mu.Unlock()
	r.svc.RunEnded("00000000-0000-4000-8000-0000000000ff", domain.OutcomeStopped)

	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	require.Greater(t, r.runs.canCalls, 1)
}

func TestHost_APausedLaneIsWaitedForAndAnOpenedLaneWakesTheWait(t *testing.T) {
	r := newRig(t)
	r.runs.blocked = errors.Join(run.ErrLanePaused, errors.New("a usage limit was reached"))
	r.proposes(validPlan())
	r.svc.WithSettings(goal.Settings{PollEvery: time.Hour})

	view := r.submit(t)
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the host asks for a slot")
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
	r.runs.mu.Lock()
	r.runs.blocked = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()

	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
}

func TestHost_AFullPoolIsWaitedForAsLongAsItTakesAndThePlanStartsWhenTheHostIsFree(t *testing.T) {
	r := newRig(t)
	r.runs.busy["erlich"] = true
	r.proposes(validPlan())

	view := r.submit(t)
	r.pumpFor(t, 30, 10*time.Minute)
	require.Empty(t, r.goalState(t, view.ID).Problem(), "five hours without a free host is not a failed plan")
	detail, err := r.svc.Detail(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, goal.PlanWaitPersona, detail.Goal.PlanWait)
	r.runs.mu.Lock()
	delete(r.runs.busy, "erlich")
	r.runs.mu.Unlock()
	r.svc.RunEnded("00000000-0000-4000-8000-0000000000ff", domain.OutcomeStopped)

	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
}

func TestHost_AGoalSubmittedDuringALongPausePlansWhenTheLaneOpens(t *testing.T) {
	r := newRig(t)
	r.runs.blocked = errors.Join(run.ErrLanePaused, errors.New("a usage limit was reached"))
	r.proposes(validPlan())

	view := r.submit(t)
	r.pumpFor(t, 30, 10*time.Minute)
	require.Empty(t, r.goalState(t, view.ID).Problem(), "a long pause is not a failed plan")
	require.Equal(t, domain.GoalStatePlanning, r.goalState(t, view.ID).State())
	r.runs.mu.Lock()
	r.runs.blocked = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()

	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
}

func TestHost_AStartThatFailsIsAPlainReasonOnTheGoal(t *testing.T) {
	r := newRig(t)
	r.runs.startErr = errors.New("the sandbox is not available")

	view := r.submit(t)
	g := r.awaitProblem(t, view.ID)

	require.Equal(t, "the host could not run: the sandbox is not available", g.Problem())
	_, _, closed := r.runs.snapshot()
	require.Len(t, closed, 1, "the tools of the failed start are closed")
}

func TestHost_ASecondAcceptedCallInTheSameRunIsRefused(t *testing.T) {
	r := newRig(t)
	second := make(chan error, 1)
	held := make(chan struct{})
	r.runs.stopping = held
	r.runs.script = func(req goal.StartRun) {
		defer close(held)
		if _, err := req.Agent.Propose(context.Background(), req.RunID, validPlan()); err != nil {
			panic(err)
		}
		_, err := req.Agent.Propose(context.Background(), req.RunID, validPlan())
		second <- err
	}

	view := r.submit(t)

	refused := <-second
	require.ErrorIs(t, refused, domain.ErrConflict)
	require.ErrorContains(t, refused, "there is no second one")
	g := r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	require.Len(t, g.Plan().Items(), 3)
}

func TestHost_ACallFromARunThatIsNotPlanningIsRefused(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Propose(t.Context(), "99999999-9999-4999-8999-999999999999", validPlan())

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestHost_APlanForAGoalThatIsNoLongerPlanningIsRefusedAndStoresNothing(t *testing.T) {
	r := newRig(t)
	begun := make(chan struct{})
	proceed := make(chan struct{})
	proposed := make(chan error, 1)
	r.runs.script = func(req goal.StartRun) {
		close(begun)
		<-proceed
		_, err := req.Agent.Propose(context.Background(), req.RunID, validPlan())
		proposed <- err
	}

	view := r.submit(t)
	<-begun
	goalID, _ := domain.ParseGoalID(view.ID)
	_, err := r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)
	close(proceed)

	require.ErrorIs(t, <-proposed, domain.ErrConflict)
	require.Equal(t, domain.GoalStateCancelled, r.goalState(t, view.ID).State())
}

func TestContext_ALiveHostRunIsReopenedAndAHostRunWhosePlanningIsOverIsRefusedWithItsOwnError(t *testing.T) {
	r := newRig(t)
	r.runs.reopened = run.TaskRun{Regular: true, MCPConfig: `{"mcpServers":{}}`}
	started := make(chan domain.RunID, 1)
	r.runs.script = func(req goal.StartRun) { started <- req.RunID }
	r.submit(t)
	live := <-started

	reopened, found, err := r.svc.Context(t.Context(), live)
	require.NoError(t, err)
	require.True(t, found)
	require.True(t, reopened.Regular)
	require.False(t, reopened.InPlace, "a repository home root is planned in a worktree")
	require.Equal(t, `{"mcpServers":{}}`, reopened.MCPConfig)

	old := domain.RunID("22222222-2222-4222-8222-222222222222")
	r.runs.hosts[old] = true
	_, found, err = r.svc.Context(t.Context(), old)
	require.ErrorIs(t, err, goal.ErrPlanningOver, "a planning run cannot be resumed once its planning ended, and says so")
	require.True(t, found, "the run is the host's, so no other service is asked")

	_, found, err = r.svc.Context(t.Context(), "33333333-3333-4333-8333-333333333333")
	require.NoError(t, err)
	require.False(t, found, "a run that is not a host run is left to the others")
}

func TestContext_AHostRunInAFolderHomeRootIsReopenedInThatFolderInPlace(t *testing.T) {
	r := newRig(t)
	notes, err := domain.ParseRepository("/home/me/notes")
	require.NoError(t, err)
	name, _ := domain.ParseName("Notes")
	folderProject, events := domain.AddProject(domain.ProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77"), name, domain.NewFolderRoot("notes", notes), at)
	require.NoError(t, r.store.Store.SaveProject(t.Context(), folderProject, events...))
	started := make(chan domain.RunID, 1)
	r.runs.script = func(req goal.StartRun) { started <- req.RunID }
	_, err = r.svc.Submit(t.Context(), folderProject.ID().String(), "Tidy the notes")
	require.NoError(t, err)

	reopened, found, err := r.svc.Context(t.Context(), <-started)

	require.NoError(t, err)
	require.True(t, found)
	require.True(t, reopened.InPlace, "resuming the live planning session in the owner's folder is not refused")
}

func TestDrain_StopsALiveHostRunAndLeavesTheGoalPlanningWithNoFailureRecorded(t *testing.T) {
	r := newRig(t)
	view := r.submit(t)
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 1 }, 5*time.Second, 5*time.Millisecond)

	r.svc.Drain()

	_, stopped, closed := r.runs.snapshot()
	require.Len(t, stopped, 1)
	require.Len(t, closed, 1)
	g := r.goalState(t, view.ID)
	require.Equal(t, domain.GoalStatePlanning, g.State())
	require.Empty(t, g.Problem())
}

func TestHost_AFailureThatCannotBeRecordedAtFirstIsRecordedByTheNextTryNotLeftAsAGoalThatPlansForever(t *testing.T) {
	r := newRig(t)
	r.runs.startErr = errors.New("the sandbox is not available")
	r.store.failGoalUpdates(2)

	view := r.submit(t)
	g := r.pumpUntilProblem(t, view.ID, 5*time.Millisecond)

	require.Contains(t, g.Problem(), "the sandbox is not available")
}

func TestHost_AGoalThatCouldNotBeReadWhenItsHostStartedIsStillMarkedFailedNotLeftPlanningWithNoHost(t *testing.T) {
	r := newRig(t)
	r.store.failGoalReads(1)

	view := r.submit(t)
	g := r.pumpUntilProblem(t, view.ID, 5*time.Millisecond)

	require.Contains(t, g.Problem(), "the host stopped without proposing a plan")
	require.Equal(t, domain.GoalStatePlanning, g.State())
	_, err := r.svc.Replan(t.Context(), view.ID)
	require.NoError(t, err, "the owner can retry it")
}

func TestHost_AShutdownRecordsNoFailureOnAGoalWhoseHostWasStillRunning(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(goal.StartRun) {}
	view := r.submit(t)
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 1 }, time.Second, 5*time.Millisecond)

	r.svc.Drain()

	require.Empty(t, r.goalState(t, view.ID).Problem())
}

func TestHost_APlanningGoalSaysWhyItHasNotStartedAndStopsSayingSoOnceTheHostRuns(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(r *rig)
		want    string
		free    func(r *rig)
	}{
		{"the host persona has another live run", func(r *rig) { r.runs.busy["erlich"] = true }, goal.PlanWaitPersona, func(r *rig) { r.runs.busy["erlich"] = false }},
		{"every slot is taken", func(r *rig) { r.runs.blocked = fmt.Errorf("%w: 4 runs are already live", run.ErrRunBusy) }, goal.PlanWaitSlots, func(r *rig) { r.runs.blocked = nil }},
		{"the lane is paused", func(r *rig) { r.runs.blocked = errors.Join(run.ErrLanePaused, errors.New("a usage limit was reached")) }, goal.PlanWaitPaused, func(r *rig) { r.runs.blocked = nil }},
		{"Claude Code cannot be used, which is also a paused lane to every waiting caller", func(r *rig) {
			r.runs.blocked = errors.Join(run.ErrRuntimeUnusable, run.ErrLanePaused, errors.New("Claude Code is not signed in"))
		}, goal.PlanWaitRuntime, func(r *rig) { r.runs.blocked = nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			c.arrange(r)
			r.proposes(validPlan())

			view := r.submit(t)
			eventually.Until(t, func() bool {
				detail, err := r.svc.Detail(t.Context(), view.ID)
				return err == nil && detail.Goal.PlanWait == c.want
			}, 5*time.Second, 5*time.Millisecond, "the goal never said why it was waiting")

			r.runs.mu.Lock()
			c.free(r)
			r.runs.mu.Unlock()
			r.svc.LaneOpened()
			r.awaitGoal(t, view.ID, domain.GoalStateProposed)

			got, err := r.svc.Get(t.Context(), view.ID)
			require.NoError(t, err)
			require.Empty(t, got.PlanWait)
		})
	}
}

func TestHost_ARunThatEndsForAnExpiredLoginKeepsTheGoalPlanningAndPlansItOnTheNextRun(t *testing.T) {
	r := newRig(t)
	var starts atomic.Int32
	r.runs.script = func(req goal.StartRun) {
		if starts.Add(1) == 1 {
			r.svc.RunEnded(req.RunID, domain.OutcomeAuthFailed)
			return
		}
		_, err := req.Agent.Propose(context.Background(), req.RunID, validPlan())
		require.NoError(t, err)
	}

	view := r.submit(t)

	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	require.GreaterOrEqual(t, starts.Load(), int32(2))
}

type pastRecords struct {
	past  []goal.PastDecision
	err   error
	mu    sync.Mutex
	asked []string
}

func (p *pastRecords) PastDecisions(_ context.Context, project domain.ProjectID, limit int) ([]goal.PastDecision, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, fmt.Sprintf("%s %d", project, limit))
	return p.past, p.err
}

type warnings struct {
	mu   sync.Mutex
	logs strings.Builder
}

func (w *warnings) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.logs.Write(p)
}

func (w *warnings) lines() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Count(w.logs.String(), "level=WARN")
}

func planWithDecisions(t *testing.T, records goal.Decisions) (prompt string, warned *warnings) {
	t.Helper()
	r := newRig(t)
	warned = &warnings{}
	r.svc.WithDecisions(records).WithSettings(goal.Settings{PollEvery: 5 * time.Millisecond, Logger: slog.New(slog.NewTextHandler(warned, nil))})
	prompts := make(chan string, 1)
	r.runs.script = func(req goal.StartRun) {
		prompts <- req.Prompt
		_, err := req.Agent.Propose(context.Background(), req.RunID, validPlan())
		require.NoError(t, err)
	}
	view := r.submit(t)
	prompt = <-prompts
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	return prompt, warned
}

func TestPlanListsTheProjectsLastDecisions(t *testing.T) {
	records := &pastRecords{past: pastDecisions(2, "Flat price")}

	prompt, warned := planWithDecisions(t, records)

	require.Contains(t, prompt, decidedHeading+"- 2026-12-20, Flat price (decisions/d00)\n")
	require.Equal(t, []string{projectUID + " 10"}, records.asked)
	require.Zero(t, warned.lines())
}

func TestPlanWithoutDecisions(t *testing.T) {
	prompt, warned := planWithDecisions(t, &pastRecords{past: pastDecisions(2, "Flat price"), err: errors.New("vault unread")})

	require.NotContains(t, prompt, "Decided before")
	require.Equal(t, 1, warned.lines())
}

type stuckRecords struct{}

func (stuckRecords) PastDecisions(ctx context.Context, _ domain.ProjectID, _ int) ([]goal.PastDecision, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPlanDoesNotWaitForDecisionsThatNeverCome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()

		prompt, warned := planWithDecisions(t, stuckRecords{})

		require.NotContains(t, prompt, "Decided before")
		require.Equal(t, 1, warned.lines())
		require.Less(t, time.Since(started), 10*time.Second)
		require.GreaterOrEqual(t, time.Since(started), 5*time.Second)
	})
}
