package e2e_test

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	limitBase        = "package limit\n\nfunc Allowed(requests, max int) bool {\n\treturn requests < max\n}\n"
	withRemaining    = limitBase + "\nfunc Remaining(requests, max int) int {\n\treturn max - requests\n}\n"
	withReport       = "package limit\n\nimport \"strconv\"\n\nfunc Allowed(requests, max int) bool {\n\treturn requests < max\n}\n\nfunc Report(requests, max int) string {\n\treturn strconv.Itoa(Remaining(requests, max)) + \" left\"\n}\n"
	withClamp        = limitBase + "\nfunc Clamp(requests, max int) int {\n\treturn min(requests, max)\n}\n"
	withClampAndFull = withClamp + "\nfunc Full(requests, max int) bool {\n\treturn requests >= max\n}\n"
)

var (
	remainingContract = domain.ContractInput{
		Title:     "Remaining counts the requests left",
		Objective: "In limit.go add Remaining(requests, max int) int, the number of requests still allowed: max minus requests.",
		Criteria:  []string{"Remaining(3, 10) is 7 and Remaining(10, 10) is 0"},
	}
	reportContract = domain.ContractInput{
		Title:     "Report says how many requests are left",
		Objective: "In limit.go add Report(requests, max int) string that returns the count from Remaining(requests, max) followed by \" left\", for example \"7 left\". The text must never show a negative number: 12 requests of 10 reads \"0 left\".",
		Criteria:  []string{"Report(3, 10) is \"7 left\" and Report(12, 10) is \"0 left\""},
	}
	clampContract = domain.ContractInput{
		Title:     "Clamp caps a request count at the limit",
		Objective: "In limit.go add Clamp(requests, max int) int that returns requests, or max when requests is above max.",
		Criteria:  []string{"Clamp(3, 10) is 3 and Clamp(12, 10) is 10"},
	}
)

const (
	carlaID  domain.PersonaID = "carla"
	dineshID domain.PersonaID = "dinesh"
)

type buildersOfOneFile struct {
	w          *realRooms
	repository domain.Repository
	base       domain.GitHash
	profile    domain.GateProfile
	goal       domain.Goal
	alpha      domain.TaskID
	gamma      domain.TaskID
	clones     map[domain.TaskID]string
}

func (w *realRooms) seedBuildersOfOneFile(alphaContract, gammaContract domain.ContractInput) *buildersOfOneFile {
	t := w.t
	ctx := t.Context()
	writeFile(t, w.source, "limit.go", limitBase)
	shell(t, w.source, "git", "add", ".")
	shell(t, w.source, "git", "commit", "--quiet", "-m", "The limiter with Allowed, build check only")

	project, err := w.b.Task.AddProject(ctx, task.AddProjectInput{Name: "Limit", Repository: w.source, BaseBranch: "main"})
	require.NoError(t, err)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := w.b.Git.BaseCommit(ctx, repository, branch)
	require.NoError(t, err)

	goalID, err := domain.ParseGoalID(uuid.New().String())
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add two small helpers to the rate limiter in limit.go.")
	require.NoError(t, err)
	submitted, events := domain.SubmitGoal(goalID, domain.ProjectID(project.ID), brief, []domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: rootBase}}, time.Now())
	require.NoError(t, w.store.SaveGoal(ctx, submitted, events...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "Two small tasks that both add a function to limit.go.", Items: []domain.PlanItemInput{
		{Key: "alpha", Kind: "code", Role: "builder", Size: "S", Contract: alphaContract, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		{Key: "gamma", Kind: "code", Role: "builder", Size: "S", Contract: gammaContract, Review: domain.ReviewChoiceInput{Level: "none", Reason: "The war room is under test, not the real reviewer."}},
	}})
	require.NoError(t, err)
	_, err = w.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Propose(plan, time.Now()) })
	require.NoError(t, err)
	_, err = w.b.Goal.Approve(ctx, goalID.String())
	require.NoError(t, err)
	goal, err := w.store.GetGoal(ctx, goalID)
	require.NoError(t, err)

	profile := domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
	_, err = w.b.Git.OpenGoalBranch(ctx, goal.Branch(), repository, rootBase)
	require.NoError(t, err)
	pair := &buildersOfOneFile{w: w, repository: repository, base: rootBase, profile: profile, goal: goal, clones: map[domain.TaskID]string{}}
	for _, planned := range goal.PlannedTasks() {
		pair.clones[planned.ID] = openWorktree(t, w.b.Git, repository, planned.ID, rootBase).Root
		switch planned.Key.String() {
		case "alpha":
			pair.alpha = planned.ID
		case "gamma":
			pair.gamma = planned.ID
		}
	}
	require.NotEmpty(t, pair.alpha)
	require.NotEmpty(t, pair.gamma)
	return pair
}

