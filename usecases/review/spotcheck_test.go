package review_test

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

const (
	limitsPage = "https://example.org/a/docs/limits"
	readmePage = "https://example.net/b/readme"
	neverPage  = "https://example.com/never-opened"
)

func web(t *testing.T, raw string) domain.WebAddress {
	t.Helper()
	address, err := domain.ParseWebAddress(raw)
	require.NoError(t, err)
	return address
}

func renderReport(in domain.ResearchInput, evidence domain.ResearchEvidence) string {
	in.Summary = "Two limiters compared."
	in.Checklist = []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}
	report, err := domain.ParseResearchReportFrom(in, evidence)
	if err != nil {
		panic(err)
	}
	return domain.RenderResearch("Compare limiters", "Laurie", report)
}

func memoryReport() string {
	return renderReport(domain.ResearchInput{
		Claims:  []domain.ClaimInput{{ID: "c1", Label: "single-source", Text: "Library A has a token bucket.", Sources: []string{"s1"}}},
		Sources: []domain.SourceInput{{ID: "s1", URL: limitsPage, Title: "Limits"}},
	}, domain.ResearchEvidence{})
}

func researchEvidence(t *testing.T) domain.ResearchEvidence {
	return domain.ResearchEvidence{Opened: []domain.WebAddress{web(t, limitsPage), web(t, readmePage)}}
}

func observedReport(t *testing.T) string {
	return renderReport(domain.ResearchInput{
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "Library A has a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "observed", Text: "Library B has a sliding window.", Sources: []string{"s2"}},
			{ID: "c3", Label: "single-source", Text: "Library C is unmaintained.", Sources: []string{"s3"}},
		},
		Sources: []domain.SourceInput{{ID: "s1", URL: limitsPage, Title: "Limits"}, {ID: "s2", URL: readmePage, Title: "Readme"}, {ID: "s3", URL: neverPage, Title: "Never"}},
	}, researchEvidence(t))
}

type reviewFetch struct {
	task   domain.TaskID
	review domain.RunID
	url    string
	offset int
}

type fakeResearch struct {
	mu       sync.Mutex
	evidence domain.ResearchEvidence
	opened   map[domain.RunID][]domain.WebAddress
	read     map[domain.RunID][]domain.RecordID
	fetches  []reviewFetch
	records  []string
}

func newFakeResearch(evidence domain.ResearchEvidence) *fakeResearch {
	return &fakeResearch{evidence: evidence, opened: map[domain.RunID][]domain.WebAddress{}, read: map[domain.RunID][]domain.RecordID{}}
}

func (f *fakeResearch) Evidence(context.Context, domain.Task) (domain.ResearchEvidence, error) {
	return f.evidence, nil
}

func (f *fakeResearch) ReviewEvidence(_ context.Context, _ domain.Task, id domain.RunID) (domain.ResearchEvidence, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return domain.ResearchEvidence{Opened: slices.Clone(f.opened[id]), Inputs: f.evidence.Inputs, Read: slices.Clone(f.read[id])}, nil
}

func (f *fakeResearch) ReviewFetch(_ context.Context, id domain.TaskID, run domain.RunID, url string, offset int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetches = append(f.fetches, reviewFetch{id, run, url, offset})
	address, err := domain.ParseWebAddress(url)
	if err != nil {
		return "", err
	}
	f.opened[run] = append(f.opened[run], address)
	return "page " + url, nil
}

func (f *fakeResearch) ReadInput(_ context.Context, _ domain.Task, record string, offset int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, record+"@"+strconv.Itoa(offset))
	return "record " + record, nil
}

func (f *fakeResearch) readInFull(run domain.RunID, record domain.RecordID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read[run] = append(f.read[run], record)
}

func lineOf(t *testing.T, report string, claim string) int {
	t.Helper()
	doc, err := domain.ParseResearchMarkdown(report)
	require.NoError(t, err)
	for _, spot := range domain.SpotCheck(hash(101), doc) {
		if spot.Claim.ID().String() == claim {
			return spot.Line
		}
	}
	t.Fatalf("claim %s is not in the spot check", claim)
	return 0
}

func approvalCiting(lines ...int) domain.VerdictInput {
	in := researchApproval()
	for _, line := range lines {
		in.Categories[0].Evidence = append(in.Categories[0].Evidence, domain.CitationInput{Path: domain.ResearchReportFile, Line: line, Quote: "claim"})
	}
	return in
}

func changesRequested() domain.VerdictInput {
	in := researchApproval()
	in.Verdict = "changes_requested"
	in.Categories[0].Result = "fail"
	in.Findings = []domain.FindingInput{{Severity: "major", Category: "sources", Path: "report.md", Line: 3, Text: "s2 does not say this"}}
	return in
}

