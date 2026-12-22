package shellnotify_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/shellnotify"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const secret = "SECRET-sk-live-123 rm -rf / /Users/alex/.ssh/id_rsa"

type engine struct {
	mu       sync.Mutex
	server   *httptest.Server
	needs    string
	prefs    string
	sessions int
	reads    int
	pulls    int
	paths    map[string]int
	valid    map[string]bool
	failing  bool
	unknown  bool
	life     time.Duration
	resync   bool
	events   chan struct{}
	commands []sentCommand
	refuse   int
	onPrefs  func()
}

type sentCommand struct {
	Body    string
	Origin  string
	Client  string
	Key     string
	Session string
}

func newEngine(t *testing.T) *engine {
	e := &engine{paths: map[string]int{}, valid: map[string]bool{}, needs: `{"as_of_seq":7,"needs":[]}`, prefs: `{"kinds":[],"disabled":[],"quiet":""}`, events: make(chan struct{}, 8)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/session", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.sessions++
		id := fmt.Sprintf("s%d", e.sessions)
		e.valid[id] = true
		e.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "scv_s", Value: id, Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	})
	serve := func(body func() string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("scv_s")
			e.mu.Lock()
			known := err == nil && e.valid[cookie.Value]
			if r.URL.Path == "/api/v1/snapshot/needs" {
				e.pulls++
			}
			failing := e.failing && r.URL.Path == "/api/v1/snapshot/needs"
			missing := e.unknown && r.URL.Path == "/api/v1/snapshot/needs"
			text := ""
			if known && !failing {
				text = body()
			}
			e.mu.Unlock()
			switch {
			case !known:
				http.Error(w, "no session", http.StatusUnauthorized)
			case missing:
				http.NotFound(w, r)
			case failing:
				http.Error(w, "broken", http.StatusInternalServerError)
			default:
				_, _ = w.Write([]byte(text))
			}
		}
	}
	mux.HandleFunc("GET /api/v1/snapshot/needs", serve(func() string { return e.needs }))
	mux.HandleFunc("POST /api/v1/commands", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("scv_s")
		body, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		known := err == nil && e.valid[cookie.Value]
		refuse := e.refuse
		if known {
			e.commands = append(e.commands, sentCommand{string(body), r.Header.Get("Origin"), r.Header.Get("X-SCV-Client"), r.Header.Get("Idempotency-Key"), cookie.Value})
		}
		e.mu.Unlock()
		switch {
		case !known:
			http.Error(w, "no session", http.StatusUnauthorized)
		case refuse != 0:
			http.Error(w, "refused", refuse)
		default:
			_, _ = w.Write([]byte(`{"accepted":true,"result":{}}`))
		}
	})
	mux.HandleFunc("GET /api/v1/snapshot/notify", serve(func() string {
		e.reads++
		if e.onPrefs != nil {
			e.onPrefs()
		}
		return e.prefs
	}))
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()
		e.mu.Lock()
		life, resync := e.life, e.resync
		e.mu.Unlock()
		if resync {
			_, _ = fmt.Fprint(w, "event: resync\ndata: {}\n\n")
			flusher.Flush()
			return
		}
		if life > 0 {
			select {
			case <-time.After(life):
			case <-r.Context().Done():
			}
			return
		}
		seq := 8
		for {
			select {
			case <-r.Context().Done():
				return
			case <-e.events:
				_, _ = fmt.Fprintf(w, "id: %d\nevent: goal.proposed\ndata: {}\n\n", seq)
				flusher.Flush()
				seq++
			}
		}
	})
	e.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.paths[r.URL.Path]++
		e.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(e.server.Close)
	return e
}

func (e *engine) set(needs, prefs string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if needs != "" {
		e.needs = needs
	}
	if prefs != "" {
		e.prefs = prefs
	}
	e.events <- struct{}{}
}

func (e *engine) setWithoutAnEvent(needs string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.needs = needs
}

func (e *engine) revoke() {
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.valid)
}

func (e *engine) breakNeeds(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failing = on
}

func (e *engine) address() string { return e.server.URL + "/#t=launch-token" }

type shell struct {
	mu     sync.Mutex
	posted []domain.Notice
	decide func(card string, action domain.NoticeAction)
}

func (s *shell) OnDecision(decide func(card string, action domain.NoticeAction)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decide = decide
}

