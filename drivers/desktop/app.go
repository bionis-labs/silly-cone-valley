package desktop

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	windowWidth  = 1100
	windowHeight = 720
	instanceID   = "com.bionislabs.scv"
)

type Options struct {
	Name    string
	Connect func(ctx context.Context) (string, error)
	Follow  func(ctx context.Context, current string, show func(url string))
	Watch   Watch
	Quit    func()
	Logger  *slog.Logger
}

func Run(opts Options) error {
	var window atomic.Pointer[application.WebviewWindow]
	var shown atomic.Pointer[panel]
	var current atomic.Value
	following, stopFollowing := context.WithCancel(context.Background())
	defer stopFollowing()
	followed := make(chan struct{})
	alerting := newAlerting(opts.Logger)
	app := application.New(application.Options{
		Name:        opts.Name,
		Description: "A company of AI personas on your machine",
		Logger:      opts.Logger,
		Services:    alerting.services,
		OnShutdown: func() {
			stopFollowing()
			<-followed
			opts.Quit()
		},
		Mac: application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               instanceID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { showPanel(&shown) },
		},
	})

	url, err := opts.Connect(context.Background())
	if err != nil {
		return fmt.Errorf("desktop: connect: %w", err)
	}
	current.Store(withShellMark(url))
	window.Store(app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            opts.Name,
		Width:            windowWidth,
		Height:           windowHeight,
		BackgroundColour: application.NewRGB(7, 11, 20),
		URL:              withShellMark(url),
		EnableFileDrop:   true,
		Mac: application.MacWindow{
			WindowClass:        application.MacWindowClassPanel,
			PanelPreferences:   application.MacPanelPreferences{NonActivating: true},
			CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace | application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	}))
	summoned := &panel{app: app, window: window.Load(), logger: opts.Logger}
	shown.Store(summoned)
	window.Load().RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		summoned.hide()
		e.Cancel()
	})
	window.Load().OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { summoned.show() })
	bindSummon(app, summoned, opts.Logger)
	addTray(app, summoned)
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { summoned.show() })
	go func() {
		defer close(followed)
		opts.Follow(following, url, followTo(&current, func(marked string) {
			application.InvokeAsync(func() { window.Load().SetURL(marked) })
		}))
	}()
	alerting.attach(&window, &current, func() { showPanel(&shown) })
	if opts.Watch != nil {
		go opts.Watch(following, alerting.alerts)
	}

	if err := app.Run(); err != nil {
		return fmt.Errorf("desktop: run: %w", err)
	}
	return nil
}

func showPanel(shown *atomic.Pointer[panel]) {
	if p := shown.Load(); p != nil {
		p.show()
	}
}

func followTo(current *atomic.Value, setURL func(marked string)) func(next string) {
	return func(next string) {
		marked := withShellMark(next)
		current.Store(marked)
		setURL(marked)
	}
}
