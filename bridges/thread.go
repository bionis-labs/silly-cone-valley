package bridges

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type goalHistories interface {
	GoalHistory(ctx context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error)
}

type goalCards struct {
	goals     *goal.Service
	histories goalHistories
}

func (g goalCards) Cards(ctx context.Context) ([]thread.GoalCard, error) {
	list, err := g.goals.List(ctx)
	if err != nil {
		return nil, err
	}
	cards := make([]thread.GoalCard, 0, len(list.Goals))
	for _, view := range list.Goals {
		first, err := g.histories.GoalHistory(ctx, domain.GoalID(view.ID), 0, 1)
		if err != nil {
			return nil, err
		}
		var seq uint64
		if len(first) > 0 {
			seq = first[0].Seq
		}
		cards = append(cards, thread.GoalCard{Seq: seq, Goal: view})
	}
	return cards, nil
}

type roomLister interface {
	Rooms(ctx context.Context, f room.Filter) (room.List, error)
}

type roomHistories interface {
	RoomHistory(ctx context.Context, id domain.RoomID, after uint64, limit int) ([]feed.Entry, error)
}

type roomCards struct {
	rooms     roomLister
	histories roomHistories
}

func roleIn(v room.RoomView, persona domain.PersonaID) (string, bool) {
	switch persona.String() {
	case v.Moderator.ID:
		return thread.RoomModerator, true
	case v.Parties[0].ID, v.Parties[1].ID:
		return thread.RoomParty, true
	}
	return "", false
}

func (c roomCards) Cards(ctx context.Context, persona domain.PersonaID) ([]thread.RoomCard, error) {
	list, err := c.rooms.Rooms(ctx, room.Filter{})
	if err != nil {
		return nil, err
	}
	var cards []thread.RoomCard
	for _, v := range list.Rooms {
		role, took := roleIn(v, persona)
		if !took {
			continue
		}
		first, err := c.histories.RoomHistory(ctx, domain.RoomID(v.ID), 0, 1)
		if err != nil {
			return nil, err
		}
		var seq uint64
		if len(first) > 0 {
			seq = first[0].Seq
		}
		card := thread.RoomCard{Seq: seq, Room: v.ID, Topic: v.Topic, Role: role, State: v.State, Task: v.Task, Goal: v.Goal}
		if v.Decision != nil {
			card.Decision = v.Decision.Text
		}
		cards = append(cards, card)
	}
	return cards, nil
}

type taskHistories interface {
	TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error)
}

type taskCards struct {
	tasks     *task.Service
	histories taskHistories
}

func (c taskCards) Cards(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]thread.TaskCard, error) {
	board, err := c.tasks.Board(ctx)
	if err != nil {
		return nil, err
	}
	var cards []thread.TaskCard
	for _, t := range board.Tasks {
		if role != domain.RoleReviewer {
			worked, err := c.worked(ctx, t.ID, persona)
			if err != nil {
				return nil, err
			}
			if !worked {
				continue
			}
		}
		verdict, err := c.lastReview(ctx, t)
		if err != nil {
			return nil, err
		}
		if role == domain.RoleReviewer && verdict == "" {
			continue
		}
		first, err := c.histories.TaskHistory(ctx, domain.TaskID(t.ID), 0, 1)
		if err != nil {
			return nil, err
		}
		var seq uint64
		if len(first) > 0 {
			seq = first[0].Seq
		}
		cards = append(cards, thread.TaskCard{Seq: seq, Task: t.ID, Title: t.Title, State: t.State, Goal: t.Goal, Attempts: t.Attempts, Verdict: verdict, Kind: t.Kind})
	}
	return cards, nil
}

func (c taskCards) worked(ctx context.Context, id string, persona domain.PersonaID) (bool, error) {
	attempts, err := c.tasks.Attempts(ctx, id)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(attempts, func(a domain.TaskAttempt) bool { return a.Persona == persona }), nil
}

func (c taskCards) lastReview(ctx context.Context, t task.TaskView) (string, error) {
	if t.Commit == "" {
		return "", nil
	}
	receipts, err := c.tasks.Receipts(ctx, t.ID)
	if err != nil {
		return "", err
	}
	verdict := ""
	for _, r := range receipts {
		if r.Gate == "review" {
			verdict = r.Verdict
		}
	}
	return verdict, nil
}

func modelOfRole(models config.Models) func(domain.Role) string {
	return func(role domain.Role) string {
		switch role {
		case domain.RoleHost:
			return models.Host
		case domain.RoleReviewer:
			return models.Reviewer
		}
		return models.Builder
	}
}

func windowOfRole(windows config.Windows) func(domain.Role) int {
	return func(role domain.Role) int {
		switch role {
		case domain.RoleHost:
			return windows.Host
		case domain.RoleReviewer:
			return windows.Reviewer
		}
		return windows.Builder
	}
}
