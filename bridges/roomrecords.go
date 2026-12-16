package bridges

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type roomLedger interface {
	Get(ctx context.Context, id string) (room.RoomView, error)
	Decisions(ctx context.Context, id string) ([]room.DecisionView, error)
	Recorded(ctx context.Context, id string, decidedAt time.Time, record string) error
	Rooms(ctx context.Context, f room.Filter) (room.List, error)
}

type roomRecords struct {
	rooms   roomLedger
	records *records.Service
	log     *slog.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	running sync.WaitGroup
}

func newRoomRecords(rooms roomLedger, store *records.Service, log *slog.Logger) *roomRecords {
	ctx, cancel := context.WithCancel(context.Background())
	return &roomRecords{rooms: rooms, records: store, log: log, ctx: ctx, cancel: cancel}
}

func (r *roomRecords) write(ctx context.Context, decided domain.Room) {
	if r.ctx.Err() != nil {
		return
	}
	r.running.Go(func() {
		if err := r.record(ctx, decided.ID().String()); err != nil && !errors.Is(err, context.Canceled) {
			r.log.WarnContext(ctx, "bridges: the record of a war room's decision was not written, the next start tries again", "room", decided.ID().String(), "error", err)
		}
	})
}

func (r *roomRecords) record(ctx context.Context, id string) error {
	view, err := r.rooms.Get(ctx, id)
	if err != nil {
		return err
	}
	if view.State != string(domain.RoomStateDecided) {
		return nil
	}
	decisions, err := r.rooms.Decisions(ctx, id)
	if err != nil {
		return err
	}
	previous := ""
	for i, d := range decisions {
		in := roomDecisionOf(view, d, i == 0)
		in.Overrules, in.Replaces = i > 0, cmp.Or(d.Replaces, previous)
		written, _, err := r.records.WriteRoomDecision(ctx, in)
		if err != nil {
			return err
		}
		if i == len(decisions)-1 && view.Decision != nil && view.Decision.Record == "" && written.ID != "" && written.ID != previous {
			if err := r.rooms.Recorded(ctx, id, d.At, written.ID); err != nil && !errors.Is(err, domain.ErrConflict) {
				return err
			}
		}
		previous = written.ID
	}
	return nil
}

func (r *roomRecords) catchUpNow(ctx context.Context) (int, error) {
	list, err := r.rooms.Rooms(ctx, room.Filter{States: []domain.RoomState{domain.RoomStateDecided}})
	if err != nil {
		return 0, err
	}
	var errs []error
	recorded := 0
	for _, v := range list.Rooms {
		if err := r.record(ctx, v.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		recorded++
	}
	return recorded, errors.Join(errs...)
}

func (r *roomRecords) catchUp() {
	r.running.Go(func() {
		if _, err := r.catchUpNow(r.ctx); err != nil && !errors.Is(err, context.Canceled) {
			r.log.Warn("bridges: the decisions of some war rooms were not written to Records, and the next start tries again", "error", err)
		}
	})
}

func (r *roomRecords) close() {
	r.cancel()
	r.running.Wait()
}

func roomDecisionOf(v room.RoomView, d room.DecisionView, first bool) records.RoomDecisionInput {
	in := records.RoomDecisionInput{
		Room: v.ID, Task: v.Task, Goal: v.Goal, Project: v.Project, Topic: v.Topic, Opened: roomOpenedBecause(v.Kind),
		Host: v.Moderator.ID, HostName: v.Moderator.Name, Parties: []string{v.Parties[0].Name, v.Parties[1].Name},
		Decision: d.Text, Rationale: d.Rationale, DecidedBy: d.By, DecidedAt: d.At,
	}
	if d.By == string(domain.RoomByEngine) {
		in.Answers = answersOf(v)
	} else if proposal, proposed := proposalOf(v); first && proposed {
		in.Proposal, in.Answers = proposal, answersOf(v)
	}
	return in
}

func answersOf(v room.RoomView) []records.RoomAnswer {
	var answers []records.RoomAnswer
	for _, said := range v.Said {
		if said.Part == string(domain.RoomPartAnswer) {
			answers = append(answers, records.RoomAnswer{Name: said.Name, Stance: said.Stance, Text: said.Text})
		}
	}
	return answers
}

func proposalOf(v room.RoomView) (string, bool) {
	for _, said := range v.Said {
		if said.Part == string(domain.RoomPartProposal) {
			return said.Text, true
		}
	}
	return "", false
}

func roomOpenedBecause(kind string) string {
	switch domain.RoomTriggerKind(kind) {
	case domain.RoomTriggerReviewPingPong:
		return "The reviewer asked for changes twice in a row in the same category on one task."
	case domain.RoomTriggerWorkBlock:
		return "A builder's block named another task."
	case domain.RoomTriggerMergeConflict:
		return "Two merges of one task in a row ran into a conflict."
	}
	return "The owner opened this war room."
}
