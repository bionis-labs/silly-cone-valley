package roster

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Team int

const (
	TeamHost Team = iota
	TeamFull
)

type Service struct {
	mu       sync.Mutex
	repo     Repository
	now      func() time.Time
	activity Activity
	log      *slog.Logger
	arrived  []func()
	runtime  func() domain.RuntimeKind
}

func New(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now, log: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) OnArrival(notify func()) *Service {
	s.arrived = append(s.arrived, notify)
	return s
}

func (s *Service) WithDefaultRuntime(runtime func() domain.RuntimeKind) *Service {
	s.runtime = runtime
	return s
}

func (s *Service) newcomerRuntime() domain.RuntimeKind {
	if s.runtime == nil {
		return domain.RuntimeClaude
	}
	return s.runtime()
}

func (s *Service) WithActivity(activity Activity) *Service {
	s.activity = activity
	return s
}

type PersonaView struct {
	Dismissed bool
	ID        string
	Name      string
	Role      string
	Custom    bool
	Brief     string
	Look      domain.Look
	JobTitle  string
	DeskProps []string
	Desk      string

	ModelTier      string
	ModelName      string
	NotesEnabled   bool
	NotesMode      string
	NotesProposals bool
	OwnSetup       bool
	Chrome         string
	Runtime        string
	GoingHome      bool
	HostSwapRole   string
	NextRole       string
	Suggestions    []domain.GoalSuggestion
}

type HirableView struct {
	PersonaView
}

type RosterView struct {
	AsOf     uint64
	Personas []PersonaView
	Hirable  []HirableView
}

type RenameInput struct {
	PersonaID string
	Name      string
}

func (s *Service) Bootstrap(ctx context.Context, team Team) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return fmt.Errorf("roster: read roster: %w", err)
	}
	if len(snap.Personas)+len(snap.Dismissed) > 0 {
		return nil
	}
	return s.seed(ctx, team, s.now())
}

func (s *Service) seed(ctx context.Context, team Team, at time.Time) error {
	seed := domain.StartingTeam()
	if team == TeamFull {
		seed = domain.Cast()
	}
	events := make([]domain.Event, 0, len(seed))
	for i, p := range seed {
		events = append(events, p.Created(at))
		seed[i], events = s.withDefaultRuntimeEvents(p, events)
	}
	if err := s.repo.Seed(ctx, seed, events...); err != nil {
		return fmt.Errorf("roster: seed the team: %w", err)
	}
	return nil
}

func (s *Service) List(ctx context.Context) (RosterView, error) {
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return RosterView{}, fmt.Errorf("roster: read roster: %w", err)
	}
	views := make([]PersonaView, 0, len(snap.Personas))
	for _, p := range snap.Personas {
		views = append(views, viewOf(p))
	}
	hirable := []HirableView{}
	for _, c := range domain.Hirable(snap.Personas, snap.Dismissed) {
		hirable = append(hirable, HirableView{PersonaView: viewOf(c.Persona)})
	}
	return RosterView{AsOf: snap.AsOf, Personas: views, Hirable: hirable}, nil
}

func (s *Service) Rename(ctx context.Context, in RenameInput) (PersonaView, error) {
	id, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return PersonaView{}, err
	}
	name, err := domain.ParseName(in.Name)
	if err != nil {
		return PersonaView{}, err
	}
	renamed, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(name, s.now())
		return next, events, nil
	})
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: rename persona: %w", err)
	}
	return viewOf(renamed), nil
}

func viewOf(p domain.Persona) PersonaView {
	return PersonaView{Dismissed: p.Dismissed(), ID: p.ID().String(), Name: p.Name().String(), Role: p.Role().String(), Custom: p.Custom(), Brief: p.Brief().String(), Look: p.Look(), JobTitle: p.JobTitle().String(), DeskProps: p.DeskProps().IDs(), Desk: p.Desk().String(), ModelTier: p.ModelTier().String(), ModelName: p.ModelName().String(), NotesEnabled: p.NotesEnabled(), NotesMode: string(p.NotesMode()), NotesProposals: p.NotesProposed(), OwnSetup: p.OwnSetup(), Chrome: string(p.Chrome()), Runtime: string(p.Runtime()), GoingHome: p.GoingHome(), HostSwapRole: hostSwapRole(p), NextRole: nextRole(p), Suggestions: p.Suggestions()}
}

func nextRole(p domain.Persona) string {
	role, _ := p.RoleChange()
	return role.String()
}

func hostSwapRole(p domain.Persona) string {
	role, _ := p.HostSwap()
	return role.String()
}
