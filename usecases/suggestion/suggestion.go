package suggestion

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type Personas interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
	UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error)
}

type Goals interface {
	Submit(ctx context.Context, projectID, brief string) (goal.GoalView, error)
}

type Environment interface {
	Now() time.Time
	NewID() string
}

type View struct {
	ID    string
	Brief string
	At    time.Time
}

type Service struct {
	personas Personas
	goals    Goals
	env      Environment
	mu       sync.Mutex
	resolved []func()
	log      *slog.Logger
	tell     func(ctx context.Context, persona domain.PersonaID, text string) error
}

func New(personas Personas, goals Goals, env Environment) *Service {
	return &Service{personas: personas, goals: goals, env: env}
}

func (s *Service) AfterResolve(do func()) *Service {
	s.resolved = append(s.resolved, do)
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) WithTell(tell func(ctx context.Context, persona domain.PersonaID, text string) error) *Service {
	s.tell = tell
	return s
}

func (s *Service) announceResolved() {
	for _, do := range s.resolved {
		do()
	}
}

func (s *Service) Suggest(ctx context.Context, personaID domain.PersonaID, brief string, project domain.ProjectID) (View, error) {
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return View{}, err
	}
	id, err := domain.ParseSuggestionID(s.env.NewID())
	if err != nil {
		return View{}, err
	}
	at := s.env.Now()
	if _, err := s.personas.UpdatePersona(ctx, personaID, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SuggestGoal(id, parsed, project, at)
	}); err != nil {
		return View{}, err
	}
	return View{ID: id.String(), Brief: parsed.String(), At: at}, nil
}

type Request struct {
	From    domain.PersonaID
	Project domain.ProjectID
	What    string
	Why     string
	Role    string
}

func (s *Service) Request(ctx context.Context, in Request) (View, error) {
	parsed, err := domain.ParseWorkRequest(in.What, in.Why, in.Role)
	if err != nil {
		return View{}, err
	}
	asker, err := s.personas.Get(ctx, in.From)
	if err != nil {
		return View{}, err
	}
	if err := parsed.CheckAsker(asker); err != nil {
		return View{}, err
	}
	brief, err := parsed.Brief()
	if err != nil {
		return View{}, err
	}
	team, err := s.personas.Snapshot(ctx)
	if err != nil {
		return View{}, err
	}
	host, ok := domain.HostOf(team.Personas)
	if !ok {
		return View{}, domain.NotFound("host", domain.RoleHost)
	}
	id, err := domain.ParseSuggestionID(s.env.NewID())
	if err != nil {
		return View{}, err
	}
	at := s.env.Now()
	if _, err := s.personas.UpdatePersona(ctx, host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.RequestGoal(id, in.From, in.Project, brief, at)
	}); err != nil {
		return View{}, err
	}
	return View{ID: id.String(), Brief: brief.String(), At: at}, nil
}

func (s *Service) MayRequest(ctx context.Context, persona domain.PersonaID) bool {
	p, err := s.personas.Get(ctx, persona)
	return err == nil && p.Role() != domain.RoleHost
}

func (s *Service) IsHost(ctx context.Context, persona domain.PersonaID) bool {
	p, err := s.personas.Get(ctx, persona)
	return err == nil && p.Role() == domain.RoleHost
}

func (s *Service) told(ctx context.Context, from domain.PersonaID, text string) {
	if from == "" || s.tell == nil {
		return
	}
	if err := s.tell(ctx, from, text); err != nil && s.log != nil {
		s.log.WarnContext(ctx, "suggestion: the asker could not be told how a request ended", "persona", from.String(), "error", err)
	}
}

func briefOf(current domain.Persona, id domain.SuggestionID) (domain.GoalSuggestion, bool) {
	for _, g := range current.Suggestions() {
		if g.ID == id {
			return g, true
		}
	}
	return domain.GoalSuggestion{}, false
}

func (s *Service) Accept(ctx context.Context, personaID, suggestionID, projectID string) (goal.GoalView, error) {
	persona, id, err := s.find(ctx, personaID, suggestionID)
	if err != nil {
		return goal.GoalView{}, err
	}
	view, suggested, err := s.accepted(ctx, persona, id, projectID)
	if err == nil {
		s.told(ctx, suggested.From, "The owner took up your request: "+requestTitle(suggested.Brief)+" It is now a goal and the host plans it. Carry on with what you can do meanwhile.")
	}
	return view, err
}

func (s *Service) accepted(ctx context.Context, persona domain.PersonaID, id domain.SuggestionID, projectID string) (goal.GoalView, domain.GoalSuggestion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.personas.Get(ctx, persona)
	if err != nil {
		return goal.GoalView{}, domain.GoalSuggestion{}, err
	}
	suggested, found := briefOf(current, id)
	if !found {
		return goal.GoalView{}, suggested, domain.NotFound("goal suggestion", id)
	}
	view, err := s.goals.Submit(ctx, projectID, suggested.Brief.String())
	if err != nil {
		return goal.GoalView{}, suggested, err
	}
	_, err = s.personas.UpdatePersona(ctx, persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.AcceptSuggestion(id, domain.GoalID(view.ID), s.env.Now())
	})
	if err == nil {
		s.announceResolved()
	}
	return view, suggested, err
}

func (s *Service) Dismiss(ctx context.Context, personaID, suggestionID string) error {
	persona, id, err := s.find(ctx, personaID, suggestionID)
	if err != nil {
		return err
	}
	suggested, err := s.dismissed(ctx, persona, id)
	if err == nil {
		s.told(ctx, suggested.From, "The owner did not take up your request: "+requestTitle(suggested.Brief)+" Carry on without it, or ask a colleague with a question.")
	}
	return err
}

func (s *Service) dismissed(ctx context.Context, persona domain.PersonaID, id domain.SuggestionID) (domain.GoalSuggestion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.personas.Get(ctx, persona)
	if err != nil {
		return domain.GoalSuggestion{}, err
	}
	suggested, _ := briefOf(current, id)
	_, err = s.personas.UpdatePersona(ctx, persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.DismissSuggestion(id, s.env.Now())
	})
	if err == nil {
		s.announceResolved()
	}
	return suggested, err
}

func requestTitle(brief domain.Brief) string {
	return "\"" + domain.ClipAtWord(domain.OneLine(domain.FirstLine(brief.String())), 80) + "\"."
}

func (s *Service) find(ctx context.Context, personaID, suggestionID string) (domain.PersonaID, domain.SuggestionID, error) {
	persona, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return "", "", err
	}
	id, err := domain.ParseSuggestionID(suggestionID)
	if err != nil {
		return "", "", err
	}
	if _, err := s.personas.Get(ctx, persona); err != nil {
		return "", "", err
	}
	return persona, id, nil
}
