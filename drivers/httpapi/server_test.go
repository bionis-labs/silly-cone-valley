package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderfs"

	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
	"github.com/bionis-labs/silly-cone-valley/drivers/signalfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/finished"
	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
	"github.com/bionis-labs/silly-cone-valley/usecases/linecomments"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/owner"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
	"github.com/bionis-labs/silly-cone-valley/usecases/progress"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
	"github.com/bionis-labs/silly-cone-valley/usecases/snooze"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/suggestion"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
	"github.com/bionis-labs/silly-cone-valley/usecases/wrap"
)

const launchToken = "launch-token-for-tests"

type harness struct {
	pulls     *scriptedPulls
	watch     *pullwatch.Service
	finished  *finished.Tracker
	base      string
	origin    string
	client    *http.Client
	store     *memorydriver.Store
	rt        *stubRuntime
	source    *stubSource
	floor     *floorStubs
	ideas     *suggestion.Service
	vault     *recordsVault
	standup   *standupStub
	claude    *runtimecheck.Service
	probe     *stubInspector
	chain     *stubChain
	held      *activityProbe
	skills    *skillRig
	notes     *proposalNotes
	memory    *memory.Service
	asks      *asks.Service
	shares    *shares.Service
	shared    string
	saveDir   string
	uploadDir string
	home      string
	reads     *runReads
	keys      int

	phoneHome string
	phoneHost *phoneHostStub
	pair      *pairRig
	push      *pushRig
	clock     *snoozeClock
}

type approvalCards struct{ run *run.Service }

func (c approvalCards) CardOpen(ctx context.Context, id domain.ApprovalID) (bool, error) {
	_, open, err := c.run.OpenApproval(ctx, id)
	return open, err
}

type runReads struct {
	*memorydriver.Store
	listed atomic.Int64
}

func (r *runReads) Runs(ctx context.Context) (run.RunsSnapshot, error) {
	r.listed.Add(1)
	return r.Store.Runs(ctx)
}

func (r *runReads) LiveRuns(ctx context.Context) (run.RunsSnapshot, error) {
	r.listed.Add(1)
	return r.Store.LiveRuns(ctx)
}

type recordsSetup struct {
	plant     func(*recordsVault)
	opener    records.Opener
	knowledge bool
}

func start(t *testing.T) *harness {
	t.Helper()
	return startWithRecords(t, recordsSetup{})
}

