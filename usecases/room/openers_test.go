package room_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

var (
	rateLimit = domain.ContractInput{Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"one"}, Scope: []string{"internal/**"}}
	quota     = domain.ContractInput{Title: "Daily quota", Objective: "Count requests per day", Criteria: []string{"two"}, Scope: []string{"internal/quota/**"}}
)

func (r *rig) pair(blockedAttempts int) (blocked, named domain.Task) {
	r.t.Helper()
	fix := newTaskFixture(r.t)
	blocked = fix.activeAs(1, partyA, blockedAttempts, rateLimit, domain.KindCode, domain.RoleBuilder)
	named = fix.activeAs(2, partyB, 1, quota, domain.KindCode, domain.RoleBuilder)
	r.board.put(blocked)
	r.board.put(named)
	return blocked, named
}

type opened struct {
	Conversing bool
	Ending     string
}

func (r *rig) blockNamed(blocked, named domain.Task, reason string) (opened, error) {
	conversing, ending, _, err := r.svc.BlockNamed(r.t.Context(), blocked, named, reason)
	return opened{conversing, ending}, err
}

type conflictCase struct {
	Task, Other domain.Task
	Root        domain.RootID
	Tip         domain.GitHash
	Conflicts   []string
	Report      string
}

func (r *rig) mergeConflict(in conflictCase) error {
	return r.svc.MergeConflict(r.t.Context(), in.Task, in.Other, in.Root, in.Tip, in.Conflicts, in.Report)
}

func TestBlockNamed_OpensARoomBetweenTheTwoBuildersWithBothContractsAndTheReasonAndNeverWithItsOwnPersona(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	blocked, named := r.pair(1)

	got, err := r.blockNamed(blocked, named, "My limit is per minute and the quota counts per day, so they count the same request twice.")

	require.NoError(t, err)
	require.Equal(t, opened{Conversing: true}, got)
	opened := r.onlyRoomOf(blocked.ID())
	require.Equal(t, [2]domain.PersonaID{partyA, partyB}, opened.Parties())
	require.NotEqual(t, opened.Parties()[0], opened.Parties()[1])
	require.Equal(t, hostID, opened.Moderator().String())
	require.Equal(t, domain.RoomTrigger{Kind: domain.RoomTriggerWorkBlock, TaskID: blocked.ID(), OtherTaskID: named.ID(), GoalID: blocked.GoalID(), ProjectID: blocked.ProjectID(), Attempt: 1}, opened.Trigger())
	require.Equal(t, "Block on Rate limit, against Daily quota", opened.Topic().String())
	for _, want := range []string{"Rate limit", "429 over the limit", "Daily quota", "Count requests per day", "Scope: internal/quota/**", "they count the same request twice"} {
		require.Contains(t, opened.Facts().String(), want)
	}
	r.await(opened.ID().String(), "decided")
}

func TestBlockNamed_ARetryInTheSameAttemptThatNamesAnotherTaskGetsTheFirstRoomBackAndWritesNothing(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	blocked, named := r.pair(1)
	third := newTaskFixture(t).activeAs(3, "jared", 1, quota, domain.KindCode, domain.RoleBuilder)
	r.board.put(third)

	first, err := r.blockNamed(blocked, named, "It clashes with the quota.")
	require.NoError(t, err)
	again, err := r.blockNamed(blocked, third, "It clashes with the other quota.")

	require.NoError(t, err)
	require.Equal(t, first, again)
	opened := r.onlyRoomOf(blocked.ID())
	require.Equal(t, named.ID(), opened.Trigger().OtherTaskID, "the first firing keeps its room, a retried tool call is the idempotency case")
	require.Equal(t, 1, count(r.eventNames(opened.ID().String()), "room.opened"))
}

