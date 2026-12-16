package records_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	taskOneUUID = "11111111-1111-4111-8111-111111111111"
	taskTwoUUID = "22222222-2222-4222-8222-222222222222"
	projectUUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var approvedAt = time.Date(2026, 11, 27, 9, 4, 31, 500_000_000, time.FixedZone("CLT", -3*3600))

func decision() records.DecisionInput {
	return records.DecisionInput{
		Goal: goalUUID, Project: projectUUID, Host: "erlich", ApprovedAt: approvedAt,
		Brief:     "Add a rate limit to the public API\nIt must return 429 with a Retry-After header.",
		Rationale: "Two parts: the limiter, then its docs.",
		Items: []records.DecisionItem{
			{Key: "limiter", Title: "Build the limiter", Size: "M", Role: "builder", Task: taskOneUUID},
			{Key: "docs", Title: "Document the limit", Size: "S", Role: "builder", Task: taskTwoUUID, DependsOn: []string{"limiter"}},
		},
	}
}

type decisions struct {
	mu     sync.Mutex
	inputs []records.DecisionInput
	err    error
}

func (d *decisions) Approved(context.Context) ([]records.DecisionInput, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inputs, d.err
}

func TestRenderDecision_PinsTheBodyOfADecisionAsAGoldenString(t *testing.T) {
	golden := "The owner approved this plan on 2026-11-27 09:04 -03:00. erlich proposed it.\n\n" +
		"## Goal\n\n> Add a rate limit to the public API\n> It must return 429 with a Retry-After header.\n\n" +
		"## Why this plan\n\n> Two parts: the limiter, then its docs.\n\n" +
		"## Tasks\n\n" +
		"- limiter: Build the limiter. Size M, role builder, task " + taskOneUUID + ", waits for none.\n" +
		"- docs: Document the limit. Size S, role builder, task " + taskTwoUUID + ", waits for limiter."

	in := decision()
	in.Zone = time.FixedZone("CLT", -3*3600)

	require.Equal(t, golden, records.RenderDecision(in))
}

func TestRenderDecision_NamesTheKindOfAnItemOnlyWhenItIsNotCodeSoEveryOlderDecisionKeepsItsBytes(t *testing.T) {
	in := decision()
	in.Items[0].Kind = "code"
	in.Items[1].Kind = "document"
	in.Items[1].Role = "architect"

	body := records.RenderDecision(in)

	require.Contains(t, body, "- limiter: Build the limiter. Size M, role builder, task "+taskOneUUID+", waits for none.\n")
	require.Contains(t, body, "- docs: Document the limit. Size S, kind document, role architect, task "+taskTwoUUID+", waits for limiter.")
}

func TestRenderDecision_AGoalHistoryDecisionSaysItWasWrittenAtStartAndDoesNotClaimTheHostProposedIt(t *testing.T) {
	in := decision()
	in.FromLog = true

	body := records.RenderDecision(in)

	require.Contains(t, body, "The owner approved this plan on 2026-11-27 12:04 +00:00. This decision was written at start from the goal's history; erlich is the host now.\n\n## Goal")
	require.NotContains(t, body, "proposed it")
}

func TestRenderDecision_IsAFunctionOfItsInputAndKeepsALineThatLooksLikeMarkupInsideTheQuote(t *testing.T) {
	in := decision()
	in.Brief = "Ship it\n\n## Not a heading\r\n---"

	first, second := records.RenderDecision(in), records.RenderDecision(in)

	require.Equal(t, first, second)
	require.Contains(t, first, "> Ship it\n>\n> ## Not a heading\n> ---\n")
}

func TestRenderDecision_ALoneCarriageReturnIsALineBreakSoNoLineEscapesTheQuote(t *testing.T) {
	in := decision()
	in.Brief = "Ship it\r## Escaped heading\r---"

	body := records.RenderDecision(in)

	require.Contains(t, body, "> Ship it\n> ## Escaped heading\n> ---\n")
	require.NotContains(t, body, "\r")
}

func TestWriteDecision_AControlCharacterInTheFirstLineOfTheBriefIsWrittenAsASpaceAndTheDecisionIsStillWritten(t *testing.T) {
	for name, brief := range map[string]string{"escape": "Fix \x1b[31mred\x1b[0m output", "delete": "Fix the \x7f key", "next line": "Fix \u0085 nel", "bell and tab": "Fix\a\tthe bell"} {
		t.Run(name, func(t *testing.T) {
			in := decision()
			in.Brief = brief

			view, written, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

			require.NoError(t, err)
			require.True(t, written)
			require.NotContains(t, view.Title, "\x1b")
			require.NotContains(t, view.Title, "\x7f")
			require.True(t, strings.HasPrefix(view.Title, "Plan approved: Fix "), view.Title)
		})
	}
}