func (s *shell) press(card string, action domain.NoticeAction) {
	s.mu.Lock()
	decide := s.decide
	s.mu.Unlock()
	decide(card, action)
}

func (s *shell) wired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decide != nil
}

func (s *shell) Post(notice domain.Notice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.posted = append(s.posted, notice)
	return nil
}

func (s *shell) notices() []domain.Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Notice(nil), s.posted...)
}

type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func run(t *testing.T, e *engine, s *shell, c *clock) { runStale(t, e, s, c, time.Hour) }

func runStale(t *testing.T, e *engine, s *shell, c *clock, stale time.Duration) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:       func(context.Context) (string, error) { return e.address(), nil },
		Shell:      s,
		Now:        c.now,
		Tick:       10 * time.Millisecond,
		RefreshGap: time.Millisecond,
		Stale:      stale,
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func goalsWith(state, _ string) string {
	var wire []string
	for _, need := range domain.NeedsOf(domain.NeedFacts{Goals: []domain.NeedGoalFact{{ID: "g1", State: state}}}) {
		wire = append(wire, fmt.Sprintf(`{"key":%q,"kind":%q,"detail":%q,"href":%q}`, need.Key, need.Kind, need.Detail, need.Href))
	}
	return `{"as_of_seq":7,"needs":[` + strings.Join(wire, ",") + `]}`
}

func (e *engine) cycles() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reads
}

func (e *engine) sessionCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sessions
}

func (e *engine) settle(t *testing.T) {
	t.Helper()
	eventually.Until(t, func() bool { return e.cycles() >= 3 }, 5*time.Second, 5*time.Millisecond)
}

func (e *engine) passed(t *testing.T, cycles int) {
	t.Helper()
	from := e.cycles()
	eventually.Until(t, func() bool { return e.cycles() >= from+cycles }, 5*time.Second, 5*time.Millisecond)
}

func start() (*shell, *clock) {
	return &shell{}, &clock{at: time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)}
}

func TestWatcher_ANeedThatArisesIsPostedOnceInPlainWordsWithItsDeepLink(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	run(t, e, s, c)
	e.settle(t)
	c.advance(time.Minute)

	e.set(goalsWith("proposed", secret), "")

	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
	c.advance(time.Minute)
	e.set(goalsWith("proposed", secret), "")
	e.passed(t, 5)
	got := s.notices()
	require.Len(t, got, 1, "the same need never notifies twice")
	require.Equal(t, domain.Notice{Title: "A plan needs you", Body: "A plan is ready for you to read.", Href: "#/goals/g1", Keys: []string{"goal:g1:plan"}}, got[0])
	require.NotContains(t, got[0].Title+got[0].Body+got[0].Href, "SECRET")
	require.NotContains(t, strings.ToLower(got[0].Body), "rm -rf")
}

func TestWatcher_ANeedThatAlreadyWaitedWhenTheShellStartedDoesNotNotify(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.needs = goalsWith("ready_to_ship", "x")
	run(t, e, s, c)

	e.passed(t, 8)

	require.Empty(t, s.notices())
}

func TestWatcher_AKindTheOwnerSwitchedOffIsNotPosted(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.prefs = `{"kinds":[],"disabled":["plan"],"quiet":""}`
	run(t, e, s, c)
	e.settle(t)
	c.advance(time.Minute)

	e.set(goalsWith("proposed", "x"), "")
	e.passed(t, 5)

	require.Empty(t, s.notices())
}

func TestWatcher_QuietHoursHoldTheNoticeAndTheEndOfThemPostsIt(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	c.at = time.Date(2026, 12, 3, 21, 0, 0, 0, time.Local)
	e.prefs = `{"kinds":[],"disabled":[],"quiet":"22:00-07:00"}`
	run(t, e, s, c)
	e.settle(t)
	c.advance(2 * time.Hour)

	e.set(goalsWith("proposed", "x"), "")
	e.passed(t, 5)
	require.Empty(t, s.notices(), "23:00 is inside the quiet hours")
	c.advance(8 * time.Hour)

	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
}

