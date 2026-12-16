package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	shellMark        = "shell=1"
	maxHrefLength    = 200
	approvalCategory = "scv-approval"
	cardKey          = "card"
)

var (
	routeHref     = regexp.MustCompile(`^#/[A-Za-z0-9/_.~%!*'()-]*$`)
	errNotBundle  = errors.New("notifications need the packaged app, this run is not one")
	errAwaitingOS = errors.New("notifications wait for the answer of the system to the permission request")
	errNotAllowed = errors.New("notifications are turned off for this app in System Settings")
)

type Shell interface {
	Focused() bool
	Post(notice domain.Notice) error
	OnDecision(decide func(card string, action domain.NoticeAction))
}

type service interface {
	RequestNotificationAuthorization() (bool, error)
	CheckNotificationAuthorization() (bool, error)
	SendNotification(options notifications.NotificationOptions) error
	SendNotificationWithActions(options notifications.NotificationOptions) error
	RegisterNotificationCategory(category notifications.NotificationCategory) error
}

func withShellMark(address string) string {
	base, fragment, hasFragment := strings.Cut(address, "#")
	if strings.Contains(base, "?") {
		base += "&" + shellMark
	} else {
		base += "?" + shellMark
	}
	if hasFragment {
		return base + "#" + fragment
	}
	return base
}

func deepLink(current, href string) (string, bool) {
	if len(href) > maxHrefLength || !routeHref.MatchString(href) {
		return "", false
	}
	base, _, _ := strings.Cut(current, "#")
	return base + href, true
}

func packaged() bool {
	if runtime.GOOS != "darwin" {
		return true
	}
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/")
}

const pendingFor = time.Minute

type poster struct {
	service service
	log     *slog.Logger
	now     func() time.Time
	probe   func()
	focused atomic.Bool
	asked   sync.WaitGroup

	sequence   atomic.Int64
	decide     atomic.Pointer[func(card string, action domain.NoticeAction)]
	mu         sync.Mutex
	allowed    bool
	registered bool
	asking     bool
	pending    *domain.Notice
	pendedAt   time.Time
	broken     error
}

func newPoster(service service, now func() time.Time, log *slog.Logger) *poster {
	p := &poster{service: service, now: now, log: log}
	if service == nil {
		p.broken = errNotBundle
	}
	p.focused.Store(true)
	return p
}

func (p *poster) Focused() bool {
	if p.probe != nil {
		p.probe()
	}
	return p.focused.Load()
}

func (p *poster) setFocused(on bool) { p.focused.Store(on) }

func (p *poster) disable(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.broken = fmt.Errorf("notifications are not available here: %w", err)
	p.pending = nil
}

func (p *poster) Post(notice domain.Notice) error {
	p.mu.Lock()
	if p.broken != nil {
		err := p.broken
		p.mu.Unlock()
		return err
	}
	if p.allowed {
		p.mu.Unlock()
		return p.send(notice)
	}
	p.pending, p.pendedAt = &notice, p.now()
	start := !p.asking
	p.asking = true
	p.mu.Unlock()
	if start {
		p.asked.Go(p.authorize)
	}
	return errAwaitingOS
}

func (p *poster) authorize() {
	ok, err := p.service.CheckNotificationAuthorization()
	if err == nil && !ok {
		ok, err = p.service.RequestNotificationAuthorization()
	}
	p.mu.Lock()
	p.allowed, p.asking = ok && err == nil, false
	pending, pendedAt := p.pending, p.pendedAt
	p.pending = nil
	allowed := p.allowed
	p.mu.Unlock()
	switch {
	case err != nil:
		p.log.Warn("desktop: could not get an answer about permission to notify", "error", err)
	case !allowed:
		p.log.Warn("desktop: " + errNotAllowed.Error())
	case pending == nil || p.focused.Load() || p.now().Sub(pendedAt) > pendingFor:
	default:
		if err := p.send(*pending); err != nil {
			p.log.Warn("desktop: a notification was not posted", "error", err)
		}
	}
}

type tolerantService struct {
	inner   startable
	started bool
	failed  func(error)
}

type startable interface {
	ServiceName() string
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
	ServiceShutdown() error
}

func (t *tolerantService) ServiceName() string { return t.inner.ServiceName() }

func (t *tolerantService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := t.inner.ServiceStartup(ctx, options); err != nil {
		t.failed(err)
		return nil
	}
	t.started = true
	return nil
}

func (t *tolerantService) ServiceShutdown() error {
	if !t.started {
		return nil
	}
	return t.inner.ServiceShutdown()
}

func (p *poster) OnDecision(decide func(card string, action domain.NoticeAction)) {
	p.decide.Store(&decide)
}

func (p *poster) decided(card string, action domain.NoticeAction) {
	if decide := p.decide.Load(); decide != nil {
		go (*decide)(card, action)
	}
}

func (p *poster) registerApproval() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.registered {
		return nil
	}
	actions := []notifications.NotificationAction{
		{ID: string(domain.NoticeApprove), Title: "Approve"},
		{ID: string(domain.NoticeDeny), Title: "Deny", Destructive: true},
	}
	if err := p.service.RegisterNotificationCategory(notifications.NotificationCategory{ID: approvalCategory, Actions: actions}); err != nil {
		return err
	}
	p.registered = true
	return nil
}

func (p *poster) send(notice domain.Notice) error {
	options := notifications.NotificationOptions{
		ID:    fmt.Sprintf("scv-%d", p.sequence.Add(1)),
		Title: notice.Title,
		Body:  notice.Body,
		Data:  map[string]any{"href": notice.Href},
	}
	post := p.service.SendNotification
	if len(notice.Actions()) > 0 {
		if err := p.registerApproval(); err != nil {
			p.log.Warn("desktop: the buttons of a notification could not be set up, it is posted without them", "error", err)
		} else {
			options.CategoryID, options.Data[cardKey] = approvalCategory, notice.Card
			post = p.service.SendNotificationWithActions
		}
	}
	if err := post(options); err != nil {
		return fmt.Errorf("desktop: post a notification: %w", err)
	}
	return nil
}

func hrefOfClick(result notifications.NotificationResult) (string, error) {
	if result.Error != nil {
		return "", result.Error
	}
	href, _ := result.Response.UserInfo["href"].(string)
	return href, nil
}

type Watch func(ctx context.Context, shell Shell)

func decisionOfClick(result notifications.NotificationResult) (string, domain.NoticeAction, bool) {
	if result.Error != nil {
		return "", "", false
	}
	action, err := domain.ParseNoticeAction(result.Response.ActionIdentifier)
	card, _ := result.Response.UserInfo[cardKey].(string)
	return card, action, err == nil && card != ""
}
