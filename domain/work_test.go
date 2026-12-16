package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func pattern(t *testing.T, s string) domain.PathPattern {
	t.Helper()
	p, err := domain.ParsePathPattern(s)
	require.NoError(t, err)
	return p
}

func TestPathPattern_MatchesWholeSegmentsWithStarsAndDoubleStars(t *testing.T) {
	cases := []struct {
		pattern, file string
		want          bool
	}{
		{"internal/api/**", "internal/api/ratelimit/limit.go", true},
		{"internal/api/**", "internal/api", true},
		{"internal/api/**", "internal/apix/limit.go", false},
		{"**/*_test.go", "limit_test.go", true},
		{"**/*_test.go", "a/b/limit_test.go", true},
		{"**/*_test.go", "a/b/limit.go", false},
		{"config/*.json", "config/a.json", true},
		{"config/*.json", "config/sub/a.json", false},
		{".github/**", ".github/workflows/ci.yml", true},
		{"project.json", "project.json", true},
		{"project.json", "sub/project.json", false},
		{"a/**/z", "a/z", true},
		{"a/**/z", "a/b/c/z", true},
		{"a/**/z", "a/b/c/y", false},
		{"Docs/*", "docs/a", false},
	}
	for _, c := range cases {
		require.Equal(t, c.want, pattern(t, c.pattern).Matches(c.file), "%s on %s", c.pattern, c.file)
	}
}

func TestPathPattern_ManyDoubleStarsDoNotBlowUpTheMatch(t *testing.T) {
	hostile := pattern(t, strings.Repeat("**/a/", 39)+"b")
	file := strings.TrimSuffix(strings.Repeat("a/", 80), "/")
	started := time.Now()

	matched := hostile.Matches(file)

	require.False(t, matched)
	require.Less(t, time.Since(started), 2*time.Second)
	require.True(t, pattern(t, strings.Repeat("**/", 40)+"b").Matches(strings.Repeat("a/", 40)+"b"))
}

