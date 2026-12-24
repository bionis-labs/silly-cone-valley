package bridges

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/progress"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type askPlaces struct {
	store   Store
	reviews *review.Service
	rooms   *room.Service
	goals   *goal.Service
}

func (p askPlaces) OriginOf(ctx context.Context, id domain.RunID) (domain.AskOrigin, error) {
	r, err := p.store.GetRun(ctx, id)
	if err != nil {
		return domain.AskOrigin{}, err
	}
	origin := domain.AskOrigin{Persona: r.PersonaID(), Run: id, In: domain.AskedInConversation}
	if task, ok := p.reviews.TaskOfRun(id); ok {
		origin.In, origin.Task = domain.AskedInReview, task
		return origin, nil
	}
	if room, ok := p.rooms.RoomOfRun(id); ok {
		origin.In, origin.Room = domain.AskedInRoom, room
		return origin, nil
	}
	if g, ok := p.goals.GoalOfRun(id); ok {
		origin.In, origin.Goal = domain.AskedInPlanning, g
		return origin, nil
	}
	board, err := p.store.Board(ctx)
	if err != nil {
		return domain.AskOrigin{}, err
	}
	if t, ok := board.ActiveTaskOfRun(id); ok {
		origin.In, origin.Task, origin.Goal = domain.AskedInTask, t.ID(), t.GoalID()
		if t.Kind() == domain.KindResearch {
			origin.In = domain.AskedInResearch
		}
	}
	return origin, nil
}

func (p askPlaces) Standing(ctx context.Context, origin domain.AskOrigin) (asks.Standing, error) {
	switch origin.In {
	case domain.AskedInTask, domain.AskedInResearch, domain.AskedInReview:
		t, err := p.store.GetTask(ctx, origin.Task)
		if errors.Is(err, domain.ErrNotFound) {
			return asks.Standing{}, nil
		}
		if err != nil {
			return asks.Standing{}, err
		}
		open := t.State() != domain.TaskStateDone && t.State() != domain.TaskStateCancelled && (t.State() != domain.TaskStateVerified || t.GoalID() != "")
		if origin.In == domain.AskedInReview {
			open = t.State() == domain.TaskStateVerifying
		}
		return asks.Standing{Title: t.Contract().Title().String(), Open: open, Project: t.ProjectID()}, nil
	case domain.AskedInRoom:
		r, err := p.store.GetRoom(ctx, origin.Room)
		if errors.Is(err, domain.ErrNotFound) {
			return asks.Standing{}, nil
		}
		if err != nil {
			return asks.Standing{}, err
		}
		return asks.Standing{Title: r.Topic().String(), Open: r.State().Live()}, nil
	case domain.AskedInPlanning:
		g, err := p.store.GetGoal(ctx, origin.Goal)
		if errors.Is(err, domain.ErrNotFound) {
			return asks.Standing{}, nil
		}
		if err != nil {
			return asks.Standing{}, err
		}
		title := g.Brief().String()
		if !g.Issue().IsZero() {
			title = g.Issue().Subject(title)
		}
		return asks.Standing{Title: title, Open: g.HostPlans(), Project: g.ProjectID()}, nil
	}
	return asks.Standing{Open: true}, nil
}

type askRecipients struct {
	store   Store
	runs    *run.Service
	threads *thread.Service
	team    teamBoard
}

func (r askRecipients) OnFloor(ctx context.Context, persona domain.PersonaID) (bool, error) {
	p, err := r.store.Get(ctx, persona)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !p.Dismissed(), nil
}

func (r askRecipients) LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error) {
	return r.runs.LiveOf(ctx, persona)
}

func (r askRecipients) SendToRun(ctx context.Context, persona domain.PersonaID, id domain.RunID, text string, byOwner bool) error {
	_, err := r.threads.Answer(ctx, persona, id, text, byOwner)
	return err
}

func (r askRecipients) SendToConversation(ctx context.Context, persona domain.PersonaID, text string, byOwner bool) (domain.RunID, error) {
	return r.threads.Answer(ctx, persona, "", text, byOwner)
}

func (r askRecipients) Colleague(ctx context.Context, id domain.PersonaID) (asks.Colleague, error) {
	p, err := r.store.Get(ctx, id)
	if err != nil {
		return asks.Colleague{}, err
	}
	return asks.Colleague{ID: p.ID(), Name: p.Name().String(), Role: p.Role()}, nil
}

