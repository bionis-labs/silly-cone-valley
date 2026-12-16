package records_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	surveyID  = "research/2026-11-26-survey"
	reportID  = "research/2026-11-27-comparison"
	openedURL = "https://example.org/a/docs/limits"
	closedURL = "https://blog.example.net/benchmarks"
)

type recordingOpener struct {
	mu     sync.Mutex
	opened []string
	err    error
}

func (o *recordingOpener) Open(_ context.Context, address domain.WebAddress) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, address.String())
	return o.err
}

func (o *recordingOpener) addresses() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.opened...)
}

func comparisonBody(t *testing.T) string {
	t.Helper()
	web, err := domain.ParseWebAddress(openedURL)
	require.NoError(t, err)
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary: "Both fit; the first is simpler.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "Library A implements a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "single-source", Text: "Library B is about twice as fast.", Sources: []string{"s2"}},
			{ID: "c3", Label: "observed", Text: "The survey agrees.", Sources: []string{"s3"}},
		},
		Sources: []domain.SourceInput{
			{ID: "s1", URL: openedURL, Title: "Library A: limits"},
			{ID: "s2", URL: closedURL, Title: "A blog benchmark"},
			{ID: "s3", URL: "record:" + surveyID, Title: "The survey"},
		},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{Opened: []domain.WebAddress{web}, Inputs: []domain.RecordID{surveyID}, Read: []domain.RecordID{surveyID}})
	require.NoError(t, err)
	return domain.RenderResearch("Which library should the API use?", "Laurie", report)
}

func plantResearch(t *testing.T, r rig, id, body string) {
	t.Helper()
	r.v.plant(t, domain.RecordInput{
		ID: id, Type: "research", Title: "Comparison", Status: "accepted", Author: "laurie", Item: taskOneUUID, Run: runUUID,
		Created: "2026-11-27T12:00:00Z", Updated: "2026-11-27T12:00:00Z", Untrusted: "true", Body: body,
	})
}

func openerRig(t *testing.T, more ...func(*testing.T, rig)) (rig, *recordingOpener) {
	t.Helper()
	r := newRig(t)
	opener := &recordingOpener{}
	r.svc.WithOpener(opener)
	plantResearch(t, r, reportID, comparisonBody(t))
	for _, plant := range more {
		plant(t, r)
	}
	r.start(t)
	return r, opener
}

func TestGet_AResearchRecordListsItsSourcesWithTheOpenedFlagsOfTheFileInTheOrderOfTheFile(t *testing.T) {
	r, _ := openerRig(t)

	detail, err := r.svc.Get(t.Context(), reportID)

	require.NoError(t, err)
	require.Equal(t, []records.Source{
		{ID: "s1", URL: openedURL, Title: "Library A: limits", Opened: true},
		{ID: "s2", URL: closedURL, Title: "A blog benchmark", Opened: false},
		{ID: "s3", URL: "record:" + surveyID, Title: "The survey", Opened: true},
	}, detail.Sources, "the survey is not in the vault, so its source names no record to link")
}

func TestGet_ARecordSourceNamesTheRecordOnlyWhenTheCatalogueHoldsThatResearchRecord(t *testing.T) {
	held, _ := openerRig(t, func(t *testing.T, r rig) { plantResearch(t, r, surveyID, researchBody(t)) })
	asNote, _ := openerRig(t, func(t *testing.T, r rig) {
		r.v.plant(t, noteInput(surveyID, "Not research", "dinesh", "A note under the research folder.", morning))
	})

	withRecord, err := held.svc.Get(t.Context(), reportID)
	require.NoError(t, err)
	withNote, err := asNote.svc.Get(t.Context(), reportID)
	require.NoError(t, err)

	require.Equal(t, []string{"", "", surveyID}, []string{withRecord.Sources[0].Record, withRecord.Sources[1].Record, withRecord.Sources[2].Record})
	require.Equal(t, "", withNote.Sources[2].Record, "a note with the same id is not the research record the report cites")
}