func TestBlockNamed_ASecondBlockOfTheTaskForTheSameReasonOpensEscalatedWithNoRun(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	blocked, named := r.pair(1)
	_, err := r.blockNamed(blocked, named, "First clash.")
	require.NoError(t, err)
	r.awaitRuns(1)
	second := newTaskFixture(t).activeAs(1, partyA, 2, rateLimit, domain.KindCode, domain.RoleBuilder)
	r.board.put(second)

	got, err := r.blockNamed(second, named, "Second clash.")

	require.NoError(t, err)
	require.False(t, got.Conversing)
	require.Contains(t, got.Ending, "A war room already met about this task for the same reason, and it came back.")
	rooms := r.roomsOf(blocked.ID())
	require.Len(t, rooms, 2)
	require.Equal(t, domain.RoomStateEscalated, rooms[1].State())
	require.False(t, rooms[1].Conversed())
	require.Len(t, r.runs.runs(), 1, "the escalated room costs no run")
}

func TestBlockNamed_ABlockOnTheLastAttemptOpensEscalatedBecauseNothingCouldActOnAnAgreement(t *testing.T) {
	r := newRig(t)
	blocked, named := r.pair(3)

	got, err := r.blockNamed(blocked, named, "Clash.")

	require.NoError(t, err)
	require.False(t, got.Conversing)
	require.Contains(t, got.Ending, "has used its 3 attempts")
	require.Empty(t, r.runs.runs())
}

func TestBlockNamed_CountsAgainstTheGoalsThreeRoomsWhateverTheKind(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	for n := 1; n <= room.MaxConversingRoomsPerGoal; n++ {
		task, receipts := r.stuck(n, 2)
		require.NoError(t, r.settle(task, receipts))
	}
	blocked, named := r.pair(1)
	blocked = newTaskFixture(t).activeAs(7, partyA, 1, rateLimit, domain.KindCode, domain.RoleBuilder)
	r.board.put(blocked)

	got, err := r.blockNamed(blocked, named, "Clash.")

	require.NoError(t, err)
	require.False(t, got.Conversing)
	require.Contains(t, got.Ending, "This goal already had 3 war rooms.")
}

func TestBlockNamed_OpensNothingWhenThereIsNobodyToArgue(t *testing.T) {
	fix := newTaskFixture(t)
	cases := map[string]func(blocked, named domain.Task) (domain.Task, domain.Task){
		"the same persona": func(blocked, named domain.Task) (domain.Task, domain.Task) {
			return blocked, fix.activeAs(2, partyA, 1, quota, domain.KindCode, domain.RoleBuilder)
		},
		"a persona that is not on the roster": func(blocked, named domain.Task) (domain.Task, domain.Task) {
			return blocked, fix.activeAs(2, "ghost", 1, quota, domain.KindCode, domain.RoleBuilder)
		},
		"a research task blocked": func(_, named domain.Task) (domain.Task, domain.Task) {
			return fix.activeAs(1, "laurie", 1, rateLimit, domain.KindResearch, domain.RoleResearcher), named
		},
		"a research task named": func(blocked, _ domain.Task) (domain.Task, domain.Task) {
			return blocked, fix.activeAs(2, "laurie", 1, quota, domain.KindResearch, domain.RoleResearcher)
		},
		"the same task": func(blocked, _ domain.Task) (domain.Task, domain.Task) { return blocked, blocked },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			blocked, named := r.pair(1)
			blocked, named = change(blocked, named)

			got, err := r.blockNamed(blocked, named, "Clash.")

			require.NoError(t, err)
			require.Equal(t, opened{}, got)
			require.Empty(t, r.roomsOf(blocked.ID()))
		})
	}
}

func TestBlockNamed_ATaskOutsideTheGoalOrOfAnotherGoalOpensNothing(t *testing.T) {
	r := newRig(t)
	blocked, _ := r.pair(1)
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(quota)
	require.NoError(t, err)
	standalone, _ := domain.CreateTask(taskUID(9), project, contract, start)

	got, err := r.blockNamed(blocked, standalone, "Clash.")

	require.NoError(t, err)
	require.Equal(t, opened{}, got)
	require.Empty(t, r.roomsOf(blocked.ID()))
}

func TestBlockNamed_ATaskThatWasCancelledMeanwhileGetsNoRoom(t *testing.T) {
	r := newRig(t)
	blocked, named := r.pair(1)
	gone, _ := cancelled(t, newTaskFixture(t).readyAfter(1, partyA, 1))
	r.board.put(gone)

	got, err := r.blockNamed(blocked, named, "Clash.")

	require.NoError(t, err)
	require.False(t, got.Conversing)
	require.Empty(t, r.roomsOf(blocked.ID()))
}

