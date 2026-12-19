package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func apiAndWeb(t *testing.T) []domain.Root {
	t.Helper()
	return []domain.Root{repositoryRoot(t, "api", "/work/api", "main"), repositoryRoot(t, "web", "/work/web", "main")}
}

type gateLine struct {
	Kind domain.GateKind
	ID   string
	Root domain.RootID
}

func linesOf(p domain.GateProfile) []gateLine {
	var out []gateLine
	for _, g := range p.Gates() {
		out = append(out, gateLine{g.Kind(), g.ID().String(), g.Root()})
	}
	return out
}

func TestProfileFor_OneRootCarriesNoRootOnItsGates(t *testing.T) {
	one := domain.ProfileFor(domain.KindCode, apiAndWeb(t)[:1], domain.ReviewChoice{})

	require.Equal(t, []gateLine{{domain.GateDiffGuard, "guard", ""}, {domain.GateChecklist, "checklist", ""}, {domain.GateReview, "review", ""}}, linesOf(one))
}

func TestProfileFor_TwoRootsGuardEachRootThenOneChecklistAndOneReview(t *testing.T) {
	both := domain.ProfileFor(domain.KindCode, apiAndWeb(t), domain.ReviewChoice{})

	require.Equal(t, []gateLine{
		{domain.GateDiffGuard, "guard", "api"}, {domain.GateDiffGuard, "guard", "web"},
		{domain.GateChecklist, "checklist", ""},
		{domain.GateReview, "review", ""},
	}, linesOf(both))
	require.Equal(t, []string{"correctness", "tests", "scope", "conflicts"}, both.Gates()[3].Categories())
}

func TestPin_TheEmptyRootIsTheHomeRootAndAnUnknownRootHasNoBase(t *testing.T) {
	pin := domain.NewPin([]domain.RootCommit{{Root: "api", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitB)}})

	require.Equal(t, hash(t, commitA), pin.Base(""))
	require.Equal(t, hash(t, commitA), pin.Base("api"))
	require.Equal(t, hash(t, commitB), pin.Base("web"))
	require.Equal(t, domain.GitHash{}, pin.Base("docs"))
	require.False(t, pin.IsZero())
	require.True(t, domain.Pin{}.IsZero())
	require.True(t, pin.Equal(domain.NewPin(pin.Bases())))
	require.False(t, pin.Equal(domain.NewPin(pin.Bases()[:1])))
}

func TestTask_AStartNeedsABaseForAtLeastOneRootAndTheBasesOfEveryRootDoNotMove(t *testing.T) {
	ready := taskIn(t, domain.TaskStateReady)
	_, _, err := ready.Start("erlich", runID("r1"), domain.NewPin(nil), at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	two := domain.NewPin([]domain.RootCommit{{Root: "api", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitB)}})
	started, events, err := ready.Start("erlich", runID("r1"), two, at)
	require.NoError(t, err)
	require.Equal(t, two.Bases(), events[0].(domain.TaskStarted).Bases)
	resumed, _, err := started.Release(runID("r1"), domain.ReleaseRunStopped, at)
	require.NoError(t, err)

	moved := domain.NewPin([]domain.RootCommit{{Root: "api", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitC)}})
	_, _, err = resumed.Start("erlich", runID("r2"), moved, at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = resumed.Start("erlich", runID("r2"), two, at)
	require.NoError(t, err)
}