func startWithRecords(t *testing.T, setup recordsSetup) *harness {
	t.Helper()
	store := memorydriver.NewStore()
	rosterSvc := roster.New(store, func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) })
	require.NoError(t, rosterSvc.Bootstrap(t.Context(), roster.TeamFull))
	ui := fstest.MapFS{"index.html": {Data: []byte("<h1>ui</h1>")}}
	rt := &stubRuntime{}
	footprintSvc := footprint.New(store, stubDisk{}, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "linux"})
	foldersHome := t.TempDir()
	pulls := &scriptedPulls{}
	watch := pullWatchForTests(pulls)
	finishedGoals := finished.New(time.Now)
	probe := &stubInspector{probe: domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "2.1.332 (Claude Code)", SignIn: domain.SignedIn}}
	claudeSvc := runtimecheck.New(probe, stubEnv{})
	chain := &stubChain{inner: store, expire: make(chan time.Time)}
	claudeSvc.Check(t.Context())
	t.Cleanup(claudeSvc.Close)
	reads := &runReads{Store: store}
	settingsSvc := settings.New(stubSettingsFacts, &memorySettings{})
	workspaces := stubWorkspaces{root: t.TempDir()}
	runSvc := run.New(reads, rt, workspaces, stubEnv{}).WithProvider(domain.RuntimeClaude, run.Provider{Gate: claudeSvc}).WithSettings(run.Settings{StartGap: time.Nanosecond, StopGrace: time.Second, Live: settingsSvc.Live})
	t.Cleanup(func() {
		rt.stopAll()
		runSvc.Wait()
	})

	taskSvc := task.New(store, stubRepositories{}, stubEnv{}).WithPersonas(store)
	source := &stubSource{}
	workSvc := work.New(store, source, &stubTaskRuns{}, stubEnv{})
	t.Cleanup(workSvc.Drain)
	stubs := newFloorStubs(store, taskSvc, workSvc, runSvc)
	held := &activityProbe{}
	rosterSvc.WithActivity(rosterActivity{runs: runSvc, goals: stubs.goals, store: store, probe: held})
	t.Cleanup(stubs.goals.Drain)

	proposalVault := &proposalNotes{}
	proposalSvc := proposals.New(store, proposalVault, stubEnv{})
	memorySvc := memory.New(noNotes{}, emptyLog{}, store, time.Now).WithProposer(proposalSvc)
	vault := newRecordsVault(t)
	if setup.plant != nil {
		setup.plant(vault)
	}
	recordsSvc := records.New(vault, recordsHistory{}, stubEnv{})
	if setup.opener != nil {
		recordsSvc.WithOpener(setup.opener)
	}
	t.Cleanup(recordsSvc.Close)
	recordsSvc.Start()
	<-recordsSvc.Ready()
	threadSvc := thread.New(chatRuns{Service: runSvc, workspaces: workspaces}, store, stubEnv{}).WithReader(runSvc, nil).WithRooms(stubRoomCards{}).WithAsks(stubAskCards{})
	roomSvc := room.New(store, store, stubRoomRuns{}, stubEnv{}).WithUsage(runSvc)
	t.Cleanup(roomSvc.Drain)
	ideas := suggestion.New(store, stubs.goals, stubEnv{})
	standups := &standupStub{}
	asksSvc := asks.New(store, stubEnv{}, askPlaces{}, askRecipients{runs: runSvc, threads: threadSvc})
	t.Cleanup(asksSvc.Drain)
	sharedHome := t.TempDir()
	saveDir := filepath.Join(t.TempDir(), "Downloads")
	uploadDir := t.TempDir()
	sharesSvc := shares.New(store, shareDisk{Store: sharefs.New(filepath.Join(t.TempDir(), "shared")), Folders: sharefs.Folders{}}, sharePlaces{folders: []string{sharedHome}}, stubEnv{}).WithDownloads(sharefs.Downloads{Dir: saveDir})

	skillRig := newSkillRig(t, rosterSvc)
	var knowledgeSvc *knowledge.Service
	if setup.knowledge {
		knowledgeSvc = knowledgeForTests(t)
	}

	guard := idempotency.New(store)
	events := feed.New(store)
	alwaysBlue := alwaysBlueForTests()
	confirmSvc := confirmations.New(store, guard, approvalCards{runSvc}, stubEnv{}).WithEvents(events)
	require.NoError(t, confirmSvc.Recover(t.Context()))
	t.Cleanup(confirmSvc.Drain)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	phoneHome := t.TempDir()
	phoneHost := &phoneHostStub{}
	phoneHost.set(phones.Host{Port: ln.Addr().(*net.TCPAddr).Port, Command: phoneCommand})
	phoneKeys := phones.New(sshfile.New(phoneHome), phoneHost)
	pair := newPairRig(phoneKeys)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	opts := httpapi.Options{Confirmations: confirmSvc, Phones: phoneKeys, Pairing: pair.service,
		Roster: rosterSvc, Run: runSvc, Runtimes: map[domain.RuntimeKind]httpapi.RuntimeSource{domain.RuntimeClaude: {Check: claudeSvc}}, Audit: audit.New(chain, chain), FirstRun: firstrun.New(store, time.Now), Owner: owner.New(store, time.Now), Task: taskSvc, Work: workSvc, Footprint: footprintSvc, Folders: folders.New(folderfs.New(), nil, foldersHome), Wrap: wrap.New(wrap.Sources{Events: store, Goals: stubs.goals, Receipts: taskSvc, Records: recordsSvc, Board: alwaysBlue}, func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) }), Settings: settingsSvc, Feed: events, Guard: guard,
		Goal: stubs.goals, Integrate: stubs.integrate, Schedule: stubs.schedule, Thread: threadSvc, Suggestions: ideas, Memory: memorySvc, Proposals: proposalSvc, Asks: asksSvc, Shares: sharesSvc, Uploads: sharefs.Uploads{Dir: uploadDir}, Progress: progress.New(store, askPlaces{}, time.Now), Records: recordsSvc, Knowledge: knowledgeSvc, Standup: standup.New(standups, standups, stubEnv{}), Room: roomSvc, AlwaysBlue: alwaysBlue, NotifyPrefs: notifyPrefsForTests(), Skills: skillRig.svc, Recheck: stubs.recheck, Update: updateForTests(), PullWatch: watch, Finished: finishedGoals,
		UI: fs.FS(ui), Token: launchToken, Logger: slog.New(slog.DiscardHandler),
	}
	opts.City = city.New(store, cityRepositories{}, folderfs.New(), time.Now).WithWork(store, nil)
	pushRig := newPushRig(phoneKeys, &opts)
	opts.Push = pushRig.service
	clock := &snoozeClock{now: time.Now()}
	var unfiltered func(context.Context) ([]domain.Need, error)
	opts.Snoozes = snooze.New(store, func(ctx context.Context) ([]domain.Need, error) { return unfiltered(ctx) }, domain.StandupOff, clock.Now)
	unfiltered = httpapi.UnfilteredNeedsOf(opts)
	signals := t.TempDir()
	opts.Schedules = schedules.New(store, signalfile.New(signals, filepath.Join(signals, "copies")), stubs.goals, system.New()).WithSignalsFolder(signals)
	opts.Search = chatsearch.New(store)
	opts.Comments = linecomments.New(store, taskSvc, workSvc, stubs.goals).WithPushes(land.New(store, nil, stubEnv{}))
	go func() { done <- httpapi.Serve(ctx, ln, opts) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	base := "http://" + ln.Addr().String()
	return &harness{pulls: pulls, watch: watch, finished: finishedGoals, reads: reads, home: foldersHome, base: base, origin: base, client: &http.Client{Jar: jar}, store: store, rt: rt, source: source, floor: stubs, ideas: ideas, vault: vault, standup: standups, claude: claudeSvc, probe: probe, chain: chain, held: held, skills: skillRig, notes: proposalVault, memory: memorySvc, asks: asksSvc, shares: sharesSvc, shared: sharedHome, saveDir: saveDir, uploadDir: uploadDir, phoneHome: phoneHome, phoneHost: phoneHost, pair: pair, push: pushRig, clock: clock}
}

