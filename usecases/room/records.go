package room

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type RunUsage interface {
	UsageByFolder(ctx context.Context, since time.Time, prefix string) ([]run.FolderUsage, error)
}

type Usage struct {
	Opened     int
	Decided    int
	ToYou      int
	Closed     int
	Runs       int
	Turns      int
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
}

func (s *Service) WithUsage(usage RunUsage) *Service {
	s.usage = usage
	return s
}

func (s *Service) Decisions(ctx context.Context, id string) ([]DecisionView, error) {
	room, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	var decisions []DecisionView
	for after := uint64(0); ; {
		page, err := s.repo.RoomHistory(ctx, room.ID(), after, historyPage)
		if err != nil {
			return nil, err
		}
		for _, entry := range page {
			after = entry.Seq
			if decided, ok := entry.Event.(domain.RoomDecided); ok {
				decisions = append(decisions, DecisionView{Text: decided.Decision, Rationale: decided.Rationale, By: string(decided.By), At: decided.At, Replaces: decided.Replaces})
			}
		}
		if len(page) < historyPage {
			return decisions, nil
		}
	}
}

func (s *Service) Recorded(ctx context.Context, id string, decidedAt time.Time, record string) error {
	parsed, err := domain.ParseRoomID(id)
	if err != nil {
		return err
	}
	_, err = s.repo.UpdateRoom(ctx, parsed, func(r domain.Room) (domain.Room, []domain.Event, error) {
		next, err := r.Recorded(decidedAt, record)
		return next, nil, err
	})
	return err
}

func (s *Service) Usage(ctx context.Context, since time.Time) (Usage, error) {
	found, err := s.repo.Rooms(ctx, Filter{})
	if err != nil {
		return Usage{}, err
	}
	var usage Usage
	for _, r := range found.Rooms {
		if r.OpenedAt().Before(since) {
			continue
		}
		usage.Opened++
		switch r.State() {
		case domain.RoomStateDecided:
			usage.Decided++
		case domain.RoomStateEscalated:
			usage.ToYou++
		case domain.RoomStateClosed:
			usage.Closed++
		}
	}
	if s.usage == nil {
		return usage, nil
	}
	folders, err := s.usage.UsageByFolder(ctx, since, FolderPrefix)
	if err != nil {
		return Usage{}, err
	}
	for _, f := range folders {
		if !isTurnFolder(f.Folder) {
			continue
		}
		usage.Runs += f.Runs
		usage.Turns += f.Turns
		usage.Input += f.Input
		usage.Output += f.Output
		usage.CacheRead += f.CacheRead
		usage.CacheWrite += f.CacheWrite
	}
	return usage, nil
}

func isTurnFolder(folder string) bool {
	rest, found := strings.CutPrefix(folder, FolderPrefix)
	cut := strings.LastIndex(rest, "-")
	if !found || cut < 0 {
		return false
	}
	if _, err := strconv.Atoi(rest[cut+1:]); err != nil {
		return false
	}
	_, err := domain.ParseRoomID(rest[:cut])
	return err == nil
}
