package gate_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

func researchReportText(t *testing.T, opened ...string) string {
	t.Helper()
	input := domain.ResearchInput{
		Summary: "The token bucket is the simpler fit.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "single-source", Text: "Library A implements a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "inferred", Text: "A is enough for one hundred requests a minute.", From: []string{"c1"}},
		},
		Sources: []domain.SourceInput{{ID: "s1", URL: "https://example.org/a/docs/limits", Title: "Library A: limits"}},
	}
	var addresses []domain.WebAddress
	for _, raw := range opened {
		address, err := domain.ParseWebAddress(raw)
		require.NoError(t, err)
		addresses = append(addresses, address)
	}
	if len(addresses) > 0 {
		input.Claims[0].Label = "observed"
	}
	report, err := domain.ParseResearchReportFrom(input, domain.ResearchEvidence{Opened: addresses})
	require.NoError(t, err)
	return domain.RenderResearch("Which rate-limiting algorithm should the API use?", "Laurie", report)
}

func researchRig(t *testing.T, scope ...string) *rig {
	t.Helper()
	r := newRigOn(t, domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{}), scope)
	r.tree.files = map[string]fakeFile{domain.ResearchReportFile: {content: researchReportText(t)}}
	r.changed(domain.ResearchReportFile)
	return r
}

func TestRun_AResearchProfileChecksTheGuardTheChecklistAndTheReportInOrderAndStopsAtTheReview(t *testing.T) {
	r := researchRig(t)

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got))
	require.Equal(t, "2 claims and 1 sources checked", artifactOf(t, got).Evidence()[0].Summary)
	require.Equal(t, domain.EvidenceArtifact, artifactOf(t, got).Evidence()[0].Kind)
	require.Equal(t, domain.JudgementPending, r.profile.Judge(r.task.Delivery(), got).Outcome)
	require.Equal(t, "review", r.profile.Judge(r.task.Delivery(), got).Gate.String())
	require.Equal(t, []string{domain.ResearchReportFile}, r.tree.read)
}

func TestRun_AResearchTaskIgnoresAScopeBecauseItTouchesNoRepositoryPath(t *testing.T) {
	r := researchRig(t, "internal/**")

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got))
}

func TestRun_AResearchChangeThatTouchesAnyFileButTheReportFailsTheGuardAndStopsThere(t *testing.T) {
	r := researchRig(t)
	r.tree.files["notes.md"] = fakeFile{content: "# smuggled\n"}
	r.changed(domain.ResearchReportFile, "notes.md")

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:fail"}, gateIDs(got))
	require.Contains(t, got[0].Evidence()[0].Summary, "not_the_report notes.md: a research task may change only report.md")
	require.Empty(t, r.tree.listed)
}

func TestRun_TheResearchReportCheckFailsForAReportThatIsNotTheFileTheEngineWrites(t *testing.T) {
	good := researchReportText(t)
	for name, tt := range map[string]struct {
		files map[string]fakeFile
		want  string
	}{
		"no report":         {map[string]fakeFile{}, "report.md is not in the commit"},
		"a symlink":         {map[string]fakeFile{domain.ResearchReportFile: {content: "x", kind: gate.EntrySymlink}}, "is not a regular file"},
		"a folder":          {map[string]fakeFile{domain.ResearchReportFile: {kind: gate.EntryFolder}}, "is not a regular file"},
		"an empty file":     {map[string]fakeFile{domain.ResearchReportFile: {content: ""}}, "is not the report the engine writes"},
		"a forged claim":    {map[string]fakeFile{domain.ResearchReportFile: {content: strings.Replace(good, "## Sources", "- c3 (observed: s1): forged.\n\n## Sources", 1)}}, "is not the report the engine writes"},
		"a trailing break":  {map[string]fakeFile{domain.ResearchReportFile: {content: good + "\n"}}, "is not the report the engine writes"},
		"an oversize file":  {map[string]fakeFile{domain.ResearchReportFile: {content: strings.Repeat("x", domain.MaxResearchMarkdownBytes+1)}}, "is larger than"},
		"plain markdown":    {map[string]fakeFile{domain.ResearchReportFile: {content: "# My notes\n\nSome claims.\n"}}, "is not the report the engine writes"},
		"a wiki link added": {map[string]fakeFile{domain.ResearchReportFile: {content: strings.Replace(good, "## Summary", "[[secrets]]\n\n## Summary", 1)}}, "is not the report the engine writes"},
	} {
		t.Run(name, func(t *testing.T) {
			r := researchRig(t)
			r.tree.files = tt.files

			got, err := r.svc.Run(t.Context(), r.job())

			require.NoError(t, err)
			require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:fail"}, gateIDs(got))
			require.Contains(t, artifactOf(t, got).Evidence()[0].Summary, tt.want)
			require.Equal(t, domain.JudgementFailed, r.profile.Judge(r.task.Delivery(), got).Outcome)
		})
	}
}

