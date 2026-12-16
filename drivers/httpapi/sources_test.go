package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	reportRecord = "research/2026-11-27-comparison"
	surveyRecord = "research/2026-11-26-survey"
	webOpened    = "https://example.org/a/docs/limits"
	webClosed    = "https://blog.example.net/benchmarks"
)

type sourceOpener struct {
	mu     sync.Mutex
	opened []string
	err    error
}

func (o *sourceOpener) Open(_ context.Context, address domain.WebAddress) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, address.String())
	return o.err
}

func (o *sourceOpener) addresses() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.opened)
}

func comparisonReport(t *testing.T) string {
	t.Helper()
	web, err := domain.ParseWebAddress(webOpened)
	require.NoError(t, err)
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary: "Both fit; the first is simpler.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "Library A implements a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "single-source", Text: "Library B is about twice as fast.", Sources: []string{"s2"}},
			{ID: "c3", Label: "observed", Text: "The survey agrees.", Sources: []string{"s3"}},
		},
		Sources: []domain.SourceInput{
			{ID: "s1", URL: webOpened, Title: "Library A: limits"},
			{ID: "s2", URL: webClosed, Title: "A blog benchmark"},
			{ID: "s3", URL: "record:" + surveyRecord, Title: "The survey"},
		},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{Opened: []domain.WebAddress{web}, Inputs: []domain.RecordID{surveyRecord}, Read: []domain.RecordID{surveyRecord}})
	require.NoError(t, err)
	return domain.RenderResearch("Which library should the API use?", "Laurie", report)
}

func plantReport(t *testing.T, v *recordsVault, id, body string) {
	t.Helper()
	stamp := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: id, Type: "research", Title: "Comparison", Status: "accepted", Author: "laurie", Item: "11111111-1111-4111-8111-111111111111", Run: "none",
		Untrusted: "true", Created: stamp, Updated: stamp, Body: body,
	})
	require.NoError(t, err)
	v.files[record.ID().Path()] = records.Found{ID: record.ID(), Path: record.ID().Path(), Record: record}
}

func startWithReport(t *testing.T, opener *sourceOpener) *harness {
	t.Helper()
	h := startWithRecords(t, recordsSetup{opener: opener, plant: func(v *recordsVault) {
		plantReport(t, v, reportRecord, comparisonReport(t))
		plantReport(t, v, "research/2026-11-27-edited", "The owner rewrote this by hand.")
		plantReport(t, v, surveyRecord, comparisonReport(t))
	}})
	h.login(t)
	return h
}

type sourcesShape struct {
	Record struct {
		Untrusted bool `json:"untrusted"`
		Readable  bool `json:"readable"`
	} `json:"record"`
	Sources []struct {
		ID     string `json:"id"`
		URL    string `json:"url"`
		Title  string `json:"title"`
		Opened bool   `json:"opened"`
		Record string `json:"record"`
	} `json:"sources"`
}

func (h *harness) openSource(t *testing.T, key, record, source string) *http.Response {
	t.Helper()
	return h.command(t, key, `{"type":"record.open_source","payload":{"record_id":"`+record+`","source_id":"`+source+`"}}`)
}

