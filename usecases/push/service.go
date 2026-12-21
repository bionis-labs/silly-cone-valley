package push

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	Interval               = 3 * time.Second
	AndroidApp             = "com.bionislabs.scvmobile"
	MaxRegistrations       = 16
	MaxServiceAccountBytes = 64 << 10
	sendLimit              = 15 * time.Second
	maxTokenBytes          = 4096
	maxLabelBytes          = 256
	testTitle              = "Test push"
	testBody               = "Push to phone works."
)

type Registration struct {
	Token  string
	Remote string
	Phone  string
	At     time.Time
}

type State struct {
	Enabled       bool
	Settings      *domain.FirebaseSettings
	Registrations []Registration
}

type Store interface {
	Load(ctx context.Context) (State, error)
	Save(ctx context.Context, state State) error
	ReadServiceAccount(ctx context.Context) (domain.ServiceAccount, bool, error)
	WriteServiceAccount(ctx context.Context, data []byte) error
}

type Sender interface {
	Send(ctx context.Context, message domain.PushMessage) error
}

type Prefs interface {
	Get(ctx context.Context) (domain.NotifyPrefs, error)
}

type Paired interface {
	Paired(ctx context.Context) ([]domain.PairedPhone, error)
}

type Deps struct {
	Needs  func(ctx context.Context) ([]domain.Need, error)
	Prefs  Prefs
	Paired Paired
	Store  Store
	Sender Sender
	Now    func() time.Time
	After  func(time.Duration) <-chan time.Time
	Log    *slog.Logger
	Every  time.Duration
}

type Snapshot struct {
	Enabled   bool
	ProjectID string
	HasKey    bool
	Phones    int
	Settings  *domain.FirebaseSettings
}

type Service struct {
	deps     Deps
	write    sync.Mutex
	look     sync.Mutex
	notifier *domain.Notifier
	failure  string
}

func New(deps Deps) *Service {
	if deps.Log == nil {
		deps.Log = slog.New(slog.DiscardHandler)
	}
	deps.Every = cmp.Or(deps.Every, Interval)
	return &Service{deps: deps}
}

func (s *Service) Run(ctx context.Context) {
	for {
		s.Look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.deps.After(s.deps.Every):
		}
	}
}

func (s *Service) Look(ctx context.Context) {
	s.look.Lock()
	defer s.look.Unlock()
	state, ready := s.ready(ctx)
	if !ready {
		s.notifier = nil
		return
	}
	notice, announced := s.step(ctx)
	if !announced {
		return
	}
	targets, err := s.targets(ctx, state)
	if err != nil {
		s.complain(ctx, "push: the paired phones could not be read", err)
		return
	}
	s.deliver(ctx, targets, func(r Registration) domain.PushMessage {
		return domain.PushMessage{Token: r.Token, Title: notice.Title, Body: notice.Body, Href: notice.Href, Remote: r.Remote}
	})
}

func (s *Service) ready(ctx context.Context) (State, bool) {
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		s.complain(ctx, "push: the push file could not be read", err)
		return State{}, false
	}
	if !state.Enabled || len(state.Registrations) == 0 {
		return State{}, false
	}
	if _, found, err := s.deps.Store.ReadServiceAccount(ctx); err != nil || !found {
		return State{}, false
	}
	return state, true
}

func (s *Service) step(ctx context.Context) (domain.Notice, bool) {
	needs, err := s.deps.Needs(ctx)
	if err != nil {
		s.complain(ctx, "push: the needs could not be read", err)
		return domain.Notice{}, false
	}
	prefs, err := s.deps.Prefs.Get(ctx)
	if err != nil {
		s.complain(ctx, "push: the notification choices could not be read", err)
		return domain.Notice{}, false
	}
	s.failure = ""
	if s.notifier == nil {
		s.notifier = domain.NewNotifier()
	}
	return s.notifier.Step(s.deps.Now(), needs, prefs)
}

func (s *Service) complain(ctx context.Context, what string, err error) {
	if line := what + err.Error(); line != s.failure {
		s.failure = line
		s.deps.Log.WarnContext(ctx, what, "error", err)
	}
}

func (s *Service) targets(ctx context.Context, state State) ([]Registration, error) {
	paired, err := s.deps.Paired.Paired(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(state.Registrations), func(r Registration) bool {
		return !slices.ContainsFunc(paired, func(p domain.PairedPhone) bool { return p.Fingerprint == r.Phone })
	}), nil
}

type delivery struct {
	sent   int
	failed int
	gone   []string
}

func (s *Service) deliver(ctx context.Context, targets []Registration, build func(Registration) domain.PushMessage) delivery {
	var out delivery
	for _, target := range targets {
		attempt, cancel := context.WithTimeout(ctx, sendLimit)
		err := s.deps.Sender.Send(attempt, build(target))
		cancel()
		switch {
		case err == nil:
			out.sent++
		case errors.Is(err, domain.ErrPushTokenGone):
			out.gone = append(out.gone, target.Token)
		default:
			out.failed++
			s.deps.Log.WarnContext(ctx, "push: a message could not be sent", "error", err)
		}
	}
	s.forget(ctx, out)
	return out
}

func (s *Service) forget(ctx context.Context, out delivery) {
	if len(out.gone) == 0 {
		return
	}
	if out.sent == 0 {
		s.deps.Log.WarnContext(ctx, "push: no message could be delivered and some tokens were reported gone, which points at the Firebase project, so every registration is kept")
		return
	}
	s.write.Lock()
	defer s.write.Unlock()
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		s.deps.Log.WarnContext(ctx, "push: the tokens that are gone could not be dropped", "error", err)
		return
	}
	state.Registrations = slices.DeleteFunc(state.Registrations, func(r Registration) bool { return slices.Contains(out.gone, r.Token) })
	if err := s.deps.Store.Save(ctx, state); err != nil {
		s.deps.Log.WarnContext(ctx, "push: the tokens that are gone could not be dropped", "error", err)
	}
}