func (r *rig) whileSpotChecking(t *testing.T, req review.Request, inside func(agent review.ResearchAgent, run domain.RunID)) {
	t.Helper()
	r.runs.script = func(start review.StartRun) {
		inside(start.Agent, start.RunID)
		_, err := start.Agent.Verdict(context.Background(), start.RunID, changesRequested())
		require.NoError(t, err)
	}
	_, err := r.svc.Review(t.Context(), req)
	require.NoError(t, err)
}

func (r *rig) spotChecked(t *testing.T, research *fakeResearch) (domain.Task, review.Request) {
	t.Helper()
	r.svc.WithResearch(research)
	r.git.report = observedReport(t)
	goal := r.goal(t, goalUID, 1)
	tk := r.researchTask(t, goal, 1)
	return tk, r.researchRequest(t, tk, goal)
}

func TestBrief_AResearchReviewListsTheObservedClaimsTheEngineChoseWithTheirLinesAndSources(t *testing.T) {
	r := newRig(t)
	_, req := r.spotChecked(t, newFakeResearch(researchEvidence(t)))
	var brief review.Brief

	r.whileSpotChecking(t, req, func(agent review.ResearchAgent, id domain.RunID) {
		var err error
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
	})

	report := observedReport(t)
	require.ElementsMatch(t, []review.SpotClaim{
		{Claim: "c1", Line: lineOf(t, report, "c1"), Sources: []review.SpotSource{{Source: "s1", Ref: limitsPage, Tool: domain.WebFetchTool}}},
		{Claim: "c2", Line: lineOf(t, report, "c2"), Sources: []review.SpotSource{{Source: "s2", Ref: readmePage, Tool: domain.WebFetchTool}}},
	}, brief.SpotCheck, "two observed claims are both chosen, and the single-source claim is not")
}

func TestStart_AResearchReviewMayOpenOnlyTheCitedAddressesTheResearchOpened(t *testing.T) {
	r := newRig(t)
	_, req := r.spotChecked(t, newFakeResearch(researchEvidence(t)))

	r.whileSpotChecking(t, req, func(review.ResearchAgent, domain.RunID) {})

	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
	require.True(t, started[0].Web.Reaches())
	require.Equal(t, []domain.WebAddress{web(t, limitsPage), web(t, readmePage)}, started[0].Web.Cited(), "the cited address the research never opened is not on the list")
}

func TestContext_AResearchReviewReopensWithTheSameCitedAddresses(t *testing.T) {
	r := newRig(t)
	_, req := r.spotChecked(t, newFakeResearch(researchEvidence(t)))

	r.whileSpotChecking(t, req, func(_ review.ResearchAgent, id domain.RunID) {
		_, _, err := r.svc.Context(context.Background(), id)
		require.NoError(t, err)
	})

	require.Equal(t, []domain.WebAddress{web(t, limitsPage), web(t, readmePage)}, r.runs.reopenedWeb.Cited())
}

func TestFetchPage_AResearchReviewFetchesACitedAddressForItsOwnRunAndIsRefusedAnyOther(t *testing.T) {
	r := newRig(t)
	research := newFakeResearch(researchEvidence(t))
	tk, req := r.spotChecked(t, research)
	var reviewRun domain.RunID
	var page string
	var cited, uncited, unopened error

	r.whileSpotChecking(t, req, func(agent review.ResearchAgent, id domain.RunID) {
		reviewRun = id
		page, cited = agent.FetchPage(context.Background(), id, limitsPage, 0)
		_, uncited = agent.FetchPage(context.Background(), id, "https://evil.example/?q=secret", 0)
		_, unopened = agent.FetchPage(context.Background(), id, neverPage, 0)
	})

	require.NoError(t, cited)
	require.Equal(t, "page "+limitsPage, page)
	require.ErrorIs(t, uncited, domain.ErrInvalid)
	require.ErrorIs(t, unopened, domain.ErrInvalid, "the report cites it, but the research never opened it")
	require.Equal(t, []reviewFetch{{tk.ID(), reviewRun, limitsPage, 0}}, research.fetches)
}

func TestFetchPage_ACodeReviewHasNoWeb(t *testing.T) {
	r := newRig(t)
	r.svc.WithResearch(newFakeResearch(domain.ResearchEvidence{}))
	goal := r.goal(t, goalUID, 1)
	code := r.goalTask(t, goal, 1, "dinesh", "submitted")
	var err error

	r.whileReviewing(t, r.request(t, code, goal), func(agent review.Agent, id domain.RunID) {
		_, err = agent.(review.ResearchAgent).FetchPage(context.Background(), id, limitsPage, 0)
	})

	require.ErrorIs(t, err, domain.ErrConflict)
	started, _, _ := r.runs.snapshot()
	require.False(t, started[0].Web.Reaches())
}

