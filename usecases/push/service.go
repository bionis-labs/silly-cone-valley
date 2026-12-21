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
	testLimit              = 30 * time.Second
	retryFor               = 10 * time.Minute
	maxRetained            = 8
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

type Files interface {
	ReadPicked(ctx context.Context, path string, limit int) ([]byte, error)
}

var ErrFileUnreadable = errors.New("push: the chosen file cannot be read")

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
	Files  Files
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

type heldNotice struct {
	notice domain.Notice
	at     time.Time
}

type readiness int

const (
	unreadable readiness = iota
	idle
	ready
)

type Service struct {
	deps     Deps
	write    sync.Mutex
	look     sync.Mutex
	notifier *domain.Notifier
	retained []heldNotice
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
	state, status := s.readiness(ctx)
	switch status {
	case unreadable:
		return
	case idle:
		s.notifier, s.retained = nil, nil
		return
	}
	targets, err := s.targets(ctx, state)
	if err != nil {
		s.complain(ctx, "push: the paired phones could not be read", err)
		return
	}
	s.retry(ctx, targets)
	if notice, announced := s.step(ctx); announced {
		s.announce(ctx, targets, notice)
	}
}

func (s *Service) readiness(ctx context.Context) (State, readiness) {
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		s.complain(ctx, "push: the push file could not be read", err)
		return State{}, unreadable
	}
	if !state.Enabled || len(state.Registrations) == 0 {
		return State{}, idle
	}
	_, found, err := s.deps.Store.ReadServiceAccount(ctx)
	if err != nil {
		s.complain(ctx, "push: the key file could not be read", err)
		return State{}, unreadable
	}
	if !found {
		return State{}, idle
	}
	return state, ready
}

func (s *Service) announce(ctx context.Context, targets []Registration, notice domain.Notice) {
	if len(targets) == 0 {
		return
	}
	if out := s.deliver(ctx, targets, noticeMessage(notice)); out.sent == 0 && out.failed > 0 {
		s.retained = append(s.retained, heldNotice{notice: notice, at: s.deps.Now()})
		if over := len(s.retained) - maxRetained; over > 0 {
			s.retained = slices.Clone(s.retained[over:])
		}
	}
}

func (s *Service) retry(ctx context.Context, targets []Registration) {
	now := s.deps.Now()
	var kept []heldNotice
	for _, held := range s.retained {
		if len(targets) == 0 || now.Sub(held.at) > retryFor {
			continue
		}
		if out := s.deliverLogging(ctx, targets, noticeMessage(held.notice), false); out.sent == 0 && out.failed > 0 {
			kept = append(kept, held)
		}
	}
	s.retained = kept
}

func noticeMessage(notice domain.Notice) func(Registration) domain.PushMessage {
	return func(r Registration) domain.PushMessage {
		return domain.PushMessage{Token: r.Token, Title: notice.Title, Body: notice.Body, Href: notice.Href, Remote: r.Remote}
	}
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
	sent        int
	failed      int
	rejected    int
	unreachable int
	mismatched  int
	expired     int
	gone        []string
	dropped     []string
}

func (s *Service) deliver(ctx context.Context, targets []Registration, build func(Registration) domain.PushMessage) delivery {
	return s.deliverLogging(ctx, targets, build, true)
}

func (s *Service) deliverLogging(ctx context.Context, targets []Registration, build func(Registration) domain.PushMessage, logFailures bool) delivery {
	var out delivery
	for _, target := range targets {
		attempt, cancel := context.WithTimeout(ctx, sendLimit)
		err := s.deps.Sender.Send(attempt, build(target))
		cancel()
		switch {
		case err == nil:
			out.sent++
		case errors.Is(err, domain.ErrPushTokenUnregistered):
			out.dropped = append(out.dropped, target.Token)
			out.expired++
		case errors.Is(err, domain.ErrPushTokenGone):
			out.gone = append(out.gone, target.Token)
		default:
			out.failed++
			out.count(err)
			if logFailures {
				s.deps.Log.WarnContext(ctx, "push: a message could not be sent", "error", err)
			}
		}
	}
	s.forget(ctx, out)
	return out
}

func (d *delivery) count(err error) {
	switch {
	case errors.Is(err, domain.ErrPushKeyRejected):
		d.rejected++
	case errors.Is(err, domain.ErrPushUnreachable):
		d.unreachable++
	case errors.Is(err, domain.ErrPushSenderMismatch):
		d.mismatched++
	}
}

func (s *Service) forget(ctx context.Context, out delivery) {
	if len(out.gone) > 0 && out.sent == 0 {
		s.deps.Log.WarnContext(ctx, "push: no message could be delivered and some tokens were reported gone, which points at the Firebase project, so those registrations are kept")
		out.gone = nil
	}
	out.gone = append(out.gone, out.dropped...)
	if len(out.gone) == 0 {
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
		if enabled {
			if err := s.mayEnable(ctx, *state); err != nil {
				return err
			}
		}
		state.Enabled = enabled
		return nil
	})
}