func TestTask_AMergeFailureMovesOnlyTheBaseOfTheRootThatConflicted(t *testing.T) {
	verified := goalTaskIn(t, domain.TaskStateVerified)
	two := domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitA)}})
	snap := verified.Snapshot()
	snap.Pin = two
	snap.Delivery = bothRoots(t, subjectB(t), domain.Subject{})
	verified, err := domain.RestoreTask(snap)
	require.NoError(t, err)

	failed, events, err := verified.MergeFailedOn("web", "conflict in app.ts", []string{"app.ts"}, hash(t, commitC), at)

	require.NoError(t, err)
	require.Equal(t, hash(t, commitA), failed.Pin().Base("repo"))
	require.Equal(t, hash(t, commitC), failed.Pin().Base("web"))
	require.Equal(t, domain.RootID("web"), events[0].(domain.TaskMergeFailed).Root)
	_, _, err = verified.MergeFailedOn("docs", "conflict", nil, hash(t, commitC), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_AStandaloneTaskOfTwoRootsLandsOnlyTheRootsItChangedAndAGoalShipsEachRootOnce(t *testing.T) {
	verified := taskIn(t, domain.TaskStateVerified)
	snap := verified.Snapshot()
	snap.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitA)}})
	snap.Delivery = bothRoots(t, domain.Subject{}, subjectB(t))
	verified, err := domain.RestoreTask(snap)
	require.NoError(t, err)
	web, err := domain.ParseLanding(verified.Branch(), true, "https://github.com/o/web/pull/1", "")
	require.NoError(t, err)

	_, _, unchanged := verified.Land([]domain.RootLanding{{Root: "repo", Landing: web}}, at)
	landed, events, err := verified.Land([]domain.RootLanding{{Root: "web", Landing: web}}, at)

	require.ErrorIs(t, unchanged, domain.ErrInvalid)
	require.ErrorContains(t, unchanged, "did not change")
	require.NoError(t, err)
	require.Equal(t, []domain.RootLanding{{Root: "web", Landing: web}}, events[0].(domain.TaskLanded).Landings)
	require.Equal(t, web, domain.LandingIn(landed.Landings(), "web"))
	require.Equal(t, domain.Landing{}, domain.LandingIn(landed.Landings(), "repo"), "a root that did not land has no landing")
	ready := goalIn(t, domain.GoalStateReadyToShip)
	twice := append(goalLanding(t, ready.Branch()), goalLanding(t, ready.Branch())...)
	_, _, err = ready.Ship(twice, at)
	require.ErrorContains(t, err, "names the root repo twice")
}

func oneRoot(t *testing.T, s domain.Subject) domain.Delivery {
	t.Helper()
	d, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: s}})
	require.NoError(t, err)
	return d
}

func bothRoots(t *testing.T, repo, web domain.Subject) domain.Delivery {
	t.Helper()
	d, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: repo}, {Root: "web", Subject: web}})
	require.NoError(t, err)
	return d
}

