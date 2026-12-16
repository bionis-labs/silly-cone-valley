package desktop

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestWithShellMark_AddsTheMarkBeforeTheFragmentAndKeepsTheToken(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:9245/?shell=1#t=abc", withShellMark("http://127.0.0.1:9245/#t=abc"))
	require.Equal(t, "http://127.0.0.1:9245/?shell=1", withShellMark("http://127.0.0.1:9245/"))
	require.Equal(t, "http://127.0.0.1:9245/?a=1&shell=1#t=abc", withShellMark("http://127.0.0.1:9245/?a=1#t=abc"))
}

func TestDeepLink_OpensOnlyARouteOfThePageOnTheCurrentAddress(t *testing.T) {
	current := "http://127.0.0.1:9245/?shell=1#t=abc"
	for href, want := range map[string]string{
		"#/inbox":       "http://127.0.0.1:9245/?shell=1#/inbox",
		"#/goals/g1":    "http://127.0.0.1:9245/?shell=1#/goals/g1",
		"#/rooms/r%201": "http://127.0.0.1:9245/?shell=1#/rooms/r%201",
	} {
		got, ok := deepLink(current, href)
		require.True(t, ok, href)
		require.Equal(t, want, got)
	}
	for _, href := range []string{
		"", "#", "inbox", "http://evil.example/", "//evil.example", "javascript:alert(1)", "#javascript:alert(1)",
		"#/inbox?x=1", "#/ inbox", "#/inbox\n", "#/inb<ox", "#/" + string(make([]byte, 300)),
	} {
		_, ok := deepLink(current, href)
		require.False(t, ok, "%q", href)
	}
}

func TestDeepLink_EveryLinkTheEnginesNeedsProduceIsOpenable(t *testing.T) {
	odd := "id with space/and slash+plus:é"
	needs := domain.NeedsOf(domain.NeedFacts{
		Approvals:       []domain.NeedApprovalFact{{ID: odd}},
		Goals:           []domain.NeedGoalFact{{ID: odd, State: "proposed"}, {ID: "g2", State: "ready_to_ship"}},
		Tasks:           []domain.NeedTaskFact{{ID: odd, Attention: "blocked"}, {ID: "t2", WaitingNeedsYou: true, Attempts: 1}},
		Rooms:           []domain.NeedRoomFact{{ID: odd, State: "escalated"}, {ID: "r2", State: "escalated", TaskID: "t2", Attempt: 1}},
		HireRoles:       []string{"tester"},
		BlockedRuntimes: []domain.RuntimeKind{domain.RuntimeClaude},
		Lane:            domain.NeedLaneFact{Paused: true, Reason: "usage_limit"},
	})
	require.NotEmpty(t, needs)
	for _, need := range needs {
		_, ok := deepLink("http://127.0.0.1:1/", need.Href)
		require.True(t, ok, "%s: %q", need.Key, need.Href)
	}
}

func TestPackaged_ATestBinaryOnAMacIsNotAnAppBundle(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only a Mac asks for a bundle")
	}
	require.False(t, packaged())
}

type fakeService struct {
	mu        sync.Mutex
	checked   int
	requested int
	sent      []notifications.NotificationOptions
	withKeys  []notifications.NotificationOptions
	registers []notifications.NotificationCategory
	refuseReg bool
	granted   bool
	prompt    chan bool
}

func (f *fakeService) CheckNotificationAuthorization() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked++
	return f.granted, nil
}

func (f *fakeService) RequestNotificationAuthorization() (bool, error) {
	f.mu.Lock()
	f.requested++
	prompt := f.prompt
	f.mu.Unlock()
	if prompt == nil {
		return false, nil
	}
	return <-prompt, nil
}

func (f *fakeService) SendNotification(options notifications.NotificationOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, options)
	return nil
}

func (f *fakeService) SendNotificationWithActions(options notifications.NotificationOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.withKeys = append(f.withKeys, options)
	return nil
}

func (f *fakeService) RegisterNotificationCategory(category notifications.NotificationCategory) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuseReg {
		return errors.New("category refused")
	}
	f.registers = append(f.registers, category)
	return nil
}

func (f *fakeService) setGranted(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.granted = on
}

func (f *fakeService) counts() (checked, requested, sent int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checked, f.requested, len(f.sent)
}