func TestBlockNamed_TheWorstCaseFactsStayInsideTheLimitAndKeepEverySectionsStart(t *testing.T) {
	for name, filler := range map[string]string{"quote marks": `"`, "backslashes": `\`, "letters": "abcdefghi", "tags": "\U000e0041"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.holdTurns()
			big := worstContract(filler)
			fix := newTaskFixture(t)
			blocked := fix.activeAs(1, partyA, 1, big("Mine"), domain.KindCode, domain.RoleBuilder)
			named := fix.activeAs(2, partyB, 1, big("Theirs"), domain.KindCode, domain.RoleBuilder)
			r.board.put(blocked)
			r.board.put(named)

			got, err := r.blockNamed(blocked, named, strings.Repeat(filler, 1000))

			require.NoError(t, err)
			require.True(t, got.Conversing)
			facts := r.onlyRoomOf(blocked.ID()).Facts().String()
			require.LessOrEqual(t, domain.QuotedRunes(facts), 2800)
			for _, start := range []string{"Party A's task, the blocked one. Title: Mine", "Party B's task, the one that was named. Title: Theirs", "Why the builder blocked:"} {
				require.Contains(t, facts, start)
			}
		})
	}
}

func worstContract(filler string) func(title string) domain.ContractInput {
	return func(title string) domain.ContractInput {
		line := domain.ClipRunes(strings.Repeat(filler, 600), 500)
		return domain.ContractInput{Title: domain.ClipRunes(title+strings.Repeat(filler, 60), 120), Objective: domain.ClipRunes(strings.Repeat(filler, 1000), 4000), Criteria: []string{line, line}, Scope: []string{"internal/**"}}
	}
}

func (r *rig) conflict(blockedAttempts int) conflictCase {
	r.t.Helper()
	fix := newTaskFixture(r.t)
	task := fix.submitted(fix.activeAs(1, partyA, blockedAttempts, rateLimit, domain.KindCode, domain.RoleBuilder), commitTwo)
	other := fix.activeAs(2, partyB, 1, quota, domain.KindCode, domain.RoleBuilder)
	r.board.put(task)
	r.board.put(other)
	tip, err := domain.ParseGitHash(commitTwo)
	require.NoError(r.t, err)
	return conflictCase{
		Task: task, Other: other, Tip: tip, Conflicts: []string{"internal/api/limit.go", "internal/api/limit_test.go"},
		Report: "CONFLICT (content): Merge conflict in internal/api/limit.go\nCONFLICT (content): Merge conflict in internal/api/limit_test.go",
	}
}

func TestMergeConflict_OpensARoomBetweenTheTwoBuildersWithTheTitlesTheFilesGitsReportAndTheTip(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	in := r.conflict(2)

	require.NoError(t, r.mergeConflict(in))

	opened := r.onlyRoomOf(in.Task.ID())
	require.Equal(t, [2]domain.PersonaID{partyA, partyB}, opened.Parties())
	require.Equal(t, domain.RoomTrigger{Kind: domain.RoomTriggerMergeConflict, TaskID: in.Task.ID(), OtherTaskID: in.Other.ID(), GoalID: in.Task.GoalID(), ProjectID: in.Task.ProjectID(), Attempt: 2}, opened.Trigger())
	require.Equal(t, "Merge conflict on Rate limit, against Daily quota", opened.Topic().String())
	for _, want := range []string{
		"Rate limit", "429 over the limit", "Daily quota", "Count requests per day",
		"Conflicting files:\n- internal/api/limit.go\n- internal/api/limit_test.go\n",
		"Merge conflict in internal/api/limit.go CONFLICT (content)", "Goal tip: " + commitTwo,
	} {
		require.Contains(t, opened.Facts().String(), want)
	}
	r.await(opened.ID().String(), "decided")
}

func TestMergeConflict_TheSameFiringTwiceIsOneRoomAndTheThirdConflictGoesBackToTheBuilderWithNoRoom(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	in := r.conflict(2)

	require.NoError(t, r.mergeConflict(in))
	require.NoError(t, r.mergeConflict(in))
	require.Len(t, r.roomsOf(in.Task.ID()), 1)

	later := r.conflict(3)
	r.board.put(later.Task)
	require.NoError(t, r.mergeConflict(later))

	require.Len(t, r.roomsOf(in.Task.ID()), 1, "a room that already met cannot talk it out again, so nothing waits for the owner")
}

func TestMergeConflict_ATaskOnItsLastAttemptStillGetsARoomThatTalks(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	in := r.conflict(3)

	require.NoError(t, r.mergeConflict(in))

	require.True(t, r.onlyRoomOf(in.Task.ID()).Conversed())
}

func TestMergeConflict_AnythingThatCannotBeArguedOpensNoRoomAndIsNoError(t *testing.T) {
	fix := newTaskFixture(t)
	cases := map[string]func(in conflictCase) conflictCase{
		"the same persona": func(in conflictCase) conflictCase {
			in.Other = fix.activeAs(2, partyA, 1, quota, domain.KindCode, domain.RoleBuilder)
			return in
		},
		"a persona that left the roster": func(in conflictCase) conflictCase {
			in.Other = fix.activeAs(2, "ghost", 1, quota, domain.KindCode, domain.RoleBuilder)
			return in
		},
		"no conflicting file": func(in conflictCase) conflictCase {
			in.Conflicts = nil
			return in
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			in := change(r.conflict(2))

			require.NoError(t, r.mergeConflict(in))

			require.Empty(t, r.roomsOf(in.Task.ID()))
		})
	}
}

func TestMergeConflict_TheWorstCaseFactsStayInsideTheLimitAndKeepEverySection(t *testing.T) {
	for name, filler := range map[string]string{"quote marks": `"`, "backslashes": `\`, "letters": "abcdefghi", "tags": "\U000e0041"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.holdTurns()
			in := r.conflict(2)
			fix := newTaskFixture(t)
			big := worstContract(filler)
			in.Task = fix.submitted(fix.activeAs(1, partyA, 2, big("Mine"), domain.KindCode, domain.RoleBuilder), commitTwo)
			in.Other = fix.activeAs(2, partyB, 1, big("Theirs"), domain.KindCode, domain.RoleBuilder)
			in.Conflicts = nil
			for i := range 50 {
				in.Conflicts = append(in.Conflicts, "internal/"+strings.Repeat(filler, 100)+"/file"+string(rune('a'+i%26))+".go")
			}
			in.Report = strings.Repeat("CONFLICT "+filler+"\n", 500)
			r.board.put(in.Task)
			r.board.put(in.Other)

			require.NoError(t, r.mergeConflict(in))

			facts := r.onlyRoomOf(in.Task.ID()).Facts().String()
			require.LessOrEqual(t, domain.QuotedRunes(facts), 2800)
			for _, section := range []string{"Party A's task, the one that cannot merge. Title: Mine", "Party B's task, merged earlier. Title: Theirs", "Conflicting files:", "What git said:", "Goal tip: " + commitTwo} {
				require.Contains(t, facts, section)
			}
		})
	}
}