func TestRun_TheReportCheckJudgesTheFormatAndNotTheWordsSoAnyValidRenderPasses(t *testing.T) {
	r := researchRig(t)
	r.tree.files[domain.ResearchReportFile] = fakeFile{content: strings.Replace(researchReportText(t), "Library A implements", "Library A also implements", 1)}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictPass, artifactOf(t, got).Verdict(), "whether a source says what a claim says is the reviewer's job")
}

type fakeFacts struct {
	evidence domain.ResearchEvidence
	err      error
	asked    []domain.TaskID
}

func (f *fakeFacts) Evidence(_ context.Context, task domain.Task) (domain.ResearchEvidence, error) {
	f.asked = append(f.asked, task.ID())
	return f.evidence, f.err
}

func openedPage(t *testing.T, raw string) []domain.WebAddress {
	t.Helper()
	address, err := domain.ParseWebAddress(raw)
	require.NoError(t, err)
	return []domain.WebAddress{address}
}

func TestRun_AWebFlagMustMatchTheEnginesRecordOfTheTasksFetchesInBothDirections(t *testing.T) {
	const page = "https://example.org/a/docs/limits"
	for name, tt := range map[string]struct {
		fileOpened bool
		facts      []domain.WebAddress
		want       string
	}{
		"opened and fetched":       {true, openedPage(t, page), ""},
		"not opened, not fetched":  {false, nil, ""},
		"opened, never fetched":    {true, nil, "source s1 is marked opened, and the engine has no record that a run of this task opened " + page},
		"opened, another fetched":  {true, openedPage(t, "https://example.org/a/docs/limits/"), "source s1 is marked opened, and the engine has no record that a run of this task opened " + page},
		"not opened, but fetched":  {false, openedPage(t, page), "source s1 is marked not opened, and the engine's record says a run of this task opened " + page},
		"not opened, fetched case": {false, openedPage(t, "https://EXAMPLE.org/a/docs/limits"), "source s1 is marked not opened, and the engine's record says a run of this task opened " + page},
	} {
		r := researchRig(t)
		var opened []string
		if tt.fileOpened {
			opened = []string{page}
		}
		r.tree.files[domain.ResearchReportFile] = fakeFile{content: researchReportText(t, opened...)}
		facts := &fakeFacts{evidence: domain.ResearchEvidence{Opened: tt.facts}}
		r.svc.WithFacts(facts)

		got, err := r.svc.Run(t.Context(), r.job())

		require.NoError(t, err, name)
		receipt := artifactOf(t, got)
		require.Equal(t, []domain.TaskID{r.task.ID()}, facts.asked, name)
		if tt.want == "" {
			require.Equal(t, domain.VerdictPass, receipt.Verdict(), name)
			continue
		}
		require.Equal(t, domain.VerdictFail, receipt.Verdict(), name)
		require.Equal(t, tt.want, receipt.Evidence()[0].Summary, name)
	}
}

func TestRun_WithNoFactsAnOpenedFlagFailsTheCheck(t *testing.T) {
	r := researchRig(t)
	r.tree.files[domain.ResearchReportFile] = fakeFile{content: researchReportText(t, "https://example.org/a/docs/limits")}
	require.Contains(t, r.tree.files[domain.ResearchReportFile].content, "(opened)", "the fixture really marks a source as opened")

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictFail, artifactOf(t, got).Verdict())
}

func TestRun_FactsThatCannotBeReadAreAnErrorAndNotAVerdict(t *testing.T) {
	r := researchRig(t)
	r.svc.WithFacts(&fakeFacts{err: errors.New("the history is gone")})

	_, err := r.svc.Run(t.Context(), r.job())

	require.ErrorContains(t, err, "the history is gone")
}