func TestDelivery_OneRootIsThatRootsSubjectAndSeveralAreADigestOfEveryRoot(t *testing.T) {
	require.Equal(t, subjectB(t), oneRoot(t, subjectB(t)).Subject())

	both := bothRoots(t, subjectB(t), domain.Subject{})
	require.Len(t, both.Subject().Commit().String(), 64)
	require.NotEqual(t, subjectB(t), both.Subject())
	require.Equal(t, both.Subject(), bothRoots(t, subjectB(t), domain.Subject{}).Subject())
	require.NotEqual(t, both.Subject(), bothRoots(t, domain.Subject{}, subjectB(t)).Subject(), "which root changed counts")
	require.Equal(t, subjectB(t), both.Of("repo"))
	require.Equal(t, domain.Subject{}, both.Of("web"), "an unchanged root has no subject")
	require.Equal(t, both.Subject(), both.Of(""))

	_, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo"}, {Root: "web"}})
	require.ErrorIs(t, err, domain.ErrInvalid, "at least one root changed")
	_, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subjectB(t)}, {Root: "repo"}})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_ADeliveryNamesTheRootsTheTaskStartedWithAndAOneRootSubmitIsRefusedForTwo(t *testing.T) {
	ready := taskIn(t, domain.TaskStateReady)
	two := domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitA)}, {Root: "web", Commit: hash(t, commitA)}})
	active, _, err := ready.Start("erlich", runID("r1"), two, at)
	require.NoError(t, err)

	_, _, err = active.Submit(runID("r1"), subjectB(t), fullChecklist(), at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = active.SubmitDelivery(runID("r1"), oneRoot(t, subjectB(t)), fullChecklist(), at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	delivery := bothRoots(t, domain.Subject{}, subjectB(t))
	submitted, events, err := active.SubmitDelivery(runID("r1"), delivery, fullChecklist(), at)
	require.NoError(t, err)
	require.Equal(t, delivery.Subject(), submitted.Submitted())
	require.Equal(t, delivery.Roots(), events[0].(domain.TaskSubmitted).Delivery)
	require.Equal(t, delivery.Subject().Commit().String(), events[0].(domain.TaskSubmitted).Commit)
}

func TestJudge_ARootThatDidNotChangeRunsNoGatesAndTheOthersAreJudgedOnTheirOwnCommit(t *testing.T) {
	profile := domain.ProfileFor(domain.KindCode, []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main"), repositoryRoot(t, "web", "/work/web", "main")}, domain.ReviewChoice{})
	delivery := bothRoots(t, domain.Subject{}, subjectB(t))
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		subject := delivery.Of(g.Root())
		if subject == (domain.Subject{}) {
			continue
		}
		r, err := domain.NewReceipt(taskID(t), g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, r.In(g.Root()))
	}

	require.Equal(t, domain.JudgementPassed, profile.Judge(delivery, receipts).Outcome)
	require.Equal(t, domain.JudgementPending, profile.Judge(bothRoots(t, subjectB(t), subjectB(t)), receipts).Outcome, "a changed root needs its own receipts")
	unrooted := make([]domain.Receipt, len(receipts))
	for i, r := range receipts {
		unrooted[i] = r.In("")
	}
	require.Equal(t, domain.JudgementPending, profile.Judge(delivery, unrooted).Outcome, "a receipt counts only for its own root")
}

func TestRootsNote_OneRootSaysNothingAndMoreNameEachFolderAndBranch(t *testing.T) {
	branch := taskID(t).Branch()
	require.Empty(t, domain.RootsNote([]domain.RootPlace{{Root: "api", Folder: "/r/api/.scv/worktrees/t", Branch: branch}}))

	note := domain.RootsNote([]domain.RootPlace{{Root: "api", Folder: "/r/api/.scv/worktrees/t", Branch: branch}, {Root: "web", Folder: "/r/web/.scv/worktrees/t", Branch: branch}})
	require.Contains(t, note, "This project has 2 roots")
	require.Contains(t, note, "- api: /r/api/.scv/worktrees/t, branch "+branch.String()+" (the folder you work in)\n")
	require.Contains(t, note, "- web: /r/web/.scv/worktrees/t, branch "+branch.String()+"\n")
}

func TestSessionPrompt_ListsTheRootsAndMarksAnotherRootsGuidanceWithItsRoot(t *testing.T) {
	branch := taskID(t).Branch()
	roots := []domain.RootPlace{{Root: "api", Folder: "/r/api/w", Branch: branch}, {Root: "web", Folder: "/r/web/w", Branch: branch}}
	prompt := domain.SessionPrompt(domain.Cast()[8], promptRun, []domain.GuidanceFile{{Name: "CLAUDE.md", Text: "Home rules."}, {Root: "web", Name: "CLAUDE.md", Text: "Web rules."}}, roots)

	require.Contains(t, prompt, "from CLAUDE.md in the folder you work in")
	require.Contains(t, prompt, "from CLAUDE.md in the folder of the root web")
	require.Contains(t, prompt, "===== web/CLAUDE.md "+promptRun.String()+" BEGIN =====\nWeb rules.\n")
	require.True(t, strings.HasSuffix(prompt, "- web: /r/web/w, branch "+branch.String()+loadedRule))
	require.NotContains(t, domain.SessionPrompt(domain.Cast()[8], promptRun, nil, roots[:1]), "roots")
}