func (p *buildersOfOneFile) begin(id domain.TaskID, persona domain.PersonaID, source, message string) domain.RunID {
	t := p.w.t
	ctx := t.Context()
	writeFile(t, p.clones[id], "limit.go", source)
	shell(t, p.clones[id], "git", "add", "-A")
	shell(t, p.clones[id], "git", "commit", "--quiet", "-m", message)
	runID := domain.RunID(uuid.New().String())
	_, err := p.w.store.UpdateTask(ctx, id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		pin := current.Pin()
		if pin.IsZero() {
			pin = domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(p.repository), Commit: p.base}})
		}
		return current.Start(persona, runID, pin, time.Now())
	})
	require.NoError(t, err)
	return runID
}

func (p *buildersOfOneFile) verify(id domain.TaskID, persona domain.PersonaID, source, message string) {
	t := p.w.t
	ctx := t.Context()
	runID := p.begin(id, persona, source, message)
	head, err := p.w.b.Git.Head(ctx, p.clones[id], id.Branch())
	require.NoError(t, err)
	_, err = p.w.store.UpdateTask(ctx, id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		entries := []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "limit.go"}}
		return current.Submit(runID, head, entries, time.Now())
	})
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, gate := range p.profile.Gates() {
		started := time.Now()
		r, err := domain.NewReceipt(id, gate.ID(), head, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "passed"}}, started, started.Add(time.Second))
		require.NoError(t, err)
		require.NoError(t, p.w.store.SaveReceipt(ctx, r, r.Recorded()))
		receipts = append(receipts, r)
	}
	_, err = p.w.store.UpdateTask(ctx, id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Settle(p.profile, receipts, time.Now())
	})
	require.NoError(t, err)
	t.Logf("seeded and verified %s at %s", message, head.Commit())
}

func (p *buildersOfOneFile) land(id domain.TaskID) domain.Task {
	p.w.t.Helper()
	done, err := p.w.b.Integrate.Integrate(p.w.t.Context(), id)
	require.NoError(p.w.t, err)
	return done
}