func TestGet_ARecordThatIsNotAReportTheEngineWroteHasNoSources(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, noteInput("personas/dinesh/notes/20261127-110000-cache", "Cache", "dinesh", "- s1 (opened): "+openedURL+" Library A: limits", morning))
	plantResearch(t, r, reportID, strings.Replace(comparisonBody(t), "## Sources", "## Sources\n\n- s0 (opened): "+openedURL+" Hand written", 1))
	plantResearch(t, r, "research/2026-11-27-edited", "The owner rewrote this by hand.\n\n- s1 (opened): "+openedURL+" Library A: limits")
	r.start(t)

	for _, id := range []string{"personas/dinesh/notes/20261127-110000-cache", reportID, "research/2026-11-27-edited"} {
		detail, err := r.svc.Get(t.Context(), id)
		require.NoError(t, err, id)
		require.Empty(t, detail.Sources, id)
	}
}

func TestGet_ARecordSourceNamesNoRecordWhenTheResearchFileTheVaultHoldsCannotBeRead(t *testing.T) {
	r, _ := openerRig(t, func(t *testing.T, r rig) {
		path := domain.RecordID(surveyID).Path()
		r.v.mu.Lock()
		r.v.files[path] = domain.Record{}
		r.v.broken[path] = true
		r.v.mu.Unlock()
	})

	detail, err := r.svc.Get(t.Context(), reportID)

	require.NoError(t, err)
	require.Equal(t, "", detail.Sources[2].Record)
}

func TestGet_ANoteThatHoldsAValidReportIsNotAResearchRecordAndHasNoSources(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, noteInput("personas/dinesh/notes/20261127-110000-cache", "Cache", "dinesh", comparisonBody(t), morning))
	r.start(t)

	detail, err := r.svc.Get(t.Context(), "personas/dinesh/notes/20261127-110000-cache")

	require.NoError(t, err)
	require.Empty(t, detail.Sources)
}

func TestGet_AnUnreadableResearchRecordHasNoSources(t *testing.T) {
	r := newRig(t)
	r.v.mu.Lock()
	r.v.files[domain.RecordID(reportID).Path()] = domain.Record{}
	r.v.broken[domain.RecordID(reportID).Path()] = true
	r.v.raw[domain.RecordID(reportID).Path()] = comparisonBody(t)
	r.v.mu.Unlock()
	r.start(t)

	detail, err := r.svc.Get(t.Context(), reportID)

	require.NoError(t, err)
	require.False(t, detail.Record.Readable)
	require.Empty(t, detail.Sources)
}

func TestOpenLink_OpensAPlainHTTPSAddressAndNothingThatIsNotOne(t *testing.T) {
	r, opener := openerRig(t)

	require.NoError(t, r.svc.OpenLink(t.Context(), "https://docs.example.org/guide?x=1"))
	for _, raw := range []string{"http://example.org/", "javascript:alert(1)", "data:text/html,hi", "file:///etc/passwd", "https://localhost/", "https://127.0.0.1/", "https://user@example.org/", "https://exa mple.org/", ""} {
		require.ErrorIs(t, r.svc.OpenLink(t.Context(), raw), domain.ErrInvalid, raw)
	}

	require.Equal(t, []string{"https://docs.example.org/guide?x=1"}, opener.addresses())
}

func TestOpenSource_OpensTheHTTPSAddressOfTheNamedSourceWhetherOrNotTheResearcherOpenedItAndNothingElse(t *testing.T) {
	r, opener := openerRig(t)

	require.NoError(t, r.svc.OpenSource(t.Context(), reportID, "s1", ""))
	require.NoError(t, r.svc.OpenSource(t.Context(), reportID, "s2", ""))

	require.Equal(t, []string{openedURL, closedURL}, opener.addresses())
}

func TestOpenSource_AnExpectedHostMustBeTheHostOfTheAddressInTheFileOrNothingOpens(t *testing.T) {
	r, opener := openerRig(t)

	require.NoError(t, r.svc.OpenSource(t.Context(), reportID, "s1", "example.org"))
	require.NoError(t, r.svc.OpenSource(t.Context(), reportID, "s2", ""))
	for _, wrong := range []string{"example.net", "Example.org", "example.org.evil.example", "xample.org", " example.org", "https://example.org", "example.org/a"} {
		require.ErrorIs(t, r.svc.OpenSource(t.Context(), reportID, "s1", wrong), domain.ErrNotFound, wrong)
	}

	require.Equal(t, []string{openedURL, closedURL}, opener.addresses())
}