func (s *Service) update(ctx context.Context, change func(*State) error) error {
	s.write.Lock()
	defer s.write.Unlock()
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return fmt.Errorf("push: read: %w", err)
	}
	if err := change(&state); err != nil {
		return err
	}
	if err := s.deps.Store.Save(ctx, state); err != nil {
		return fmt.Errorf("push: save: %w", err)
	}
	return nil
}

func (s *Service) SetEnabled(ctx context.Context, enabled bool) error {
	return s.update(ctx, func(state *State) error {
		state.Enabled = enabled
		return nil
	})
}

func refusal(reason string) error { return &domain.ConflictError{Reason: reason} }

func (s *Service) SetServiceAccount(ctx context.Context, data []byte) error {
	account, err := parseAccount(data)
	if err != nil {
		return err
	}
	s.write.Lock()
	defer s.write.Unlock()
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return fmt.Errorf("push: read: %w", err)
	}
	if state.Settings != nil && state.Settings.ProjectID != account.ProjectID {
		return refusal(fmt.Sprintf("The key is for the project %s, the app settings are for %s.", account.ProjectID, state.Settings.ProjectID))
	}
	if err := s.deps.Store.WriteServiceAccount(ctx, data); err != nil {
		return fmt.Errorf("push: save the key: %w", err)
	}
	return nil
}

func parseAccount(data []byte) (domain.ServiceAccount, error) {
	if len(data) > MaxServiceAccountBytes {
		return domain.ServiceAccount{}, refusal("That file is too big to be a Firebase service account key.")
	}
	account, err := domain.ParseServiceAccount(data)
	if err != nil {
		return domain.ServiceAccount{}, refusal("That is not a Firebase service account key file.")
	}
	return account, nil
}

func (s *Service) SetSettings(ctx context.Context, data []byte) error {
	if len(data) > MaxServiceAccountBytes {
		return refusal("That file is too big to be a google-services.json file.")
	}
	settings, err := domain.ParseGoogleServices(data, AndroidApp)
	if err != nil {
		return refusal("That is not a google-services.json file for the app " + AndroidApp + ".")
	}
	s.write.Lock()
	defer s.write.Unlock()
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return fmt.Errorf("push: read: %w", err)
	}
	if account, found, err := s.deps.Store.ReadServiceAccount(ctx); err == nil && found && account.ProjectID != settings.ProjectID {
		return refusal(fmt.Sprintf("The app settings are for the project %s, the key is for %s.", settings.ProjectID, account.ProjectID))
	}
	state.Settings = &settings
	if err := s.deps.Store.Save(ctx, state); err != nil {
		return fmt.Errorf("push: save: %w", err)
	}
	return nil
}

func (s *Service) Register(ctx context.Context, registration Registration) error {
	if err := checkRegistration(registration); err != nil {
		return err
	}
	registration.At = s.deps.Now()
	return s.update(ctx, func(state *State) error {
		state.Registrations = slices.DeleteFunc(state.Registrations, func(r Registration) bool { return r.Token == registration.Token })
		state.Registrations = append(state.Registrations, registration)
		if over := len(state.Registrations) - MaxRegistrations; over > 0 {
			state.Registrations = slices.Clone(state.Registrations[over:])
		}
		return nil
	})
}

type registrationField struct {
	name     string
	text     string
	limit    int
	required bool
}

func checkRegistration(r Registration) error {
	for _, field := range []registrationField{{"token", r.Token, maxTokenBytes, true}, {"remote", r.Remote, maxLabelBytes, false}, {"phone", r.Phone, maxLabelBytes, true}} {
		if field.required && field.text == "" {
			return &domain.ValidationError{Field: field.name, Reason: "Send the " + field.name + "."}
		}
		if len(field.text) > field.limit || !utf8.ValidString(field.text) || strings.ContainsFunc(field.text, unicode.IsControl) {
			return &domain.ValidationError{Field: field.name, Reason: "That " + field.name + " cannot be used."}
		}
	}
	return nil
}

func (s *Service) Test(ctx context.Context) (int, error) {
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return 0, fmt.Errorf("push: read: %w", err)
	}
	if !state.Enabled {
		return 0, refusal("Push to phone is off.")
	}
	if _, found, err := s.deps.Store.ReadServiceAccount(ctx); err != nil || !found || state.Settings == nil {
		return 0, refusal("Add the service account key and the app settings first.")
	}
	targets, err := s.targets(ctx, state)
	if err != nil {
		return 0, fmt.Errorf("push: read the paired phones: %w", err)
	}
	out := s.deliver(ctx, targets, func(r Registration) domain.PushMessage {
		return domain.PushMessage{Token: r.Token, Title: testTitle, Body: testBody, Remote: r.Remote}
	})
	return out.sent, nil
}

func (s *Service) Snapshot(ctx context.Context) (Snapshot, error) {
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("push: read: %w", err)
	}
	account, hasKey, err := s.deps.Store.ReadServiceAccount(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("push: read the key: %w", err)
	}
	targets, err := s.targets(ctx, state)
	if err != nil {
		return Snapshot{}, fmt.Errorf("push: read the paired phones: %w", err)
	}
	out := Snapshot{Enabled: state.Enabled, HasKey: hasKey, Phones: len(targets), ProjectID: account.ProjectID}
	if state.Settings != nil {
		out.ProjectID = state.Settings.ProjectID
		if state.Enabled && hasKey {
			settings := *state.Settings
			out.Settings = &settings
		}
	}
	return out, nil
}