func TestWriteDecision_SixteenWritersOfOneApprovalLeaveExactlyOneDecision(t *testing.T) {
	r := newRig(t)
	r.start(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _, _ = r.svc.WriteDecision(t.Context(), decision()) })
	}
	wg.Wait()

	require.Len(t, r.v.created, 1)
}

func TestWriteDecision_TheFileNameCarriesTheDateOfTheClocksLocationNotOfUTC(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	evening := fakeclock.New(time.Date(2026, 11, 27, 22, 0, 0, 0, santiago))
	in := decision()
	in.ApprovedAt = time.Date(2026, 11, 28, 1, 30, 0, 0, time.UTC)

	view, _, err := records.New(newVault(), &history{}, evening).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.Equal(t, "decisions/2026-11-27-add-a-rate-limit-to-the-public-api", view.ID)
}

func TestWriteDecision_TheBodyShowsTheTimeOfTheClocksLocationWithItsOffsetNotUTC(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	evening := fakeclock.New(time.Date(2026, 11, 27, 22, 0, 0, 0, santiago))
	in := decision()
	in.ApprovedAt = time.Date(2026, 11, 28, 1, 30, 0, 0, time.UTC)

	view, _, err := records.New(newVault(), &history{}, evening).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, strings.HasPrefix(view.Body, "The owner approved this plan on 2026-11-27 22:30 -03:00. "), view.Body)
	require.NotContains(t, view.Body, "Z.")
}

func TestWriteDecision_WritesOneDecisionAuthoredByTheHostWithTheGoalAsItemAndTheApprovalAsSince(t *testing.T) {
	v, h := newVault(), &history{}
	svc := records.New(v, h, clock())

	view, written, err := svc.WriteDecision(t.Context(), decision())

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "decisions/2026-11-27-add-a-rate-limit-to-the-public-api", view.ID)
	require.Equal(t, "Plan approved: Add a rate limit to the public API", view.Title)
	require.Equal(t, "decision", view.Type)
	require.Equal(t, "erlich", view.Author)
	require.Equal(t, "owner", view.DecidedBy)
	require.Equal(t, goalUUID, view.Item)
	require.Equal(t, projectUUID, view.Project)
	require.Equal(t, records.RenderDecision(decision()), view.Body)
	stored := v.files[view.ID+".md"].Front()
	require.Equal(t, approvedAt.UTC().Truncate(time.Second), stored.Since)
	require.Equal(t, []records.Commit{{
		ID: domain.RecordID(view.ID), Author: "erlich", Subject: "decision: Plan approved: Add a rate limit to the public API", Item: goalUUID, Run: "none", Since: approvedAt.UTC().Truncate(time.Second),
	}}, h.commits)
}

func TestWriteDecision_AGoalWrittenTwiceIsOneDecisionBecauseTheHeaderCarriesItsItemAndSince(t *testing.T) {
	v := newVault()
	svc := records.New(v, &history{}, clock())

	_, first, err := svc.WriteDecision(t.Context(), decision())
	require.NoError(t, err)
	again := decision()
	again.ApprovedAt = approvedAt.Add(300 * time.Millisecond)
	_, second, err := svc.WriteDecision(t.Context(), again)

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second, "the same second is the same approval")
	require.Len(t, v.created, 1)
}

func TestWriteDecision_ASecondApprovalOfTheSameGoalAtAnotherTimeIsASecondDecision(t *testing.T) {
	v := newVault()
	svc := records.New(v, &history{}, clock())
	later := decision()
	later.ApprovedAt = approvedAt.Add(time.Hour)

	_, first, err := svc.WriteDecision(t.Context(), decision())
	require.NoError(t, err)
	_, second, err := svc.WriteDecision(t.Context(), later)

	require.NoError(t, err)
	require.True(t, first)
	require.True(t, second)
	require.Len(t, v.created, 2)
}

func TestWriteDecision_ACommitThatFailsStillLeavesTheDecisionWrittenAndSaysSo(t *testing.T) {
	h := &history{fail: &records.CommitFailure{Reason: "git is busy", Cause: errors.New("index.lock")}}
	svc := records.New(newVault(), h, clock())

	view, written, err := svc.WriteDecision(t.Context(), decision())

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "git is busy", view.Uncommitted)
}

func TestWriteDecision_RefusesAHostThatIsNotAPersonaAndWritesNothing(t *testing.T) {
	v := newVault()
	in := decision()
	in.Host = "../owner"

	_, written, err := records.New(v, &history{}, clock()).WriteDecision(t.Context(), in)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.False(t, written)
	require.Empty(t, v.created)
}

