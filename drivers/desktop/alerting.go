package desktop

import (
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type alerting struct {
	alerts   *poster
	native   *notifications.NotificationService
	services []application.Service
	log      *slog.Logger
}

func newAlerting(log *slog.Logger) *alerting {
	a := &alerting{log: log}
	if !packaged() {
		a.alerts = newPoster(nil, time.Now, log)
		return a
	}
	a.native = notifications.New()
	a.alerts = newPoster(a.native, time.Now, log)
	a.services = []application.Service{application.NewService(&tolerantService{inner: a.native, failed: func(err error) {
		log.Warn("desktop: the notification service did not start, there will be no notifications", "error", err)
		a.alerts.disable(err)
	}})}
	return a
}

func (a *alerting) attach(window *atomic.Pointer[application.WebviewWindow], current *atomic.Value, bringToFront func()) {
	a.alerts.probe = func() {
		application.InvokeAsync(func() { a.alerts.setFocused(window.Load().IsFocused()) })
	}
	window.Load().OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { a.alerts.probe() })
	window.Load().OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { a.alerts.probe() })
	if a.native == nil {
		return
	}
	a.native.OnNotificationResponse(func(result notifications.NotificationResult) {
		if card, action, ok := decisionOfClick(result); ok {
			a.alerts.decided(card, action)
			return
		}
		href, err := hrefOfClick(result)
		if err != nil {
			a.log.Warn("desktop: a notification answer could not be read", "error", err)
		}
		here, _ := current.Load().(string)
		target, ok := deepLink(here, href)
		application.InvokeAsync(func() {
			if ok {
				window.Load().SetURL(target)
			}
			bringToFront()
		})
	})
}