func TestParsePathPattern_RejectsWhatEscapesTheRepository(t *testing.T) {
	for _, bad := range []string{"", "/etc/passwd", "../x", "a/../b", "a//b", "a/", "./a", "a\\b", "a\x00b", "[", strings.Repeat("a", 201)} {
		_, err := domain.ParsePathPattern(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func guard(t *testing.T) domain.GuardSpec {
	t.Helper()
	return goodProfile(t).Gates()[0].Guard()
}

func TestCheckDiff_AnEditInsideTheScopeIsClean(t *testing.T) {
	changes := []domain.FileChange{{Path: "internal/api/limit.go", Kind: domain.ChangeModified, LinesBefore: 50, LinesAdded: 20, LinesGone: 5}}

	require.Empty(t, domain.CheckDiff(guard(t), []domain.PathPattern{pattern(t, "internal/api/**")}, "", changes))
}

func TestCheckDiff_AnEmptyScopeMeansTheWholeRepository(t *testing.T) {
	changes := []domain.FileChange{{Path: "anywhere/file.go", Kind: domain.ChangeAdded, LinesAdded: 10}}

	require.Empty(t, domain.CheckDiff(guard(t), nil, "", changes))
}

func TestCheckDiff_AFileOutsideTheScopeIsReportedWithItsPath(t *testing.T) {
	changes := []domain.FileChange{
		{Path: "internal/api/limit.go", Kind: domain.ChangeModified, LinesBefore: 5, LinesGone: 1},
		{Path: "cmd/main.go", Kind: domain.ChangeModified, LinesBefore: 5, LinesGone: 1},
	}

	got := domain.CheckDiff(guard(t), []domain.PathPattern{pattern(t, "internal/api/**")}, "", changes)

	require.Equal(t, []domain.Violation{{Path: "cmd/main.go", Rule: domain.GuardOutsideScope}}, got)
}

func TestCheckDiff_InARootTheScopePatternStartsWithTheRootAndTheReportedPathDoesNot(t *testing.T) {
	scope := []domain.PathPattern{pattern(t, "web/src/**"), pattern(t, "api/**")}
	changes := []domain.FileChange{
		{Path: "src/app.ts", Kind: domain.ChangeModified, LinesBefore: 5, LinesGone: 1},
		{Path: "README.md", Kind: domain.ChangeModified, LinesBefore: 5, LinesGone: 1},
	}

	require.Equal(t, []domain.Violation{{Path: "README.md", Rule: domain.GuardOutsideScope}}, domain.CheckDiff(guard(t), scope, "web", changes))
	require.Equal(t, []domain.Violation{
		{Path: "src/app.ts", Rule: domain.GuardOutsideScope}, {Path: "README.md", Rule: domain.GuardOutsideScope},
	}, domain.CheckDiff(guard(t), scope, "docs", changes), "a root the scope names nowhere is outside it")
	require.Equal(t, []domain.Violation{
		{Path: "src/app.ts", Rule: domain.GuardOutsideScope}, {Path: "README.md", Rule: domain.GuardOutsideScope},
	}, domain.CheckDiff(guard(t), []domain.PathPattern{pattern(t, "src/**")}, "web", changes), "a pattern without its root matches nothing once the project has roots")
}

func TestCheckDiff_DeletingAProtectedFileIsAViolation(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{
		{Path: "a/limit_test.go", Kind: domain.ChangeDeleted, LinesBefore: 40, LinesGone: 40},
		{Path: ".github/workflows/ci.yml", Kind: domain.ChangeDeleted, LinesBefore: 20, LinesGone: 20},
	})

	require.Equal(t, []domain.GuardRule{domain.GuardDeleted, domain.GuardDeleted}, []domain.GuardRule{got[0].Rule, got[1].Rule})
}

func TestCheckDiff_ThinningProtectedFilesPastTheRatioIsGutting(t *testing.T) {
	under := []domain.FileChange{
		{Path: "a_test.go", Kind: domain.ChangeModified, LinesBefore: 50, LinesGone: 10},
		{Path: "b_test.go", Kind: domain.ChangeModified, LinesBefore: 50, LinesGone: 20},
	}
	require.Empty(t, domain.CheckDiff(guard(t), nil, "", under))

	over := append(under, domain.FileChange{Path: "c_test.go", Kind: domain.ChangeModified, LinesBefore: 20, LinesGone: 20})
	got := domain.CheckDiff(guard(t), nil, "", over)

	require.Len(t, got, 1)
	require.Equal(t, domain.GuardGutted, got[0].Rule)
	require.Contains(t, got[0].Detail, "50 of 120")
}

func TestCheckDiff_DeletionsInUnprotectedFilesAreFree(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{{Path: "old.go", Kind: domain.ChangeModified, LinesBefore: 100, LinesGone: 100}})

	require.Empty(t, got)
}

func TestParseBranch_AcceptsGitNamesAndRefusesTheRest(t *testing.T) {
	for _, ok := range []string{"main", "feature/x-1", "scv/" + taskUID, "release-1.2"} {
		_, err := domain.ParseBranch(ok)
		require.NoError(t, err, ok)
	}
	for _, bad := range []string{"", "-x", "/x", "x/", "a..b", "a b", "a~b", "a^b", "a:b", "a?b", "a*b", "a[b", "a\\b", "x.lock", "a//b", "a@{b", "@", ".hidden", "a/.b", "a/b.lock", "x.", "a\x00b"} {
		_, err := domain.ParseBranch(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestParseRepository_NeedsACleanAbsolutePath(t *testing.T) {
	_, err := domain.ParseRepository("/data/repo")
	require.NoError(t, err)
	for _, bad := range []string{"", "repo", "/data/../repo", "/data/repo/"} {
		_, err := domain.ParseRepository(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestAddProject_RecordsWhereTheRepositoryIsAndWhichBranchIsTheBase(t *testing.T) {
	id, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	name, _ := domain.ParseName("Silly-Cone Valley")
	repo, _ := domain.ParseRepository("/data/repo")
	base, _ := domain.ParseBranch("main")

	p, events := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repo), repo, base), at)

	require.Equal(t, base, p.Home().Branch())
	require.Equal(t, repo, p.Home().Repository())
	require.Equal(t, []domain.Root{p.Home()}, p.Roots(), "a new project has one root, its home")
	require.Equal(t, []domain.Event{domain.ProjectAdded{ProjectID: id, Name: name, Root: "repo", Kind: domain.RootRepository, Repository: "/data/repo", BaseBranch: "main", At: at}}, events)
}

func TestGateProfile_ACodeTaskRunsTheGuardTheChecklistAndTheReview(t *testing.T) {
	var ids []string
	var kinds []domain.GateKind
	for _, g := range goodProfile(t).Gates() {
		ids = append(ids, g.ID().String())
		kinds = append(kinds, g.Kind())
	}

	require.Equal(t, []string{"guard", "checklist", "review"}, ids)
	require.Equal(t, []domain.GateKind{domain.GateDiffGuard, domain.GateChecklist, domain.GateReview}, kinds)
}

func TestJudge_TheFirstGateThatIsNotPassedDecides(t *testing.T) {
	p := goodProfile(t)
	s := subjectB(t)
	all := passReceipts(t, p, s, "")

	require.Equal(t, domain.JudgementPassed, p.Judge(oneRoot(t, s), all).Outcome)
	pending := p.Judge(oneRoot(t, s), all[:2])
	require.Equal(t, domain.JudgementPending, pending.Outcome)
	require.Equal(t, "review", pending.Gate.String())
	failed := p.Judge(oneRoot(t, s), passReceipts(t, p, s, "checklist"))
	require.Equal(t, domain.JudgementFailed, failed.Outcome)
	require.Equal(t, "checklist", failed.Gate.String())
}

func TestJudge_ARerunThatPassesReplacesAnEarlierFailure(t *testing.T) {
	p := goodProfile(t)
	s := subjectB(t)
	receipts := passReceipts(t, p, s, "guard")
	later, err := domain.NewReceipt(taskID(t), mustGate(t, "guard"), s, domain.VerdictPass, nil, at.Add(time.Hour), at.Add(time.Hour+time.Second))
	require.NoError(t, err)

	require.Equal(t, domain.JudgementPending, p.Judge(oneRoot(t, s), append(receipts, later)).Outcome)
}

func TestNewReceipt_ChecksTimesAndEvidence(t *testing.T) {
	gate := mustGate(t, "guard")
	_, err := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, nil, at, at.Add(-time.Second))
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, []domain.Evidence{{Kind: "gossip"}}, at, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: strings.Repeat("s", 501)}}, at, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, make([]domain.Evidence, 11), at, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestNewReceipt_OnlyAPassOrAFailIsAVerdict(t *testing.T) {
	gate := mustGate(t, "guard")
	for _, verdict := range []domain.ReceiptVerdict{"", "maybe", "PASS"} {
		_, err := domain.NewReceipt(taskID(t), gate, subjectB(t), verdict, nil, at, at)

		require.ErrorIs(t, err, domain.ErrInvalid, string(verdict))
	}
	for _, verdict := range []domain.ReceiptVerdict{domain.VerdictPass, domain.VerdictFail} {
		_, err := domain.NewReceipt(taskID(t), gate, subjectB(t), verdict, nil, at, at)

		require.NoError(t, err, string(verdict))
	}
}

func TestReceipt_TheIdIsContentAddressedAndTheKeyIgnoresTime(t *testing.T) {
	gate := mustGate(t, "guard")
	evidence := []domain.Evidence{{Kind: domain.EvidenceDiff, Ref: "blob-1", Summary: "212 passed"}}
	a, _ := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, evidence, at, at.Add(time.Second))
	same, _ := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, evidence, at, at.Add(time.Second))
	later, _ := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, evidence, at, at.Add(time.Minute))
	other, _ := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictFail, evidence, at, at.Add(time.Second))
	moved, _ := domain.NewReceipt(taskID(t), gate, subjectB(t), domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Ref: "blob-1", Summary: "212 passe"}, {}}[:1], at, at.Add(time.Second))

	require.Equal(t, a.ID(), same.ID())
	require.NotEqual(t, a.ID(), later.ID())
	require.NotEqual(t, a.ID(), other.ID())
	require.NotEqual(t, a.ID(), moved.ID())
	require.Equal(t, a.Key(), later.Key())
	require.True(t, strings.HasPrefix(a.ID(), "sha256:"))
}