func TestWriteDecision_ALongFirstLineOfTheBriefGivesATitleWithinTheLimitAndAFileNameWithinTheLimit(t *testing.T) {
	in := decision()
	in.Brief = "Rate limit " + strings.Repeat("x", 400)

	view, _, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.LessOrEqual(t, len([]rune(view.Title)), 200)
	require.LessOrEqual(t, len(view.ID), 200)
}

func TestCatchUp_TheFirstWriteFailsTheCatchUpWritesExactlyOneDecisionAndASecondCatchUpWritesNone(t *testing.T) {
	r := newRig(t)
	r.start(t)
	source := &decisions{inputs: []records.DecisionInput{decision()}}
	r.v.createErr = errors.New("the disk is full")
	_, _, err := r.svc.WriteDecision(t.Context(), decision())
	require.Error(t, err)
	r.v.createErr = nil

	first, err := r.svc.CatchUpDecisions(t.Context(), source)
	require.NoError(t, err)
	second, err := r.svc.CatchUpDecisions(t.Context(), source)

	require.NoError(t, err)
	require.Equal(t, 1, first)
	require.Equal(t, 0, second)
	require.Len(t, r.v.created, 1)
}

func TestCatchUp_AGoalThatEverHadADecisionInTheHistoryIsSkippedSoADecisionTheOwnerDeletedStaysGone(t *testing.T) {
	r := newRig(t)
	r.h.decided = []string{goalUUID}
	r.start(t)

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})

	require.NoError(t, err)
	require.Equal(t, 0, written)
	require.Empty(t, r.v.created)
}

func TestCatchUp_WhenTheHistoryCannotSayWhichGoalsHadADecisionNothingIsWrittenAndTheErrorComesBack(t *testing.T) {
	r := newRig(t)
	r.h.decidedErr = errors.New("the vault's repository is not trusted")
	r.start(t)

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})

	require.ErrorContains(t, err, "the vault's repository is not trusted")
	require.Equal(t, 0, written)
	require.Empty(t, r.v.created)
}

func TestCatchUp_ADecisionItWritesSaysItCameFromTheHistoryWhileOneFromTheHookDoesNot(t *testing.T) {
	r := newRig(t)
	r.start(t)
	hooked := decision()
	hooked.Goal = "6b2d4f8c-3e5a-4b71-8c9d-2f3a4b5c6d7e"
	_, _, err := r.svc.WriteDecision(t.Context(), hooked)
	require.NoError(t, err)

	_, err = r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})

	require.NoError(t, err)
	require.Len(t, r.v.created, 2)
	require.Contains(t, r.v.files[r.v.created[0].Path()].Body(), "erlich proposed it")
	require.Contains(t, r.v.files[r.v.created[1].Path()].Body(), "written at start from the goal's history")
}

func TestCatchUp_ADecisionTheOwnerRenamedAndEditedStillCountsAsWrittenWhenItsHeaderKeepsItemAndSince(t *testing.T) {
	r := newRig(t)
	in := domain.RecordInput{
		ID: "decisions/my-own-name", Type: "decision", Title: "Edited by me", Status: "accepted", Author: "erlich", DecidedBy: "owner", Item: goalUUID,
		Since: approvedAt.UTC().Format(time.RFC3339), Run: "none", Created: approvedAt.UTC().Format(time.RFC3339), Updated: approvedAt.UTC().Format(time.RFC3339),
		Body: "My own words.",
	}
	r.v.plant(t, in)
	r.start(t)

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})

	require.NoError(t, err)
	require.Equal(t, 0, written)
	require.Empty(t, r.v.created)
}

func TestCatchUp_AnApprovalWhoseDecisionIsMissingNextToOneThatExistsWritesOnlyTheMissingOne(t *testing.T) {
	r := newRig(t)
	existing := decision()
	_, _, err := r.svc.WriteDecision(t.Context(), existing)
	require.NoError(t, err)
	r.start(t)
	other := decision()
	other.Goal = "6b2d4f8c-3e5a-4b71-8c9d-2f3a4b5c6d7e"

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{existing, other}})

	require.NoError(t, err)
	require.Equal(t, 1, written)
	require.Len(t, r.v.created, 2)
}

func TestCatchUp_ABrokenApprovalDoesNotStopTheOthersAndTheErrorComesBack(t *testing.T) {
	r := newRig(t)
	r.start(t)
	broken := decision()
	broken.Host = ""
	good := decision()
	good.Goal = "6b2d4f8c-3e5a-4b71-8c9d-2f3a4b5c6d7e"

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{broken, good}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Equal(t, 1, written)
}