func (h *harness) login(t *testing.T) {
	t.Helper()
	resp := h.do(t, http.MethodPost, "/auth/session", `{"token":"`+launchToken+`"}`, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func (h *harness) do(t *testing.T, method, path, body string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, h.base+path, strings.NewReader(body))
	require.NoError(t, err)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := h.client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func (h *harness) command(t *testing.T, key, body string) *http.Response {
	t.Helper()
	return h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{
		"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": key, "Content-Type": "application/json",
	})
}

type parked struct {
	Code         string `json:"code"`
	Confirmation struct {
		ID    string `json:"id"`
		Text  string `json:"text"`
		State string `json:"state"`
	} `json:"confirmation"`
}

func (h *harness) confirmed(t *testing.T, key, body string) *http.Response {
	t.Helper()
	resp := h.command(t, key, body)
	if resp.StatusCode != http.StatusAccepted {
		return resp
	}
	waiting := decode[parked](t, resp)
	require.Equal(t, "confirmation_required", waiting.Code)
	return h.command(t, key+"-allow", fmt.Sprintf(`{"type":"confirmation.decide","payload":{"confirmation_id":%q,"decision":"allow"}}`, waiting.Confirmation.ID))
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	require.NoError(t, json.UnmarshalRead(resp.Body, &v))
	return v
}

type snapshot struct {
	AsOfSeq  uint64 `json:"as_of_seq"`
	Personas []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"personas"`
}

func (h *harness) snapshot(t *testing.T) snapshot {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[snapshot](t, resp)
}

func TestHello_NeedsNoSession(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodGet, "/api/v1/hello", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[map[string]any](t, resp)
	require.Equal(t, httpapi.Protocol, got["protocol"])
}

func TestUI_IsServedWithoutASession(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodGet, "/", "", nil)
	body, _ := io.ReadAll(resp.Body)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, string(body), "<h1>ui</h1>")
	require.Contains(t, resp.Header.Get("Content-Security-Policy"), "default-src 'self'")
}

func TestSession_RequiredForTheAPI(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestSession_RejectsAWrongToken(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodPost, "/auth/session", `{"token":"nope"}`, nil)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestSession_CookieIsHttpOnlyAndStrict(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodPost, "/auth/session", `{"token":"`+launchToken+`"}`, nil)

	cookies := resp.Cookies()
	require.Len(t, cookies, 1)
	require.True(t, cookies[0].HttpOnly)
	require.Equal(t, http.SameSiteStrictMode, cookies[0].SameSite)
}

func TestHost_AnUnexpectedHostIsRefused(t *testing.T) {
	h := start(t)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.base+"/api/v1/hello", nil)
	require.NoError(t, err)
	req.Host = "evil.example"

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestSnapshot_ListsTheCastAtTheCurrentSequence(t *testing.T) {
	h := start(t)
	h.login(t)

	snap := h.snapshot(t)

	require.Len(t, snap.Personas, 15)
	require.EqualValues(t, 15, snap.AsOfSeq, "fifteen creations")
	require.Equal(t, "erlich", snap.Personas[0].ID)
}

func TestCommand_RenameChangesTheRosterOnce(t *testing.T) {
	h := start(t)
	h.login(t)
	body := `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`

	first := h.command(t, "key-1", body)
	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	replay := h.command(t, "key-1", body)
	require.Equal(t, http.StatusOK, replay.StatusCode)
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))

	snap := h.snapshot(t)
	require.EqualValues(t, 16, snap.AsOfSeq)
	require.Equal(t, "Rich", snap.Personas[1].Name)
}

func TestCommand_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)
	valid := `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`

	tests := []struct {
		name    string
		headers map[string]string
		body    string
		status  int
		code    string
		field   string
	}{
		{"missing client header", map[string]string{"Origin": h.origin, "Idempotency-Key": "k"}, valid, http.StatusForbidden, "forbidden", ""},
		{"foreign origin", map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"}, valid, http.StatusForbidden, "forbidden", ""},
		{"missing key", map[string]string{"Origin": h.origin, "X-SCV-Client": "1"}, valid, http.StatusBadRequest, "invalid", ""},
		{"empty name", map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k2"}, `{"type":"persona.rename","payload":{"persona_id":"richard","name":" "}}`, http.StatusBadRequest, "invalid", "name"},
		{"unknown persona", map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k3"}, `{"type":"persona.rename","payload":{"persona_id":"nobody","name":"Nobody"}}`, http.StatusNotFound, "not_found", ""},
		{"unknown type", map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k4"}, `{"type":"persona.explode","payload":{}}`, http.StatusBadRequest, "invalid", ""},
		{"unknown member", map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k5"}, `{"type":"persona.rename","payload":{"persona_id":"richard","name":"R","extra":1}}`, http.StatusBadRequest, "invalid", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := h.do(t, http.MethodPost, "/api/v1/commands", tt.body, tt.headers)

			require.Equal(t, tt.status, resp.StatusCode)
			got := decode[struct {
				Error struct {
					Code  string `json:"code"`
					Field string `json:"field"`
				} `json:"error"`
			}](t, resp)
			require.Equal(t, tt.code, got.Error.Code)
			require.Equal(t, tt.field, got.Error.Field)
		})
	}
	require.EqualValues(t, 15, h.snapshot(t).AsOfSeq)
}

func readEvent(t *testing.T, sc *bufio.Scanner) (name string, data string) {
	t.Helper()
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && name != "":
			return name, data
		}
	}
	t.Fatalf("stream ended early: %v", sc.Err())
	return "", ""
}

func TestEvents_ReplaysAfterTheSnapshotThenFollowsLive(t *testing.T) {
	h := start(t)
	h.login(t)
	resp := h.do(t, http.MethodGet, "/api/v1/events?after=14", "", nil)
	require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	sc := bufio.NewScanner(resp.Body)

	name, data := readEvent(t, sc)
	require.Equal(t, "persona.created", name)
	require.Contains(t, data, `"seq":15`)
	require.Contains(t, data, `"persona_id":"monica"`)

	require.Equal(t, http.StatusOK, h.command(t, "live-1", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`).StatusCode)
	name, data = readEvent(t, sc)
	require.Equal(t, "persona.updated", name)
	require.Contains(t, data, `"seq":16`)
	require.Contains(t, data, fmt.Sprintf(`"to":%q`, "Rich"))
}