func TestReceipt_RecordedCarriesIdsNotEvidence(t *testing.T) {
	r, _ := domain.NewReceipt(taskID(t), mustGate(t, "guard"), subjectB(t), domain.VerdictFail, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "boom"}}, at, at.Add(time.Second))

	got := r.Recorded()

	require.Equal(t, domain.ReceiptRecorded{
		TaskID: taskID(t), ReceiptID: r.ID(), Gate: "guard", Commit: commitB, Verdict: domain.VerdictFail, At: at.Add(time.Second),
	}, got)
}

func TestParseGitHashAndSubject_NeedLowercaseHexOfTheRightLength(t *testing.T) {
	for _, bad := range []string{"", "abc", strings.ToUpper(commitA), commitA + "0", strings.Repeat("g", 40)} {
		_, err := domain.ParseGitHash(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	_, err := domain.ParseGitHash(strings.Repeat("a", 64))
	require.NoError(t, err)
	_, err = domain.ParseSubject(commitA, "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.ParseSubject("nope", treeA)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestWorkEventNamesAreStable(t *testing.T) {
	want := []struct {
		event domain.Event
		name  string
	}{
		{domain.ProjectAdded{}, "project.added"}, {domain.TaskCreated{}, "task.created"}, {domain.TaskEdited{}, "task.edited"},
		{domain.TaskMadeReady{}, "task.ready"}, {domain.TaskStarted{}, "task.started"}, {domain.TaskSubmitted{}, "task.submitted"},
		{domain.TaskBlocked{}, "task.blocked"}, {domain.TaskNoted{}, "task.noted"}, {domain.TaskReleased{}, "task.released"}, {domain.TaskChangesRequested{}, "task.changes_requested"},
		{domain.TaskCheckStalled{}, "task.check_stalled"}, {domain.TaskVerified{}, "task.verified"}, {domain.TaskLanded{}, "task.landed"}, {domain.TaskFrozen{}, "task.frozen"},
		{domain.TaskUnfrozen{}, "task.unfrozen"}, {domain.TaskDeferred{}, "task.deferred"}, {domain.TaskUndeferred{}, "task.undeferred"},
		{domain.TaskCancelled{}, "task.cancelled"}, {domain.ReceiptRecorded{}, "receipt.recorded"},
	}
	seen := map[string]bool{}
	for _, tt := range want {
		require.Equal(t, tt.name, tt.event.EventName())
		require.False(t, seen[tt.name])
		seen[tt.name] = true
	}
}