func (s *Service) mayEnable(ctx context.Context, state State) error {
	account, found, err := s.deps.Store.ReadServiceAccount(ctx)
	if err != nil {
		return fmt.Errorf("push: read the key: %w", err)
	}
	if !found || state.Settings == nil {
		return refusal("Add the service account key and the app settings first.")
	}
	if account.ProjectID != state.Settings.ProjectID {
		return refusal(fmt.Sprintf("The key is for the project %s, the app settings are for %s.", account.ProjectID, state.Settings.ProjectID))
	}
	return nil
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
	if state.Enabled && state.Settings != nil && state.Settings.ProjectID != account.ProjectID {
		return refusal(fmt.Sprintf("The key is for the project %s, the app settings are for %s.", account.ProjectID, state.Settings.ProjectID))
	}
	if err := s.deps.Store.WriteServiceAccount(ctx, data); err != nil {
		return fmt.Errorf("push: save the key: %w", err)
	}
	return nil
}

func (s *Service) SetServiceAccountFile(ctx context.Context, path string) error {
	data, err := s.readPicked(ctx, path)
	if err != nil {
		return err
	}
	return s.SetServiceAccount(ctx, data)
}

func (s *Service) SetSettingsFile(ctx context.Context, path string) error {
	data, err := s.readPicked(ctx, path)
	if err != nil {
		return err
	}
	return s.SetSettings(ctx, data)
}

func (s *Service) readPicked(ctx context.Context, path string) ([]byte, error) {
	data, err := s.deps.Files.ReadPicked(ctx, path, MaxServiceAccountBytes+1)
	if errors.Is(err, ErrFileUnreadable) {
		return nil, refusal("That file could not be read.")
	}
	if err != nil {
		return nil, fmt.Errorf("push: read the chosen file: %w", err)
	}
	return data, nil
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
	if state.Enabled {
		account, found, err := s.deps.Store.ReadServiceAccount(ctx)
		if err != nil {
			return fmt.Errorf("push: read the key: %w", err)
		}
		if found && account.ProjectID != settings.ProjectID {
			return refusal(fmt.Sprintf("The app settings are for the project %s, the key is for %s.", settings.ProjectID, account.ProjectID))
		}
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
		state.Registrations = slices.DeleteFunc(state.Registrations, func(r Registration) bool {
			return r.Token == registration.Token || r.Phone == registration.Phone
		})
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
	for _, field := range []registrationField{{"token", r.Token, maxTokenBytes, true}, {"remote", r.Remote, maxLabelBytes, true}, {"phone", r.Phone, maxLabelBytes, true}} {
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
	ctx, cancel := context.WithTimeout(ctx, testLimit)
	defer cancel()
	state, err := s.deps.Store.Load(ctx)
	if err != nil {
		return 0, fmt.Errorf("push: read: %w", err)
	}
	if !state.Enabled {
		return 0, refusal("Push to phone is off.")
	}
	_, found, err := s.deps.Store.ReadServiceAccount(ctx)
	if err != nil {
		return 0, fmt.Errorf("push: read the key: %w", err)
	}
	if !found || state.Settings == nil {
		return 0, refusal("Add the service account key and the app settings first.")
	}
	targets, err := s.targets(ctx, state)
	if err != nil {
		return 0, fmt.Errorf("push: read the paired phones: %w", err)
	}
	out := s.deliver(ctx, targets, func(r Registration) domain.PushMessage {
		return domain.PushMessage{Token: r.Token, Title: testTitle, Body: testBody, Remote: r.Remote}
	})
	if len(targets) > 0 && out.sent == 0 {
		return 0, refusal(out.sentence())
	}
	return out.sent, nil
}

func (d delivery) sentence() string {
	switch {
	case d.mismatched > 0:
		return "Restart the phone app so it uses the new project."
	case d.rejected > 0:
		return "Firebase rejected the service account key."
	case d.unreachable > 0:
		return "Firebase could not be reached."
	case d.failed > 0:
		return "Firebase did not accept the push, the engine log says why."
	case d.expired > 0 && len(d.gone) == 0:
		return "The phone's push token expired, open the phone app so it registers again."
	}
	return "Firebase does not know this phone, check that the app settings and the key are from the same project."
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
	out := Snapshot{Enabled: state.Enabled, HasKey: hasKey, Phones: distinctPhones(targets), ProjectID: account.ProjectID}
	if state.Settings != nil {
		out.ProjectID = state.Settings.ProjectID
		if state.Enabled && hasKey {
			settings := *state.Settings
			out.Settings = &settings
		}
	}
	return out, nil
}

func distinctPhones(registrations []Registration) int {
	seen := map[string]bool{}
	for _, r := range registrations {
		seen[r.Phone] = true
	}
	return len(seen)
}