func (r askRecipients) Colleagues(ctx context.Context, role domain.Role) ([]asks.Colleague, error) {
	team, err := r.store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	board, err := r.store.Board(ctx)
	if err != nil {
		return nil, err
	}
	working := map[domain.PersonaID]bool{}
	worked := map[domain.PersonaID][]domain.ProjectID{}
	idleSince := map[domain.PersonaID]time.Time{}
	doing := map[domain.PersonaID]domain.Task{}
	projectNames := map[domain.ProjectID]string{}
	for _, p := range board.Projects {
		projectNames[p.ID()] = p.Name().String()
	}
	for _, t := range board.Tasks {
		if t.State() == domain.TaskStateActive {
			working[t.Persona()] = true
			doing[t.Persona()] = t
		}
		if t.Persona() == "" {
			continue
		}
		if !slices.Contains(worked[t.Persona()], t.ProjectID()) {
			worked[t.Persona()] = append(worked[t.Persona()], t.ProjectID())
		}
		if since := board.StateSince[t.ID()]; since.After(idleSince[t.Persona()]) {
			idleSince[t.Persona()] = since
		}
	}
	var out []asks.Colleague
	for _, p := range team.Personas {
		if p.Role() != role || p.Dismissed() {
			continue
		}
		live, held, err := r.runs.LiveOf(ctx, p.ID())
		if err != nil {
			return nil, err
		}
		free := !working[p.ID()] && !p.ChangeWaits() && (!held || isIdleChat(live))
		out = append(out, asks.Colleague{ID: p.ID(), Name: p.Name().String(), Role: p.Role(), Free: free, Projects: worked[p.ID()], IdleSince: idleSince[p.ID()], Doing: doing[p.ID()].Contract().Title().String(), Project: projectNames[doing[p.ID()].ProjectID()]})
	}
	return out, nil
}

func (r askRecipients) HandTo(ctx context.Context, persona domain.PersonaID, text string) (domain.RunID, bool, error) {
	return r.threads.Offer(ctx, persona, text)
}

func (r askRecipients) Board(ctx context.Context, marker string) (string, error) {
	return r.team.Section(ctx, marker)
}

type askCards struct{ store Store }

func (c askCards) Cards(ctx context.Context, persona domain.PersonaID) ([]thread.AskCard, error) {
	asked, err := c.store.AskedBy(ctx, persona)
	if err != nil {
		return nil, err
	}
	handed, err := c.store.HandedTo(ctx, persona)
	if err != nil {
		return nil, err
	}
	cards := make([]thread.AskCard, 0, len(asked)+len(handed))
	for _, a := range asked {
		cards = append(cards, cardOf(a.Seq, a.Ask, a.Ask.AskedAt(), a.Ask.Origin().Run, ""))
	}
	for _, a := range handed {
		hand := a.Ask.HandedTo()
		cards = append(cards, cardOf(a.Seq, a.Ask, hand.At, hand.Run, a.Ask.PersonaID()))
	}
	return cards, nil
}

func cardOf(seq uint64, a domain.Ask, at time.Time, run domain.RunID, from domain.PersonaID) thread.AskCard {
	return thread.AskCard{
		Seq: seq, At: at, Run: run.String(), Ask: a.ID().String(), Kind: string(a.Kind()), Title: a.Title(), State: string(a.State()),
		To: a.To().String(), From: from.String(),
	}
}

type askObservers []asks.Observer

func (o askObservers) AsksChanged() {
	for _, observer := range o {
		observer.AsksChanged()
	}
}

type kickOnAsks struct{ kick func() }

func (k kickOnAsks) AsksChanged() { k.kick() }

func (w *wiring) asks() error {
	b := w.b
	places := askPlaces{store: w.store, reviews: b.Review, rooms: b.Room, goals: b.Goal}
	to := askRecipients{store: w.store, runs: b.Run, threads: b.Thread, team: teamBoard{store: w.store, runs: b.Run}}
	b.Asks = asks.New(w.store, b.Environment, places, to).
		WithEvents(b.Feed).
		WithObserver(askObservers{kickOnAsks{b.Schedule.Kick}, b.Review, b.Room, b.Goal}).
		WithLogger(w.logger)
	b.Schedule.WithAsks(b.Asks)
	b.Review.WithAsks(b.Asks)
	b.Room.WithAsks(b.Asks)
	b.Goal.WithAsks(b.Asks)
	b.Progress = progress.New(w.store, places, b.Environment.Now)
	b.Run.WithChecklists(b.Progress)
	return nil
}