func TestOtherFiles_ThePartyTurnsOfAConflictRoomGetTheConflictingFilesCopiedAndTheOthersGetNone(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	in := r.conflict(2)
	require.NoError(t, r.mergeConflict(in))
	opened := r.onlyRoomOf(in.Task.ID())

	r.await(opened.ID().String(), "decided")

	calls := r.files.copies()
	require.Len(t, calls, 4, "turns 1, 2, 4 and 5")
	for _, c := range calls {
		require.Equal(t, repositoryPath, c.Root)
		require.Equal(t, commitTwo, c.Commit.String())
		require.Equal(t, []string{"internal/api/limit.go", "internal/api/limit_test.go"}, c.Paths)
		require.Contains(t, c.Into, repositoryPath+"/.scv/worktrees/"+room.FolderPrefix+opened.ID().String())
	}
	for _, tr := range r.runs.runs() {
		turn := turnOf(tr.Req.Folder)
		party := turn == 1 || turn == 2 || turn == 4 || turn == 5
		require.Equal(t, party, strings.Contains(tr.Req.Prompt, "other/<path>:<line>"), "turn %d", turn)
	}
}

func TestOtherFiles_ARefToACopyIsCheckedAgainstTheCopiesAndAnyOtherUnderOtherIsRefused(t *testing.T) {
	r := newRig(t)
	refusals := map[string]error{}
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			for _, ref := range []string{"other/internal/api/other.go:1", "other/internal/api/limit.go:99", "other/../api.go:1", "other/internal/api/limit.go"} {
				_, refusals[ref] = c.sayRefs("propose", "The merge is wrong.", ref)
			}
			_, refusals["ok"] = c.sayRefs("propose", "The merge is wrong at the cited lines.", "other/internal/api/limit.go:7", "api.go:3")
			return
		}
		goodTurn(c)
	})
	in := r.conflict(2)
	require.NoError(t, r.mergeConflict(in))
	opened := r.onlyRoomOf(in.Task.ID())

	r.await(opened.ID().String(), "decided")

	for _, bad := range []string{"other/internal/api/other.go:1", "other/internal/api/limit.go:99", "other/../api.go:1", "other/internal/api/limit.go"} {
		require.ErrorIs(t, refusals[bad], domain.ErrInvalid, bad)
	}
	require.ErrorContains(t, refusals["other/internal/api/other.go:1"], "not one of the copies")
	require.NoError(t, refusals["ok"])
	require.Equal(t, []string{"other/internal/api/limit.go:7", "api.go:3"}, r.said(opened.ID().String())[0].Refs)
}