func TestEvents_RejectsABadCursor(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/events?after=abc", "", nil)

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestEvents_LastEventIDWinsOverTheQueryCursor(t *testing.T) {
	h := start(t)
	h.login(t)
	resp := h.do(t, http.MethodGet, "/api/v1/events?after=0", "", map[string]string{"Last-Event-ID": "14"})
	sc := bufio.NewScanner(resp.Body)

	_, data := readEvent(t, sc)

	require.Contains(t, data, `"seq":15`)
}

func TestSession_TheOldestIsEvictedSoNewWindowsAlwaysConnect(t *testing.T) {
	h := start(t)
	first := &http.Client{}
	var firstCookie *http.Cookie
	for i := range 70 {
		resp := h.do(t, http.MethodPost, "/auth/session", `{"token":"`+launchToken+`"}`, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode, "login %d", i)
		if i == 0 {
			firstCookie = resp.Cookies()[0]
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.base+"/api/v1/snapshot/roster", nil)
	require.NoError(t, err)
	req.AddCookie(firstCookie)

	resp, err := first.Do(req)

	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	require.Equal(t, http.StatusOK, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil).StatusCode)
}

const cityCheckout = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"

type cityRepositories struct{ city.Repositories }

func (cityRepositories) HeadOf(context.Context, string) (domain.GitHash, error) {
	return domain.ParseGitHash(cityCheckout)
}

func (cityRepositories) Uncommitted(context.Context, string, domain.GitHash) ([]city.Change, error) {
	return nil, nil
}

func (cityRepositories) Committed(_ context.Context, _ string, _, head domain.GitHash) ([]city.Change, error) {
	if head.String() == cityCheckout {
		return nil, nil
	}
	return []city.Change{{Path: "internal/limit.go", Kind: domain.ChangeModified, Size: 12}}, nil
}