func TestCatchUp_ASourceThatFailsWritesNothingAndTheErrorComesBack(t *testing.T) {
	r := newRig(t)
	r.start(t)

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{err: errors.New("the log is unreadable")})

	require.EqualError(t, err, "the log is unreadable")
	require.Equal(t, 0, written)
}

func TestCatchUp_WaitsForTheFirstBuildOfTheCatalogueAndStopsWithItsContextWhenTheBuildNeverComes(t *testing.T) {
	r := newRig(t)
	existing := decision()
	_, _, err := r.svc.WriteDecision(t.Context(), existing)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	written, err := r.svc.CatchUpDecisions(ctx, &decisions{inputs: []records.DecisionInput{existing}})

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, 0, written)
}

func TestStartDecisionCatchUp_RunsInTheBackgroundAfterTheFirstBuildAndReportsWhatItWrote(t *testing.T) {
	r := newRig(t)
	type outcome struct {
		written int
		err     error
	}
	done := make(chan outcome, 1)

	r.svc.StartDecisionCatchUp(&decisions{inputs: []records.DecisionInput{decision()}}, func(written int, err error) {
		done <- outcome{written, err}
	})
	r.start(t)

	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.Equal(t, 1, got.written)
	case <-time.After(10 * time.Second):
		t.Fatal("the catch-up never finished")
	}
}

func TestCatchUp_WhenEveryApprovalAlreadyHasADecisionTheHistoryIsNeverAsked(t *testing.T) {
	r := newRig(t)
	_, _, err := r.svc.WriteDecision(t.Context(), decision())
	require.NoError(t, err)
	r.start(t)

	written, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})

	require.NoError(t, err)
	require.Equal(t, 0, written)
	require.Zero(t, r.h.decidedAsked)
}

func TestCatchUp_AHistoryThatCannotBeReadLeavesAProblemInTheListingUntilAGoodCatchUpClearsIt(t *testing.T) {
	r := newRig(t)
	r.h.decidedErr = errors.New("a tree object is missing")
	r.start(t)
	source := &decisions{inputs: []records.DecisionInput{decision()}}

	_, err := r.svc.CatchUpDecisions(t.Context(), source)
	require.Error(t, err)
	failing, listErr := r.svc.List(t.Context(), records.ListInput{})
	require.NoError(t, listErr)
	r.h.decidedErr = nil
	_, err = r.svc.CatchUpDecisions(t.Context(), source)
	require.NoError(t, err)
	healed, listErr := r.svc.List(t.Context(), records.ListInput{})

	require.NoError(t, listErr)
	require.Equal(t, records.ProblemDecisions, failing.State.Problem)
	require.Empty(t, healed.State.Problem)
}

func TestCatchUp_TheVaultsOwnProblemKeepsItsPlaceOverTheDecisionsProblem(t *testing.T) {
	r := newRig(t)
	r.h.decidedErr = errors.New("a tree object is missing")
	r.h.state = records.State{Problem: "merge in progress"}
	r.start(t)

	_, err := r.svc.CatchUpDecisions(t.Context(), &decisions{inputs: []records.DecisionInput{decision()}})
	require.Error(t, err)
	listing, listErr := r.svc.List(t.Context(), records.ListInput{})

	require.NoError(t, listErr)
	require.Equal(t, "merge in progress", listing.State.Problem)
}

func TestStartDecisionCatchUp_AServiceThatIsClosedDeclinesAndStillCallsDoneWithACancel(t *testing.T) {
	r := newRig(t)
	r.start(t)
	r.svc.Close()
	var written int
	var failure error
	called := 0

	r.svc.StartDecisionCatchUp(&decisions{}, func(w int, err error) {
		called++
		written, failure = w, err
	})

	require.Equal(t, 1, called)
	require.Equal(t, 0, written)
	require.ErrorIs(t, failure, context.Canceled)
}

func TestWriteDecision_BidirectionalControlCharactersInTheBriefBecomeSpacesInTheTitle(t *testing.T) {
	for _, r := range []rune{0x202A, 0x202E, 0x2066, 0x2069, 0x200E, 0x200F, 0x061C} {
		in := decision()
		in.Brief = "Fix " + string(r) + "evil title"

		view, written, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

		require.NoError(t, err, "%U", r)
		require.True(t, written)
		require.Equal(t, "Plan approved: Fix evil title", view.Title, "%U", r)
	}
}

func TestWriteDecision_TagCharactersAndInvisibleFormatCharactersInTheBriefBecomeSpacesInTheTitle(t *testing.T) {
	in := decision()
	in.Brief = "Fix\U000E0049\U000E0067\U000E006E\U000E006F\u200b\u2060\ufeff\u00ad\ufe0f\U000E0100\u034f\u3164evil title"

	view, written, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "Plan approved: Fix evil title", view.Title)
}
