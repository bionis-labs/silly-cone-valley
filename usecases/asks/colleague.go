package asks

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Wait string

const (
	WaitsForFree Wait = "free"
	WaitsForHire Wait = "hire"
)

func (s *Service) checkColleague(ctx context.Context, origin domain.AskOrigin, in domain.AskInput, open []domain.Ask) error {
	if in.To == "" {
		return nil
	}
	asker, err := s.to.Colleague(ctx, origin.Persona)
	if err != nil {
		return err
	}
	others := slices.DeleteFunc(slices.Clone(open), func(a domain.Ask) bool { return a.Same(origin, in) })
	return domain.CheckColleagueAsk(asker.Role, origin.Persona, in, others)
}

func (s *Service) AnswerAs(ctx context.Context, run domain.RunID, id string, answer domain.AskAnswer) (string, error) {
	ctx = context.WithoutCancel(ctx)
	askID, err := domain.ParseAskID(id)
	if err != nil {
		return "", err
	}
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return "", err
	}
	s.routing.Lock()
	answered, err := s.repo.UpdateAsk(ctx, askID, func(a domain.Ask) (domain.Ask, []domain.Event, error) {
		return a.RespondAs(origin.Persona, answer, s.env.Now())
	})
	s.routing.Unlock()
	if err != nil {
		return "", err
	}
	s.changed()
	s.background(func(ctx context.Context) { s.deliver(ctx, answered) })
	return answered.AnsweredText(s.nameOf(ctx, answered.PersonaID())), nil
}

func (s *Service) nameOf(ctx context.Context, persona domain.PersonaID) string {
	if persona == "" {
		return ""
	}
	c, err := s.to.Colleague(ctx, persona)
	if err != nil || c.Name == "" {
		return persona.String()
	}
	return c.Name
}

const maxBusyRunes = 60

type Busy struct {
	Name    string
	Doing   string
	Project string
}

func (s *Service) waitOf(ctx context.Context, a domain.Ask) (Wait, []Busy) {
	if !a.ForColleague() || !a.Open() || s.stillHanded(ctx, a) {
		return "", nil
	}
	colleagues, err := s.to.Colleagues(ctx, a.To())
	if err != nil {
		return "", nil
	}
	var busy []Busy
	others := 0
	for _, c := range colleagues {
		if c.ID == a.PersonaID() {
			continue
		}
		others++
		if !c.Free {
			busy = append(busy, Busy{Name: c.Name, Doing: domain.ClipAtWord(domain.OneLine(c.Doing), maxBusyRunes), Project: domain.ClipAtWord(domain.OneLine(c.Project), maxBusyRunes)})
		}
	}
	if others == 0 {
		return WaitsForHire, nil
	}
	return WaitsForFree, busy
}

func (s *Service) stillHanded(ctx context.Context, a domain.Ask) bool {
	handed := a.HandedTo()
	if !handed.Handed() {
		return false
	}
	on, err := s.to.OnFloor(ctx, handed.Persona)
	return err != nil || on
}

func (s *Service) route(ctx context.Context) error {
	s.routing.Lock()
	defer s.routing.Unlock()
	snap, err := s.repo.Asks(ctx, 0)
	if err != nil {
		return err
	}
	taken := map[domain.PersonaID]bool{}
	for _, a := range snap.Open {
		if a.ForColleague() && !s.stillHanded(ctx, a) {
			s.handOn(ctx, a, taken)
		}
	}
	return nil
}

func (s *Service) routeLogged(ctx context.Context) {
	if err := s.route(ctx); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "asks: the questions for colleagues could not be read, they wait", "error", err)
	}
}

func (s *Service) handOn(ctx context.Context, a domain.Ask, taken map[domain.PersonaID]bool) {
	colleagues, err := s.to.Colleagues(ctx, a.To())
	if err != nil {
		s.log.WarnContext(ctx, "asks: who could answer a question could not be read, it waits", "ask", a.ID().String(), "error", err)
		return
	}
	text := ""
	for _, c := range s.ranked(ctx, a, colleagues) {
		if c.ID == a.PersonaID() || taken[c.ID] {
			continue
		}
		if text == "" {
			text = s.handedText(ctx, a)
		}
		run, handed, err := s.to.HandTo(ctx, c.ID, text)
		if err != nil {
			s.log.InfoContext(ctx, "asks: a question could not be handed to a colleague, it waits", "ask", a.ID().String(), "persona", c.ID.String(), "error", err)
			continue
		}
		if !handed {
			continue
		}
		taken[c.ID] = true
		if _, err := s.repo.UpdateAsk(ctx, a.ID(), func(current domain.Ask) (domain.Ask, []domain.Event, error) {
			return current.HandTo(c.ID, run, s.env.Now())
		}); err != nil {
			s.log.WarnContext(ctx, "asks: a question was handed to a colleague but that could not be recorded", "ask", a.ID().String(), "persona", c.ID.String(), "error", err)
			return
		}
		s.changed()
		return
	}
}

func (s *Service) handedText(ctx context.Context, a domain.Ask) string {
	asker, err := s.to.Colleague(ctx, a.PersonaID())
	if err != nil || asker.Name == "" {
		asker.Name = a.PersonaID().String()
	}
	standing, err := s.places.Standing(ctx, a.Origin())
	if err != nil {
		s.log.WarnContext(ctx, "asks: where a question came from could not be read", "ask", a.ID().String(), "error", err)
	}
	text := a.HandedText(asker.Name, asker.Role, domain.AskPlace{In: a.Origin().In, Title: standing.Title})
	if a.To() != domain.RoleHost {
		return text
	}
	board, err := s.to.Board(ctx, a.ID().String())
	if err != nil {
		s.log.WarnContext(ctx, "asks: who is on what could not be read, the question goes to the host without it", "ask", a.ID().String(), "error", err)
		return text
	}
	if board == "" {
		return text
	}
	return text + "\n\n" + board
}

func (s *Service) ranked(ctx context.Context, a domain.Ask, colleagues []Colleague) []Colleague {
	standing, err := s.places.Standing(ctx, a.Origin())
	if err != nil {
		s.log.WarnContext(ctx, "asks: where a question came from could not be read, colleagues are ranked without it", "ask", a.ID().String(), "error", err)
	}
	facts := make([]domain.ColleagueFact, len(colleagues))
	byID := make(map[domain.PersonaID]Colleague, len(colleagues))
	for i, c := range colleagues {
		facts[i] = domain.ColleagueFact{
			ID:        c.ID,
			Free:      c.Free,
			WorkedIn:  standing.Project != "" && slices.Contains(c.Projects, standing.Project),
			IdleSince: c.IdleSince,
		}
		byID[c.ID] = c
	}
	var out []Colleague
	for _, id := range domain.RankColleagues(facts) {
		out = append(out, byID[id])
	}
	return out
}