func TestWatcher_ALostEngineIsFoundAgainWithTheNewAddress(t *testing.T) {
	first, second := newEngine(t), newEngine(t)
	first.needs = goalsWith("proposed", "x")
	second.needs = goalsWith("proposed", "x")
	var mu sync.Mutex
	current := first
	s, c := start()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find: func(context.Context) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			return current.address(), nil
		},
		Shell: s, Now: c.now, Tick: 10 * time.Millisecond, RefreshGap: time.Millisecond, Stale: time.Hour,
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	first.settle(t)
	mu.Lock()
	current = second
	mu.Unlock()
	c.advance(time.Minute)

	first.server.CloseClientConnections()
	first.server.Close()

	eventually.Until(t, func() bool { return second.sessionCount() > 0 }, 10*time.Second, 20*time.Millisecond)
	second.passed(t, 5)
	require.Empty(t, s.notices(), "a need that waited before the engine was lost is not news")
}

func TestWatcher_AFailureAfterConnectingKeepsTheSessionInsteadOfOpeningOnePerRetry(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.breakNeeds(true)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:  func(context.Context) (string, error) { return e.address(), nil },
		Shell: s, Now: c.now, Tick: 5 * time.Millisecond, FirstRetry: 2 * time.Millisecond, LastRetry: 4 * time.Millisecond,
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	eventually.Until(t, func() bool { return e.needsReads() >= 15 }, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, 1, e.sessionCount(), "fifteen failed tries, one session")
}

func TestWatcher_ASessionTheEngineForgotIsReplacedOnceAndOnlyThen(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	run(t, e, s, c)
	e.settle(t)
	require.Equal(t, 1, e.sessionCount())

	e.revoke()

	eventually.Until(t, func() bool { return e.sessionCount() == 2 }, 10*time.Second, 5*time.Millisecond)
	e.passed(t, 5)
	require.Equal(t, 2, e.sessionCount())
}

func TestWatcher_AKindTheWatcherDoesNotKnowIsIgnoredNotFatal(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.prefs = `{"kinds":[],"disabled":["plan","from-the-future"],"quiet":""}`
	run(t, e, s, c)
	e.settle(t)
	c.advance(time.Minute)

	e.set(goalsWith("proposed", "x"), "")
	e.passed(t, 5)
	require.Empty(t, s.notices(), "plan is off")
	c.advance(time.Minute)
	e.set(goalsWith("ready_to_ship", "x"), "")

	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
}

func TestWatcher_TheChoicesAreReadOnTheTickAndNotOnEveryEvent(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:  func(context.Context) (string, error) { return e.address(), nil },
		Shell: s, Now: c.now, Tick: time.Hour, RefreshGap: time.Millisecond, Stale: time.Hour,
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	eventually.Until(t, func() bool { return e.cycles() == 1 }, 5*time.Second, 5*time.Millisecond)
	for range 4 {
		before := e.needsReads()
		c.advance(time.Second)
		e.set("", "")
		eventually.Until(t, func() bool { return e.needsReads() > before }, 5*time.Second, 5*time.Millisecond)
	}
	require.Equal(t, 1, e.cycles(), "events refresh the needs, the choices wait for the tick")
}

func TestWatcher_TheRefreshGapCountsFromTheMomentTheNeedsWereRead(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.onPrefs = func() { c.advance(time.Second) }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:  func(context.Context) (string, error) { return e.address(), nil },
		Shell: s, Now: c.now, Tick: time.Hour, RefreshGap: 500 * time.Millisecond, Stale: time.Hour,
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	eventually.Until(t, func() bool { return e.cycles() == 1 }, 5*time.Second, 5*time.Millisecond)
	before := e.needsReads()
	e.set("", "")
	eventually.Until(t, func() bool { return e.needsReads() > before }, 5*time.Second, 5*time.Millisecond)
}

func (e *engine) needsReads() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pulls
}

type lockedBuffer struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

func TestWatcher_ALogLineNeverCarriesTheLaunchTokenOrTheAddress(t *testing.T) {
	logged := &lockedBuffer{}
	s, c := start()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:  func(context.Context) (string, error) { return "http://127.0.0.1:1/#t=LAUNCH-TOKEN-VALUE", nil },
		Shell: s, Now: c.now, FirstRetry: time.Millisecond, LastRetry: time.Millisecond,
		Log: slog.New(slog.NewTextHandler(logged, nil)),
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	eventually.Until(t, func() bool { return strings.Contains(logged.String(), "lost the engine") }, 5*time.Second, 2*time.Millisecond)

	require.NotContains(t, logged.String(), "LAUNCH-TOKEN-VALUE")
	require.NotContains(t, logged.String(), "127.0.0.1")
}