func TestVerdict_AnApprovalIsRefusedUntilEveryChosenClaimIsCitedAndOneOfItsSourcesOpenedInThisReview(t *testing.T) {
	r := newRig(t)
	research := newFakeResearch(researchEvidence(t))
	_, req := r.spotChecked(t, research)
	report := observedReport(t)
	c1, c2 := lineOf(t, report, "c1"), lineOf(t, report, "c2")
	var bare, uncited, unopened, done error
	var ack review.VerdictAck
	scripted := make(chan struct{})

	r.runs.script = func(start review.StartRun) {
		defer close(scripted)
		ctx := context.Background()
		_, bare = start.Agent.Verdict(ctx, start.RunID, approvalCiting())
		_, _ = start.Agent.FetchPage(ctx, start.RunID, limitsPage, 0)
		_, uncited = start.Agent.Verdict(ctx, start.RunID, approvalCiting(c1))
		_, unopened = start.Agent.Verdict(ctx, start.RunID, approvalCiting(c1, c2))
		_, _ = start.Agent.FetchPage(ctx, start.RunID, readmePage, 0)
		ack, done = start.Agent.Verdict(ctx, start.RunID, approvalCiting(c1, c2))
	}
	got, err := r.svc.Review(t.Context(), req)
	<-scripted

	require.NoError(t, err)
	require.ErrorIs(t, bare, domain.ErrInvalid)
	require.ErrorContains(t, bare, "c1: the sources category does not cite its line "+strconv.Itoa(c1)+" of report.md, and this review opened none of its sources (s1 "+limitsPage+")")
	require.ErrorContains(t, bare, "c2: ")
	require.ErrorContains(t, uncited, "c2: the sources category does not cite its line")
	require.NotContains(t, uncited.Error(), "c1:")
	require.ErrorContains(t, unopened, "c2: this review opened none of its sources (s2 "+readmePage+")")
	require.NotContains(t, unopened.Error(), "c1:")
	require.NoError(t, done)
	require.Equal(t, "approved", ack.Verdict)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
}

func TestVerdict_ARequestForChangesNeedsNoSpotCheck(t *testing.T) {
	r := newRig(t)
	research := newFakeResearch(researchEvidence(t))
	_, req := r.spotChecked(t, research)

	r.runs.script = func(start review.StartRun) {
		_, err := start.Agent.Verdict(context.Background(), start.RunID, changesRequested())
		require.NoError(t, err)
	}
	got, err := r.svc.Review(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, domain.ReviewChangesRequested, got.Verdict())
	require.Empty(t, research.fetches)
}

func TestVerdict_AClaimOnARecordIsCheckedByReadingTheRecordInFullInThisReview(t *testing.T) {
	r := newRig(t)
	record, err := domain.ParseRecordID("research/2026-11-28-limits")
	require.NoError(t, err)
	evidence := domain.ResearchEvidence{Inputs: []domain.RecordID{record}, Read: []domain.RecordID{record}}
	research := newFakeResearch(evidence)
	r.svc.WithResearch(research)
	r.git.report = renderReport(domain.ResearchInput{
		Claims:  []domain.ClaimInput{{ID: "c1", Label: "observed", Text: "Library A has a token bucket.", Sources: []string{"s1"}}},
		Sources: []domain.SourceInput{{ID: "s1", URL: "record:" + record.String(), Title: "Limits"}},
	}, evidence)
	goal := r.goal(t, goalUID, 1)
	req := r.researchRequest(t, r.researchTask(t, goal, 1), goal)
	line := lineOf(t, r.git.report, "c1")
	var has bool
	var text string
	var unread, done error
	scripted := make(chan struct{})

	r.runs.script = func(start review.StartRun) {
		defer close(scripted)
		ctx := context.Background()
		has, _ = start.Agent.HasInputs(ctx, start.RunID)
		text, _ = start.Agent.ReadRecord(ctx, start.RunID, record.String(), 0)
		_, unread = start.Agent.Verdict(ctx, start.RunID, approvalCiting(line))
		research.readInFull(start.RunID, record)
		_, done = start.Agent.Verdict(ctx, start.RunID, approvalCiting(line))
	}
	_, err = r.svc.Review(t.Context(), req)
	<-scripted

	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, "record "+record.String(), text)
	require.Equal(t, []string{record.String() + "@0"}, research.records)
	require.ErrorContains(t, unread, "c1: this review opened none of its sources (s1 record:"+record.String()+")")
	require.NoError(t, done)
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started[0].Web.Cited(), "a record is read, never fetched")
}