var plan = domain.Notice{Title: "A plan needs you", Body: "A plan is ready for you to read.", Href: "#/goals/g1"}

var (
	clockAt    = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	clockMu    sync.Mutex
	clockShift time.Duration
)

func fakeNow() time.Time {
	clockMu.Lock()
	defer clockMu.Unlock()
	return clockAt.Add(clockShift)
}

func shiftClock(d time.Duration) {
	clockMu.Lock()
	defer clockMu.Unlock()
	clockShift += d
}

func quietPoster(service service) *poster {
	clockMu.Lock()
	clockShift = 0
	clockMu.Unlock()
	p := newPoster(service, fakeNow, slog.New(slog.DiscardHandler))
	p.setFocused(false)
	return p
}

func TestPoster_APermissionPromptThatIsNeverAnsweredDoesNotBlockPostingFocusOrTheWatcher(t *testing.T) {
	service := &fakeService{prompt: make(chan bool)}
	p := quietPoster(service)
	t.Cleanup(func() {
		service.prompt <- false
		p.asked.Wait()
	})

	done := make(chan error)
	go func() { done <- p.Post(plan) }()

	select {
	case err := <-done:
		require.ErrorIs(t, err, errAwaitingOS)
	case <-time.After(5 * time.Second):
		t.Fatal("Post waited for the permission prompt")
	}
	focused := make(chan bool)
	go func() { focused <- p.Focused() }()
	select {
	case <-focused:
	case <-time.After(5 * time.Second):
		t.Fatal("Focused waited for the permission prompt")
	}
	eventually.Until(t, func() bool {
		_, requested, _ := service.counts()
		return requested == 1
	}, 5*time.Second, 5*time.Millisecond)
	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	checked, requested, _ := service.counts()
	require.Equal(t, 1, requested, "one prompt however many posts wait")
	require.Equal(t, 1, checked)
}

func TestPoster_TheNoticeThatCausedThePromptIsPostedWhenTheOwnerAllows(t *testing.T) {
	service := &fakeService{prompt: make(chan bool)}
	p := quietPoster(service)
	require.ErrorIs(t, p.Post(plan), errAwaitingOS)

	service.prompt <- true

	eventually.Until(t, func() bool {
		_, _, sent := service.counts()
		return sent == 1
	}, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, p.Post(plan), "once allowed, a post goes straight out")
	p.asked.Wait()
	service.mu.Lock()
	defer service.mu.Unlock()
	require.Len(t, service.sent, 2)
	require.Equal(t, map[string]any{"href": "#/goals/g1"}, service.sent[0].Data)
	require.Nil(t, service.sent[0].Sound, "no sound of our own: the system's default applies")
	require.NotEqual(t, service.sent[0].ID, service.sent[1].ID)
}

func TestPoster_ARefusalIsNotRememberedForTheWholeRunSoAllowingLaterInSystemSettingsWorks(t *testing.T) {
	service := &fakeService{}
	p := quietPoster(service)
	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	p.asked.Wait()
	_, _, sent := service.counts()
	require.Zero(t, sent)

	service.setGranted(true)
	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	p.asked.Wait()

	checked, _, sent := service.counts()
	require.Equal(t, 1, sent, "the notice that was waiting went out once the check found the permission")
	require.Equal(t, 2, checked)
	require.NoError(t, p.Post(plan))
}

func TestPoster_AnAppOutsideABundlePostsNothingAndSaysWhy(t *testing.T) {
	p := quietPoster(nil)

	require.ErrorIs(t, p.Post(plan), errNotBundle)
}

func TestPoster_FocusIsAFlagTheWatcherReadsWithoutTheMainThread(t *testing.T) {
	p := newPoster(&fakeService{}, fakeNow, slog.New(slog.DiscardHandler))
	require.True(t, p.Focused(), "a window that was just opened is in front until the system says otherwise")

	p.setFocused(false)
	p.mu.Lock()
	read := make(chan bool)
	go func() { read <- p.Focused() }()
	got := <-read
	p.mu.Unlock()

	require.False(t, got, "reading focus takes no lock the permission code could hold")
}

func TestFollowTo_EveryNewAddressTheWindowIsGivenCarriesTheShellMark(t *testing.T) {
	var current atomic.Value
	var shown []string

	followTo(&current, func(marked string) { shown = append(shown, marked) })("http://127.0.0.1:9245/#t=new")

	require.Equal(t, []string{"http://127.0.0.1:9245/?shell=1#t=new"}, shown)
	require.Equal(t, "http://127.0.0.1:9245/?shell=1#t=new", current.Load())
}