func TestOtherFiles_RefsUnderOtherAreCountedAtTheGoalTipAndTheRestAtTheTasksSubmittedCommit(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			_, _ = c.sayRefs("propose", "The merge is wrong at the cited lines.", "other/internal/api/limit.go:7", "api.go:3")
			return
		}
		goodTurn(c)
	})
	in := r.conflict(2)
	in.Tip, _ = domain.ParseGitHash(commitOne)
	require.NoError(t, r.mergeConflict(in))

	r.await(r.onlyRoomOf(in.Task.ID()).ID().String(), "decided")

	counted := r.files.countedAt()
	require.Contains(t, counted, repositoryPath+"@"+commitOne+":internal/api/limit.go", "a copy is read at the goal tip")
	require.Contains(t, counted, repositoryPath+"@"+commitTwo+":api.go", "the task's own file is read at its submitted commit")
	require.NotContains(t, counted, repositoryPath+"@"+commitTwo+":internal/api/limit.go")
}

func TestOtherFiles_ACopyThatFailsLeavesTheTurnWithItsOwnFilesAndNoOtherLineAndAnyOtherRefRefused(t *testing.T) {
	r := newRig(t)
	r.files.failCopies = context.DeadlineExceeded
	var refused error
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			_, refused = c.sayRefs("propose", "x.", "other/internal/api/limit.go:1")
		}
		goodTurn(c)
	})
	in := r.conflict(2)
	require.NoError(t, r.mergeConflict(in))

	r.await(r.onlyRoomOf(in.Task.ID()).ID().String(), "decided")

	require.ErrorIs(t, refused, domain.ErrInvalid)
	for _, tr := range r.runs.runs() {
		require.NotContains(t, tr.Req.Prompt, "other/<path>:<line>")
	}
}

func TestOtherFiles_APingPongOrABlockRoomCopiesNothing(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	_, ping := r.openStuckRoom(5)
	r.await(ping.ID().String(), "decided")
	blocked, named := r.pair(1)
	_, err := r.blockNamed(blocked, named, "Clash.")
	require.NoError(t, err)
	r.await(r.onlyRoomOf(blocked.ID()).ID().String(), "decided")

	require.Empty(t, r.files.copies())
}