func retryWaits(logged string) []string {
	var waits []string
	for line := range strings.SplitSeq(logged, "\n") {
		if !strings.Contains(line, "lost the engine") {
			continue
		}
		_, after, _ := strings.Cut(line, " in=")
		waits = append(waits, strings.Fields(after)[0])
	}
	return waits
}

func watchWithLog(t *testing.T, e *engine, steady time.Duration) *lockedBuffer {
	logged := &lockedBuffer{}
	s, c := start()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	w := &shellnotify.Watcher{
		Find:  func(context.Context) (string, error) { return e.address(), nil },
		Shell: s, Now: c.now, Tick: time.Hour,
		FirstRetry: 2 * time.Millisecond, LastRetry: 16 * time.Millisecond, Steady: steady,
		Log: slog.New(slog.NewTextHandler(logged, nil)),
	}
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return logged
}

func TestWatcher_TheWaitGrowsWhileSessionsAreShortAndGoesBackAfterOneThatLasted(t *testing.T) {
	short := newEngine(t)
	short.life = time.Millisecond
	shortLog := watchWithLog(t, short, time.Hour)
	eventually.Until(t, func() bool { return len(retryWaits(shortLog.String())) >= 5 }, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"2ms", "4ms", "8ms", "16ms", "16ms"}, retryWaits(shortLog.String())[:5])

	steady := newEngine(t)
	steady.life = 40 * time.Millisecond
	steadyLog := watchWithLog(t, steady, 20*time.Millisecond)
	eventually.Until(t, func() bool { return len(retryWaits(steadyLog.String())) >= 4 }, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"2ms", "2ms", "2ms", "2ms"}, retryWaits(steadyLog.String())[:4], "a session that lasted starts the wait over")
}

func TestWatcher_AResyncIsNotALostEngineAndDoesNotBackOff(t *testing.T) {
	e := newEngine(t)
	e.resync = true
	logged := watchWithLog(t, e, time.Hour)

	eventually.Until(t, func() bool { return strings.Count(logged.String(), "start from fresh snapshots") >= 3 }, 10*time.Second, 5*time.Millisecond)

	require.NotContains(t, logged.String(), "lost the engine")
	require.Equal(t, 1, e.sessionCount(), "and the session is kept")
}

func (e *engine) requested() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return maps.Clone(e.paths)
}

func TestWatcher_ReadsTheEnginesOneNeedsSnapshotAndNoOtherSnapshotOfTheInbox(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	run(t, e, s, c)
	e.settle(t)
	c.advance(time.Minute)
	e.set(goalsWith("proposed", "x"), "")
	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)

	for path := range e.requested() {
		require.Contains(t, []string{"/auth/session", "/api/v1/snapshot/needs", "/api/v1/snapshot/notify", "/api/v1/events"}, path)
	}
	require.Positive(t, e.needsReads())
}

func TestWatcher_AnEngineFromAnotherBuildThatDoesNotKnowTheNeedsSnapshotIsSaidOnceAndRetriedAtTheLongestWait(t *testing.T) {
	e := newEngine(t)
	e.unknown = true
	logged := watchWithLog(t, e, time.Hour)

	eventually.Until(t, func() bool { return e.needsReads() >= 4 }, 10*time.Second, 5*time.Millisecond)

	require.Equal(t, 1, strings.Count(logged.String(), "different builds"), logged.String())
	require.NotContains(t, logged.String(), "lost the engine")
	require.NotContains(t, logged.String(), "launch-token")
	require.Equal(t, 1, e.sessionCount(), "and the session is kept")
}

func TestWatcher_ANeedThatComesBackWithoutAnyEventIsPostedOnceTheStaleGapHasPassed(t *testing.T) {
	e := newEngine(t)
	s, c := start()
	e.needs = goalsWith("proposed", "x")
	runStale(t, e, s, c, time.Minute)
	e.settle(t)
	c.advance(time.Second)
	e.set(`{"as_of_seq":7,"needs":[]}`, "")
	e.passed(t, 3)

	e.setWithoutAnEvent(goalsWith("proposed", "x"))
	c.advance(30 * time.Second)
	e.passed(t, 5)
	require.Empty(t, s.notices(), "no event came, so a gap shorter than the stale one reads nothing")

	c.advance(31 * time.Second)

	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
	e.passed(t, 5)
	require.Len(t, s.notices(), 1)
	require.Equal(t, []string{"goal:g1:plan"}, s.notices()[0].Keys)
}