func TestRecordSources_AResearchRecordCarriesItsSourcesWithTheOpenedFlagsAndEveryOtherRecordAnEmptyList(t *testing.T) {
	h := startWithReport(t, &sourceOpener{})

	report := decode[sourcesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/"+reportRecord, "", nil))
	note := h.do(t, http.MethodGet, "/api/v1/snapshot/record/personas/dinesh/notes/20261127-093000-rate-limit", "", nil)
	unreadable := decode[sourcesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/research/2026-11-26-typo", "", nil))
	edited := h.do(t, http.MethodGet, "/api/v1/snapshot/record/research/2026-11-27-edited", "", nil)

	require.True(t, report.Record.Untrusted)
	require.Len(t, report.Sources, 3)
	require.Equal(t, "s1", report.Sources[0].ID)
	require.Equal(t, webOpened, report.Sources[0].URL)
	require.Equal(t, "Library A: limits", report.Sources[0].Title)
	require.True(t, report.Sources[0].Opened)
	require.Equal(t, webClosed, report.Sources[1].URL)
	require.False(t, report.Sources[1].Opened)
	require.Equal(t, "record:"+surveyRecord, report.Sources[2].URL)
	require.True(t, report.Sources[2].Opened)
	require.Equal(t, []string{"", "", surveyRecord}, []string{report.Sources[0].Record, report.Sources[1].Record, report.Sources[2].Record}, "only a record source that the vault holds names a record")
	for name, resp := range map[string]*http.Response{"a note": note, "an edited research file": edited} {
		raw := decode[map[string]any](t, resp)
		require.Equal(t, []any{}, raw["sources"], name+" has an empty list and never null")
	}
	require.False(t, unreadable.Record.Readable)
	require.True(t, unreadable.Record.Untrusted)
	require.Empty(t, unreadable.Sources)
}

func TestRecordOpenSource_OpensTheAddressOfTheSourceInTheBrowserThroughTheOpenerAndAnswersAccepted(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)

	resp := h.openSource(t, "open-1", reportRecord, "s2")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, map[string]any{"accepted": true, "result": map[string]any{}}, decode[map[string]any](t, resp))
	require.Equal(t, []string{webClosed}, opener.addresses())
}

func TestRecordOpenSource_AnExpectedHostIsKeptToTheHostOfTheFile(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)
	command := func(key, host string) *http.Response {
		return h.command(t, key, `{"type":"record.open_source","payload":{"record_id":"`+reportRecord+`","source_id":"s1","expect_host":"`+host+`"}}`)
	}

	require.Equal(t, http.StatusOK, command("host-ok", "example.org").StatusCode)
	require.Equal(t, "not_found", h.code(t, command("host-bad", "example.org.evil.example"), http.StatusNotFound))
	require.Equal(t, "not_found", h.code(t, command("host-url", "https://example.org"), http.StatusNotFound))

	require.Equal(t, []string{webOpened}, opener.addresses())
}

func TestRecordOpenSource_ARepeatedKeyOpensTheBrowserOnce(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)

	first := h.openSource(t, "open-same", reportRecord, "s1")
	again := h.openSource(t, "open-same", reportRecord, "s1")

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", again.Header.Get("Idempotent-Replayed"))
	require.Equal(t, []string{webOpened}, opener.addresses())
}

func TestRecordOpenSource_EveryRefusalLeavesTheBrowserClosed(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)
	cases := []struct {
		name, record, source, code string
		status                     int
	}{
		{"a record source", reportRecord, "s3", "not_found", http.StatusNotFound},
		{"a source the record does not hold", reportRecord, "s9", "not_found", http.StatusNotFound},
		{"an empty source id", reportRecord, "", "not_found", http.StatusNotFound},
		{"the address in place of the id", reportRecord, webOpened, "not_found", http.StatusNotFound},
		{"a note", "personas/dinesh/notes/20261127-093000-rate-limit", "s1", "not_found", http.StatusNotFound},
		{"a research file the owner rewrote", "research/2026-11-27-edited", "s1", "not_found", http.StatusNotFound},
		{"an unreadable research file", "research/2026-11-26-typo", "s1", "not_found", http.StatusNotFound},
		{"a record the catalogue does not hold", "research/2026-11-27-nothing", "s1", "not_found", http.StatusNotFound},
		{"an id that climbs out of the vault", "../../etc/passwd", "s1", "invalid", http.StatusBadRequest},
		{"an empty record id", "", "s1", "invalid", http.StatusBadRequest},
	}

	for i, c := range cases {
		resp := h.openSource(t, "refuse-"+string(rune('a'+i)), c.record, c.source)

		require.Equal(t, c.code, h.code(t, resp, c.status), c.name)
	}

	require.Empty(t, opener.addresses())
}