func TestAHostThatIsAPartyOpensNoRoomForAnyOpenerAndIsNoError(t *testing.T) {
	fix := newTaskFixture(t)
	t.Run("review ping-pong", func(t *testing.T) {
		r := newRig(t)
		task := fix.verifying(1, hostID, 2, commitTwo)
		r.board.put(task)

		require.NoError(t, r.settle(task, []domain.Receipt{fix.changes(task, commitOne, "tests"), fix.changes(task, commitTwo, "tests")}))

		require.Empty(t, r.roomsOf(task.ID()))
	})
	t.Run("a block", func(t *testing.T) {
		r := newRig(t)
		blocked, named := r.pair(1)
		hosted := fix.activeAs(2, hostID, 1, quota, domain.KindCode, domain.RoleBuilder)
		r.board.put(hosted)

		for _, pair := range [][2]domain.Task{{blocked, hosted}, {hosted, named}} {
			got, err := r.blockNamed(pair[0], pair[1], "Clash.")
			require.NoError(t, err)
			require.Equal(t, opened{}, got)
		}
		require.Empty(t, r.roomsOf(blocked.ID()))
		require.Empty(t, r.roomsOf(hosted.ID()))
	})
	t.Run("a merge conflict", func(t *testing.T) {
		r := newRig(t)
		in := r.conflict(2)
		in.Other = fix.activeAs(2, hostID, 1, quota, domain.KindCode, domain.RoleBuilder)

		require.NoError(t, r.mergeConflict(in))

		require.Empty(t, r.roomsOf(in.Task.ID()))
	})
}

func TestBlockNamed_AReplayAnswersWhichTaskTheRoomIsAbout(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	blocked, named := r.pair(1)
	third := newTaskFixture(t).activeAs(3, partyB, 1, quota, domain.KindCode, domain.RoleBuilder)
	r.board.put(third)
	_, _, _, err := r.svc.BlockNamed(t.Context(), blocked, named, "First.")
	require.NoError(t, err)

	_, _, with, err := r.svc.BlockNamed(t.Context(), blocked, third, "Retry.")

	require.NoError(t, err)
	require.Equal(t, named.ID(), with)
}

func (f taskFixture) merged(task domain.Task) domain.Task {
	f.t.Helper()
	var receipts []domain.Receipt
	for _, g := range f.profile.Gates() {
		receipt, err := domain.NewReceipt(task.ID(), g.ID(), task.Submitted(), domain.VerdictPass, nil, start, start.Add(time.Second))
		require.NoError(f.t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := task.Settle(f.profile, receipts, start)
	require.NoError(f.t, err)
	done, _, err := verified.Merged(start)
	require.NoError(f.t, err)
	return done
}

func TestReconcile_ARoomWhoseTaskWasMergedMeanwhileIsClosedAndNeverTalksOn(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	in := r.conflict(2)
	require.NoError(t, r.mergeConflict(in))
	opened := r.onlyRoomOf(in.Task.ID())
	r.follow()
	r.board.put(newTaskFixture(t).merged(in.Task))
	r.log.add(domain.TaskMerged{TaskScope: domain.TaskScope{TaskID: in.Task.ID()}, At: start})

	r.awaitClosed(opened.ID(), "the task was merged")
}

func TestOpening_ATaskThatIsAlreadyMergedGetsNoRoom(t *testing.T) {
	r := newRig(t)
	in := r.conflict(2)
	r.board.put(newTaskFixture(t).merged(in.Task))

	require.NoError(t, r.mergeConflict(in))

	require.Empty(t, r.roomsOf(in.Task.ID()))
}

func TestOtherFiles_AWorktreeThatHasItsOwnOtherFolderSaysSoInThePacketAndLetsTheModelCiteItsOwnFiles(t *testing.T) {
	r := newRig(t)
	r.files.failCopies = room.ErrOtherFolderTaken
	r.files.lines["other/own.go"] = 4
	var cited error
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			_, cited = c.sayRefs("propose", "My own other folder has the helper.", "other/own.go:2")
		}
		goodTurn(c)
	})
	in := r.conflict(2)
	require.NoError(t, r.mergeConflict(in))

	r.await(r.onlyRoomOf(in.Task.ID()).ID().String(), "decided")

	require.NoError(t, cited)
	var arguing int
	for _, tr := range r.runs.runs() {
		if turn := turnOf(tr.Req.Folder); turn == 1 || turn == 2 || turn == 4 || turn == 5 {
			arguing++
			require.Contains(t, tr.Req.Prompt, "your files already have a folder named other")
			require.NotContains(t, tr.Req.Prompt, "other/<path>:<line>")
		}
	}
	require.Equal(t, 4, arguing)
}