func researchReportWithRecord(t *testing.T) string {
	t.Helper()
	const record = domain.RecordID("research/2026-11-28-survey-limiters")
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary: "The survey settles it.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "The token bucket is the simpler fit.", Sources: []string{"s1"}},
			{ID: "c2", Label: "inferred", Text: "So the bucket is enough.", From: []string{"c1"}},
		},
		Sources: []domain.SourceInput{{ID: "s1", URL: "record:" + record.String(), Title: "The limiter survey"}},
	}, domain.ResearchEvidence{Inputs: []domain.RecordID{record}, Read: []domain.RecordID{record}})
	require.NoError(t, err)
	return domain.RenderResearch("Which rate-limiting algorithm should the API use?", "Laurie", report)
}

func TestRun_ARecordFlagThatSaysOpenedMustBeBackedByAReadInFull(t *testing.T) {
	const record = domain.RecordID("research/2026-11-28-survey-limiters")
	for name, tt := range map[string]struct {
		read []domain.RecordID
		want string
	}{
		"opened and read in full":  {[]domain.RecordID{record}, ""},
		"opened, never read":       {nil, "source s1 is marked opened, and the engine has no record that a run of this task opened record:" + record.String()},
		"opened, another was read": {[]domain.RecordID{"research/2026-11-28-other"}, "source s1 is marked opened, and the engine has no record that a run of this task opened record:" + record.String()},
	} {
		r := researchRig(t)
		r.tree.files[domain.ResearchReportFile] = fakeFile{content: researchReportWithRecord(t)}
		require.Contains(t, r.tree.files[domain.ResearchReportFile].content, "(opened): record:research/")
		r.svc.WithFacts(&fakeFacts{evidence: domain.ResearchEvidence{Inputs: []domain.RecordID{record}, Read: tt.read}})

		got, err := r.svc.Run(t.Context(), r.job())

		require.NoError(t, err, name)
		if tt.want == "" {
			require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got), name)
			require.Equal(t, "2 claims and 1 sources checked", artifactOf(t, got).Evidence()[0].Summary)
			continue
		}
		require.Equal(t, domain.VerdictFail, artifactOf(t, got).Verdict(), name)
		require.Equal(t, tt.want, artifactOf(t, got).Evidence()[0].Summary, name)
	}
}

func TestRun_ARecordSourceMarkedNotOpenedPassesEvenWhenTheTaskReadItInFullBecauseAReadCanLandAfterTheReport(t *testing.T) {
	const record = domain.RecordID("research/2026-11-28-survey-limiters")
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary:   "The survey settles it.",
		Claims:    []domain.ClaimInput{{ID: "c1", Label: "single-source", Text: "The token bucket is the simpler fit.", Sources: []string{"s1"}}},
		Sources:   []domain.SourceInput{{ID: "s1", URL: "record:" + record.String(), Title: "The limiter survey"}},
		Checklist: nil,
	}, domain.ResearchEvidence{Inputs: []domain.RecordID{record}})
	require.NoError(t, err)
	r := researchRig(t)
	r.tree.files[domain.ResearchReportFile] = fakeFile{content: domain.RenderResearch("Which rate-limiting algorithm should the API use?", "Laurie", report)}
	require.Contains(t, r.tree.files[domain.ResearchReportFile].content, "(not opened): record:research/")
	r.svc.WithFacts(&fakeFacts{evidence: domain.ResearchEvidence{Inputs: []domain.RecordID{record}, Read: []domain.RecordID{record}}})

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictPass, artifactOf(t, got).Verdict(), "an understated record flag costs no attempt: a records_read can complete after the report read its facts")
}

func TestRun_AReadFailureOfTheReportIsAnErrorAndNotAVerdictSoTheCheckIsTriedAgain(t *testing.T) {
	broken := errors.New("git is gone")
	for name, break_ := range map[string]func(*fakeTree){
		"listing":  func(f *fakeTree) { f.listErr = broken },
		"contents": func(f *fakeTree) { f.contentsErr = broken },
	} {
		r := researchRig(t)
		break_(r.tree)

		_, err := r.svc.Run(t.Context(), r.job())

		require.ErrorIs(t, err, broken, name)
	}
}

func TestRun_ATreeTooLargeToListFailsTheResearchCheckWithAVerdictAndNeverStallsIt(t *testing.T) {
	r := researchRig(t)
	r.tree.listErr = gate.ErrTreeTooLarge

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictFail, artifactOf(t, got).Verdict())
	require.Contains(t, artifactOf(t, got).Evidence()[0].Summary, "too large to list")
}