func TestRecordOpenSource_ThePayloadHasNoRoomForAnAddress(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)

	for i, body := range []string{
		`{"type":"record.open_source","payload":{"record_id":"` + reportRecord + `","source_id":"s1","url":"https://evil.example/"}}`,
		`{"type":"record.open_source","payload":{"record_id":"` + reportRecord + `","source_id":"s1","address":"https://evil.example/"}}`,
		`{"type":"record.open_source","payload":{"record_id":"` + reportRecord + `","source_id":7}}`,
		`{"type":"record.open_source","payload":{"source_id":"s1"}}`,
		`{"type":"record.open_source","payload":[]}`,
	} {
		resp := h.command(t, "payload-"+string(rune('a'+i)), body)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	}
	require.Empty(t, opener.addresses())
}

func TestRecordOpenSource_ABrowserThatCannotOpenIsAConflictWithASentenceAndNoInternals(t *testing.T) {
	opener := &sourceOpener{err: errors.New("opener: xdg-open is not installed: exec: not found in /usr/local/secret/bin")}
	h := startWithReport(t, opener)

	resp := h.openSource(t, "no-browser", reportRecord, "s1")
	raw := decode[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}](t, resp)

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	require.Equal(t, "open_unavailable", raw.Error.Code)
	require.Equal(t, "the address could not be opened in your browser", raw.Error.Message)
	require.False(t, strings.Contains(raw.Error.Message, "xdg"))
}

func TestRecordOpenSource_AnEngineWithNoOpenerSaysTheSame(t *testing.T) {
	h := startWithRecords(t, recordsSetup{plant: func(v *recordsVault) { plantReport(t, v, reportRecord, comparisonReport(t)) }})
	h.login(t)

	require.Equal(t, "open_unavailable", h.code(t, h.openSource(t, "none", reportRecord, "s1"), http.StatusConflict))
}

func TestRecordOpenSource_NeedsTheSessionAndTheSameOrigin(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithRecords(t, recordsSetup{opener: opener, plant: func(v *recordsVault) { plantReport(t, v, reportRecord, comparisonReport(t)) }})
	body := `{"type":"record.open_source","payload":{"record_id":"` + reportRecord + `","source_id":"s1"}}`

	require.Equal(t, http.StatusUnauthorized, h.command(t, "anon", body).StatusCode)
	h.login(t)
	foreign := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "x", "Content-Type": "application/json"})

	require.NotEqual(t, http.StatusOK, foreign.StatusCode)
	require.Empty(t, opener.addresses())
}

func TestRecordOpenSource_TheHelloNamesTheCommand(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.True(t, slices.Contains(got, "record.open_source"))
}

func TestLinkOpen_SendsAPlainHTTPSAddressToTheBrowserAndRefusesEveryOtherAddress(t *testing.T) {
	opener := &sourceOpener{}
	h := startWithReport(t, opener)
	open := func(key, url string) *http.Response {
		return h.command(t, key, `{"type":"link.open","payload":{"url":"`+url+`"}}`)
	}

	require.Equal(t, http.StatusOK, open("link-ok", "https://pkg.go.dev/net/http#Client").StatusCode)
	for i, url := range []string{"http://example.org/", "javascript:alert(1)", "data:text/html,hi", "file:///etc/passwd", "https://user@example.org/", "https://127.0.0.1/", "https://localhost/", "https://example.org:8443/", ""} {
		require.Equal(t, "invalid", h.code(t, open("link-bad-"+string(rune('a'+i)), url), http.StatusBadRequest), url)
	}
	require.Equal(t, http.StatusBadRequest, h.command(t, "link-shape", `{"type":"link.open","payload":{"url":7}}`).StatusCode)

	require.Equal(t, []string{"https://pkg.go.dev/net/http"}, opener.addresses(), "the fragment is dropped, as for every web address the engine handles")
}