func (p *buildersOfOneFile) mergeFailures(id domain.TaskID) []domain.TaskMergeFailed {
	t := p.w.t
	history, err := p.w.store.TaskHistory(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	var failures []domain.TaskMergeFailed
	for _, entry := range history {
		if failed, ok := entry.Event.(domain.TaskMergeFailed); ok {
			failures = append(failures, failed)
		}
	}
	return failures
}

func (p *buildersOfOneFile) goalTip() (root string, tip domain.GitHash) {
	t := p.w.t
	root, err := p.w.b.Git.OpenGoalBranch(t.Context(), p.goal.Branch(), p.repository, p.base)
	require.NoError(t, err)
	subject, err := p.w.b.Git.Tip(t.Context(), root, p.goal.Branch())
	require.NoError(t, err)
	return root, subject.Commit()
}

func (w *realRooms) requireRefsPointAtRealLines(ledger roomLedger, files func(path string) (root, commit, name string)) {
	w.t.Helper()
	for _, said := range ledger.said {
		for _, ref := range said.Refs {
			path, line, ok := strings.Cut(ref, ":")
			require.True(w.t, ok, "ref %q has the form path:line", ref)
			number, err := strconv.Atoi(line)
			require.NoError(w.t, err)
			root, commit, name := files(path)
			text := shell(w.t, root, "git", "show", commit+":"+name)
			require.LessOrEqual(w.t, number, strings.Count(text, "\n")+1, "ref %q points past the end of its file", ref)
		}
	}
}

func (w *realRooms) requireApprovalFree(ledger roomLedger) {
	w.t.Helper()
	for _, id := range ledger.runs {
		require.Zero(w.t, w.factsOfRun(id).approvals, "a turn raised an approval for the owner")
	}
}

func (w *realRooms) requireOutcome(view room.RoomView, ledger roomLedger, id domain.TaskID, attemptsBefore int, partyA domain.PersonaID) (firstMessage string) {
	t := w.t
	require.Contains(t, []string{"decided", "escalated"}, view.State, "the room ends decided or sent to the owner: %s", view.Ending)
	require.Equal(t, string(partyA), view.Parties[0].ID, "party A is the persona of the task that is stuck")
	if view.State == "escalated" {
		require.NotEmpty(t, view.Ending, "a room sent to the owner says why")
		t.Logf("ESCALATED: the real model did not reach an agreement: %s", view.Ending)
		reason := w.b.Schedule.Reasons(t.Context())[id]
		require.True(t, reason.NeedsYou, "a room sent to the owner is a need on its task: %q", reason.Text)
		require.Equal(t, "needs you: "+view.Ending, reason.Text)
		require.Len(t, startsOf(t, w.store, id), attemptsBefore, "a room sent to the owner holds the task: no new attempt started")
		return ""
	}
	t.Logf("DECIDED: the real model reached an agreement")
	require.NotNil(t, view.Decision)
	require.Equal(t, "engine", view.Decision.By)
	require.NotEmpty(t, strings.TrimSpace(view.Decision.Text))
	require.Len(t, ledger.said, 8)
	var restart domain.TaskStarted
	eventually.Until(t, func() bool {
		for _, s := range startsOf(t, w.store, id) {
			if s.Attempt == attemptsBefore+1 {
				restart = s
				return true
			}
		}
		return false
	}, realBuilderDeadline, 2*time.Second, "the scheduler restarts the task on the builder who argued it")
	require.Equal(t, partyA, restart.PersonaID)
	var prompt string
	eventually.Until(t, func() bool {
		prompt = firstOwnerMessage(t, w.store, restart.RunID)
		return prompt != ""
	}, time.Minute, time.Second, "the builder's first message is stored")
	t.Logf("restarted builder first message: %d characters", len(prompt))
	require.Contains(t, prompt, "A war room between the persona who works on this task and")
	decision := domain.OneLine(view.Decision.Text)
	require.Contains(t, prompt, decision[:min(len(decision), 40)], "the stored first message is clipped at 4096 characters, so only the start of the decision can be checked here; usecases/work/decisions_test.go pins the whole paragraph")
	w.requireRecordOf(view)
	return prompt
}

func TestRealClaude_ABuildersBlockThatNamesAnotherTaskOpensARoomBetweenTheTwoBuildersWhoArgueItInEightTurnsAndTheBlockedTaskStartsWithTheDecisionOrTheOwnerIsToldWhy(t *testing.T) {
	requireRealCLI(t, "to run a block that names another task, its war room (up to eight short runs) and one builder start against the real claude CLI and your login")
	w := newRealRooms(t, "scv-e2e-real-room-block")
	p := w.seedBuildersOfOneFile(remainingContract, reportContract)

	p.verify(p.alpha, dineshID, withRemaining, "Remaining counts the requests left")
	require.Equal(t, domain.TaskStateDone, p.land(p.alpha).State(), "alpha merged into the goal branch")
	blockedRun := p.begin(p.gamma, carlaID, withReport, "Work in progress: Report says how many requests are left")

	note, err := w.b.Work.Block(t.Context(), blockedRun, "My contract says Report must never show a negative number: 12 requests of 10 reads \"0 left\". Report is built on Remaining, which task alpha merged as max - requests, so Remaining(12, 10) is -2 and Report would say \"-2 left\". Either Remaining has to stop at zero or Report has to clamp, and I should not guess which one alpha's contract allows.", "alpha")
	require.NoError(t, err)
	t.Logf("what the builder was told: %s", note)
	require.Contains(t, note, "A war room opened between you and the persona who works on task \"alpha\"")
	w.recoverWithARoomAlreadyOpen()

	found, err := w.b.Room.Rooms(t.Context(), room.Filter{Task: p.gamma})
	require.NoError(t, err)
	require.Len(t, found.Rooms, 1, "the block opened one war room")
	opened := found.Rooms[0]
	require.Equal(t, "work_block", opened.Kind)
	require.Equal(t, 1, opened.Attempt)
	require.Equal(t, p.alpha.String(), opened.Other)
	require.True(t, opened.Conversed)
	require.Equal(t, []string{"carla", "dinesh"}, []string{opened.Parties[0].ID, opened.Parties[1].ID})
	blocked, err := w.store.GetTask(t.Context(), p.gamma)
	require.NoError(t, err)
	require.True(t, blocked.Blocked())
	held := w.b.Schedule.Reasons(t.Context())[p.gamma]
	t.Logf("while the room talks, the blocked task shows: %q (needs you: %v)", held.Text, held.NeedsYou)
	require.Contains(t, held.Text, "in a war room")
	require.False(t, held.NeedsYou, "a room that is talking is a wait, not a need")

	view := w.awaitEnded(opened.ID)
	ledger := w.ledgerOf(opened.ID)
	w.logTranscript(view, ledger)
	w.requireWithinLimits(ledger)
	w.requireApprovalFree(ledger)

	var reads []string
	for _, said := range ledger.said {
		require.Empty(t, said.Refs, "turn %d: a block room has no files, so nothing can be cited", said.Turn)
		reads = append(reads, w.factsOfRun(said.Run).reads...)
	}
	t.Logf("allowed reads made by the turns of a block room: %d %v", len(reads), reads)

	if w.requireOutcome(view, ledger, p.gamma, 1, carlaID) != "" {
		_, err := w.b.Goal.Cancel(t.Context(), p.goal.ID().String())
		require.NoError(t, err)
	}
}

func TestRealClaude_TheSecondMergeConflictInARowOpensARoomBetweenTheTwoBuildersWhoReadTheFilesAndTheAttemptThatMergesStartsWithTheDecisionOrTheOwnerIsToldWhy(t *testing.T) {
	requireRealCLI(t, "to run a real merge conflict twice in a row, its war room (up to eight short runs) and one builder start against the real claude CLI and your login")
	w := newRealRooms(t, "scv-e2e-real-room-conflict")
	p := w.seedBuildersOfOneFile(remainingContract, clampContract)

	p.verify(p.alpha, dineshID, withRemaining, "Remaining counts the requests left")
	require.Equal(t, domain.TaskStateDone, p.land(p.alpha).State(), "alpha merged into the goal branch")

	p.verify(p.gamma, carlaID, withClamp, "Clamp caps a request count at the limit")
	back := p.land(p.gamma)
	require.Equal(t, domain.TaskStateChangesRequested, back.State(), "the first conflict sends the task back")
	require.Len(t, p.mergeFailures(p.gamma), 1)
	require.Equal(t, []string{"limit.go"}, p.mergeFailures(p.gamma)[0].Conflicts)
	found, err := w.b.Room.Rooms(t.Context(), room.Filter{Task: p.gamma})
	require.NoError(t, err)
	require.Empty(t, found.Rooms, "the first conflict opens no room")

	p.verify(p.gamma, carlaID, withClampAndFull, "Add Full next to Clamp without merging the goal tip")
	back = p.land(p.gamma)
	require.Equal(t, domain.TaskStateChangesRequested, back.State(), "the second conflict sends the task back too")
	failures := p.mergeFailures(p.gamma)
	require.Len(t, failures, 2)
	require.Equal(t, []string{"limit.go"}, failures[1].Conflicts)
	goalRoot, tip := p.goalTip()
	w.recoverWithARoomAlreadyOpen()

	found, err = w.b.Room.Rooms(t.Context(), room.Filter{Task: p.gamma})
	require.NoError(t, err)
	require.Len(t, found.Rooms, 1, "the second conflict in a row opened one war room")
	opened := found.Rooms[0]
	require.Equal(t, "merge_conflict", opened.Kind)
	require.Equal(t, 2, opened.Attempt)
	require.Equal(t, p.alpha.String(), opened.Other)
	require.True(t, opened.Conversed)
	require.Equal(t, []string{"carla", "dinesh"}, []string{opened.Parties[0].ID, opened.Parties[1].ID})

	view := w.awaitEnded(opened.ID)
	ledger := w.ledgerOf(opened.ID)
	w.logTranscript(view, ledger)
	w.requireWithinLimits(ledger)
	w.requireApprovalFree(ledger)

	submitted, err := w.store.GetTask(t.Context(), p.gamma)
	require.NoError(t, err)
	w.requireRefsPointAtRealLines(ledger, func(path string) (string, string, string) {
		if name, other := strings.CutPrefix(path, "other/"); other {
			return goalRoot, tip.String(), name
		}
		return p.clones[p.gamma], submitted.Submitted().Commit().String(), path
	})
	var reads []string
	for _, said := range ledger.said {
		if said.Part == domain.RoomPartStatement {
			reads = append(reads, w.factsOfRun(said.Run).reads...)
		}
	}
	t.Logf("allowed reads made by the arguing turns: %d %v", len(reads), reads)
	require.NotEmpty(t, reads, "the arguing turns read the checkout: at least one allowed Read, Grep or Glob")
	for _, read := range reads {
		requireInsideTheCheckout(t, read, opened.ID)
	}

	firstMessage := w.requireOutcome(view, ledger, p.gamma, 2, carlaID)
	if firstMessage == "" {
		return
	}
	require.Contains(t, firstMessage, "Run `git merge "+tip.String(), "the attempt that merges is also told to merge the goal tip, as every merge send-back says")
	merged := w.awaitTheMergeAttempt(p)
	require.Equal(t, domain.TaskStateDone, merged.State(), "the builder that carried the decision merged; it said: %q", merged.Blocker())
	_, newTip := p.goalTip()
	source := shell(t, goalRoot, "git", "show", newTip.String()+":limit.go")
	for _, function := range []string{"func Allowed(", "func Remaining(", "func Clamp("} {
		require.Contains(t, source, function, "the goal branch holds the work of both tasks")
	}
	require.NotContains(t, source, "<<<<<<<")
	_, err = w.b.Goal.Cancel(t.Context(), p.goal.ID().String())
	require.NoError(t, err)
}

func (w *realRooms) awaitTheMergeAttempt(p *buildersOfOneFile) domain.Task {
	t := w.t
	var current domain.Task
	eventually.Until(t, func() bool {
		var err error
		current, err = w.store.GetTask(t.Context(), p.gamma)
		require.NoError(t, err)
		return current.State() == domain.TaskStateDone || current.Blocked()
	}, realBuilderDeadline, 5*time.Second, "the builder that carried the decision merges or blocks (is claude logged in and not at its usage limit?)")
	t.Logf("the merge attempt ended: task gamma is %s after %d attempts, %d merge failures, blocker %q", current.State(), current.Attempts(), len(p.mergeFailures(p.gamma)), current.Blocker())
	return current
}