func TestOpenSource_AnythingThatIsNotAWebSourceOfTheRecordIsNotFoundAndTheOpenerIsNeverCalled(t *testing.T) {
	r, opener := openerRig(t, func(t *testing.T, r rig) {
		r.v.plant(t, noteInput("personas/dinesh/notes/20261127-110000-cache", "Cache", "dinesh", "- s1 (opened): "+openedURL+" Library A: limits", morning))
		plantResearch(t, r, "research/2026-11-27-edited", "The owner rewrote this by hand.")
		r.v.plant(t, noteInput("personas/dinesh/notes/20261127-110001-report", "Report", "dinesh", comparisonBody(t), morning))
	})
	cases := []struct{ name, record, source string }{
		{"a record source", reportID, "s3"},
		{"a note that holds a valid report", "personas/dinesh/notes/20261127-110001-report", "s1"},
		{"an id the record does not hold", reportID, "s9"},
		{"an empty id", reportID, ""},
		{"another case", reportID, "S1"},
		{"a space", reportID, " s1"},
		{"a longer id", reportID, "s10"},
		{"a record reference", reportID, "record:" + surveyID},
		{"the address itself", reportID, openedURL},
		{"a note", "personas/dinesh/notes/20261127-110000-cache", "s1"},
		{"a research file the owner rewrote", "research/2026-11-27-edited", "s1"},
	}

	for _, c := range cases {
		require.ErrorIs(t, r.svc.OpenSource(t.Context(), c.record, c.source, ""), domain.ErrNotFound, c.name)
	}

	require.Empty(t, opener.addresses())
}

func TestOpenSource_ARecordTheCatalogueDoesNotHoldIsNotFoundAndAnIDThatIsNotARecordIDIsInvalid(t *testing.T) {
	r, opener := openerRig(t)

	require.ErrorIs(t, r.svc.OpenSource(t.Context(), "research/2026-11-27-nothing-here", "s1", ""), domain.ErrNotFound)
	require.ErrorIs(t, r.svc.OpenSource(t.Context(), "../../etc/passwd", "s1", ""), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.OpenSource(t.Context(), "", "s1", ""), domain.ErrInvalid)
	require.Empty(t, opener.addresses())
}

func TestOpenSource_AHostileFileNeverOpensAnythingBecauseItDoesNotParseAsTheReportTheEngineWrote(t *testing.T) {
	hostile := []string{
		"file:///etc/passwd", "http://example.org/a", "javascript:alert(1)", "data:text/html,x", "https://127.0.0.1/a", "https://localhost/a", "https://user@example.org/a",
		"https://printer.local/a", "https://example.org:8443/a", "https://0x7f.1/a", "https://[::1]/a", "https://example.org/a*www.evil.example", "//evil.example/a",
	}
	for _, address := range hostile {
		r := newRig(t)
		opener := &recordingOpener{}
		r.svc.WithOpener(opener)
		plantResearch(t, r, reportID, strings.Replace(comparisonBody(t), openedURL, address, 1))
		r.start(t)

		detail, err := r.svc.Get(t.Context(), reportID)
		require.NoError(t, err, address)
		require.Empty(t, detail.Sources, address)
		require.ErrorIs(t, r.svc.OpenSource(t.Context(), reportID, "s1", ""), domain.ErrNotFound, address)
		require.Empty(t, opener.addresses(), address)
	}
}

func TestOpenSource_AnEngineWithNoBrowserAndABrowserThatFailsBothSayTheAddressCouldNotBeOpened(t *testing.T) {
	r := newRig(t)
	plantResearch(t, r, reportID, comparisonBody(t))
	r.start(t)
	require.ErrorIs(t, r.svc.OpenSource(t.Context(), reportID, "s1", ""), records.ErrCannotOpen)

	broken := errors.New("xdg-open is not installed")
	r.svc.WithOpener(&recordingOpener{err: broken})
	err := r.svc.OpenSource(t.Context(), reportID, "s1", "")

	require.ErrorIs(t, err, records.ErrCannotOpen)
	require.ErrorIs(t, err, broken)
}

func TestOpenSource_ACancelledRequestOpensNothing(t *testing.T) {
	r, opener := openerRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := r.svc.OpenSource(ctx, reportID, "s1", "")

	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, opener.addresses())
}