func TestWithShellMark_IsTheOnlyMarkAndTheDeepLinkKeepsIt(t *testing.T) {
	current := withShellMark("http://127.0.0.1:9245/#t=abc")

	target, ok := deepLink(current, "#/inbox")

	require.True(t, ok)
	require.Equal(t, "http://127.0.0.1:9245/?shell=1#/inbox", target)
}

type lockedLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

type timeoutService struct{ fakeService }

func (f *timeoutService) CheckNotificationAuthorization() (bool, error) {
	return false, errors.New("notification authorization timed out after 15s")
}

func TestPoster_ATimeoutIsNotReportedAsTheOwnerTurningNotificationsOff(t *testing.T) {
	logged := &lockedLog{}
	p := newPoster(&timeoutService{}, fakeNow, slog.New(slog.NewTextHandler(logged, nil)))
	p.setFocused(false)

	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	p.asked.Wait()

	require.Contains(t, logged.String(), "timed out")
	require.NotContains(t, logged.String(), "turned off")
}

func TestPoster_AnAnswerOfNoIsReportedAsNotAllowed(t *testing.T) {
	logged := &lockedLog{}
	p := newPoster(&fakeService{}, fakeNow, slog.New(slog.NewTextHandler(logged, nil)))
	p.setFocused(false)

	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	p.asked.Wait()

	require.Contains(t, logged.String(), "turned off for this app in System Settings")
}

func TestPoster_TheWaitingNoticeIsDroppedWhenTheWindowIsInFrontOrItIsOlderThanAMinute(t *testing.T) {
	front := &fakeService{prompt: make(chan bool)}
	p := quietPoster(front)
	require.ErrorIs(t, p.Post(plan), errAwaitingOS)
	p.setFocused(true)
	front.prompt <- true
	p.asked.Wait()
	_, _, sent := front.counts()
	require.Zero(t, sent, "the owner is looking at the window, nothing to announce")

	old := &fakeService{prompt: make(chan bool)}
	q := quietPoster(old)
	require.ErrorIs(t, q.Post(plan), errAwaitingOS)
	shiftClock(2 * time.Minute)
	old.prompt <- true
	q.asked.Wait()
	_, _, sent = old.counts()
	require.Zero(t, sent, "the prompt sat for two minutes, the news is stale")
}

type failingStartup struct{ shutdowns int }

func (f *failingStartup) ServiceName() string { return "failing" }

func (f *failingStartup) ServiceStartup(context.Context, application.ServiceOptions) error {
	return errors.New("no D-Bus session")
}

func (f *failingStartup) ServiceShutdown() error {
	f.shutdowns++
	return nil
}

func TestTolerantService_AServiceThatFailsToStartLeavesNoNotificationsAndDoesNotStopTheApp(t *testing.T) {
	p := quietPoster(&fakeService{})
	inner := &failingStartup{}
	service := &tolerantService{inner: inner, failed: p.disable}

	require.NoError(t, service.ServiceStartup(t.Context(), application.ServiceOptions{}), "the app goes on")
	require.NoError(t, service.ServiceShutdown())

	require.Zero(t, inner.shutdowns, "a service that never started is not shut down")
	require.Equal(t, "failing", service.ServiceName())
	err := p.Post(plan)
	require.ErrorContains(t, err, "notifications are not available here")
	require.ErrorContains(t, err, "no D-Bus session")
}

func TestPoster_FocusIsReadAgainFromTheWindowOnEveryAskWithoutWaitingForTheAnswer(t *testing.T) {
	p := quietPoster(&fakeService{})
	probes := 0
	release := make(chan struct{})
	p.probe = func() {
		probes++
		go func() {
			<-release
			p.setFocused(true)
		}()
	}

	require.False(t, p.Focused())
	require.False(t, p.Focused())
	require.Equal(t, 2, probes)
	close(release)
	eventually.Until(t, p.Focused, 5*time.Second, 5*time.Millisecond)
}

const approvalCard = "6f1c2f0e-3a55-4d0b-9f0e-0c1f2a3b4c5d"

var plainCard = domain.Notice{Title: "Needs your approval", Body: "Richard is waiting for your approval.", Href: "#/inbox", Card: approvalCard}

func TestPoster_APlainApprovalGoesOutWithApproveAndDenyAndItsCardInTheData(t *testing.T) {
	service := &fakeService{granted: true}
	p := quietPoster(service)
	p.allowed = true

	require.NoError(t, p.Post(plainCard))
	require.NoError(t, p.Post(plainCard))

	service.mu.Lock()
	defer service.mu.Unlock()
	require.Empty(t, service.sent, "no plain notification for a card with buttons")
	require.Len(t, service.registers, 1, "the category is registered once")
	require.Equal(t, notifications.NotificationCategory{ID: "scv-approval", Actions: []notifications.NotificationAction{
		{ID: "approve", Title: "Approve"},
		{ID: "deny", Title: "Deny", Destructive: true},
	}}, service.registers[0])
	require.Len(t, service.withKeys, 2)
	require.Equal(t, "scv-approval", service.withKeys[0].CategoryID)
	require.Equal(t, map[string]any{"href": "#/inbox", "card": approvalCard}, service.withKeys[0].Data)
	require.Equal(t, plainCard.Title, service.withKeys[0].Title)
	require.Equal(t, plainCard.Body, service.withKeys[0].Body)
}

func TestPoster_ANoticeWithNoCardGoesOutAsBeforeAndRegistersNothing(t *testing.T) {
	service := &fakeService{granted: true}
	p := quietPoster(service)
	p.allowed = true

	require.NoError(t, p.Post(plan))

	service.mu.Lock()
	defer service.mu.Unlock()
	require.Len(t, service.sent, 1)
	require.Empty(t, service.withKeys)
	require.Empty(t, service.registers)
	require.Empty(t, service.sent[0].CategoryID)
}

func TestPoster_IfTheButtonsCannotBeSetUpTheApprovalStillGoesOutAsAPlainNotification(t *testing.T) {
	service := &fakeService{granted: true, refuseReg: true}
	p := quietPoster(service)
	p.allowed = true

	require.NoError(t, p.Post(plainCard))

	service.mu.Lock()
	defer service.mu.Unlock()
	require.Len(t, service.sent, 1)
	require.Empty(t, service.withKeys)
	require.Equal(t, map[string]any{"href": "#/inbox"}, service.sent[0].Data)
}

func clicked(action string, info map[string]any) notifications.NotificationResult {
	return notifications.NotificationResult{Response: notifications.NotificationResponse{ActionIdentifier: action, UserInfo: info}}
}

func TestDecisionOfClick_OnlyOurTwoButtonsWithACardAreDecisions(t *testing.T) {
	info := map[string]any{"href": "#/inbox", "card": approvalCard}
	for action, want := range map[string]domain.NoticeAction{"approve": domain.NoticeApprove, "deny": domain.NoticeDeny} {
		card, got, ok := decisionOfClick(clicked(action, info))
		require.True(t, ok, action)
		require.Equal(t, want, got)
		require.Equal(t, approvalCard, card)
	}
	for name, result := range map[string]notifications.NotificationResult{
		"the body of the notification": clicked(notifications.DefaultActionIdentifier, info),
		"an action we never made":      clicked("always", info),
		"no card":                      clicked("approve", map[string]any{"href": "#/inbox"}),
		"a card that is not text":      clicked("approve", map[string]any{"card": 7}),
		"an error":                     {Error: errors.New("unreadable")},
	} {
		_, _, ok := decisionOfClick(result)
		require.False(t, ok, name)
	}
}

func TestPoster_ADecisionGoesToTheWatchersHandlerOffTheCallersThread(t *testing.T) {
	p := quietPoster(&fakeService{})
	got := make(chan string, 1)
	p.OnDecision(func(card string, action domain.NoticeAction) { got <- card + " " + string(action) })

	p.decided(approvalCard, domain.NoticeDeny)

	select {
	case line := <-got:
		require.Equal(t, approvalCard+" deny", line)
	case <-time.After(5 * time.Second):
		t.Fatal("the handler never ran")
	}
}

func TestPoster_ADecisionBeforeTheWatcherIsWiredIsDroppedWithoutPanicking(t *testing.T) {
	p := quietPoster(&fakeService{})

	require.NotPanics(t, func() { p.decided(approvalCard, domain.NoticeApprove) })
}
