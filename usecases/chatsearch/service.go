package chatsearch

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const PageSize = 30

const (
	KindChat = "chat"
	KindRoom = "room"
)

const (
	RoleOwner    = "owner"
	RolePersona  = "persona"
	RoleSchedule = "schedule"
)

type Line struct {
	Seq       uint64
	At        time.Time
	Persona   domain.PersonaID
	Run       domain.RunID
	Room      domain.RoomID
	Owner     bool
	Workspace string
	Text      string
}

type Store interface {
	ChatLines(ctx context.Context, terms []string, before uint64, visit func(Line) (more bool)) error
	ChatAround(ctx context.Context, seq uint64, each int) ([]Line, error)
}

type Query struct {
	Text    string
	Persona string
	Before  uint64
	OwnChat bool
}

type Result struct {
	Seq     uint64
	At      time.Time
	Kind    string
	Persona domain.PersonaID
	Run     domain.RunID
	Room    domain.RoomID
	Role    string
	Engine  domain.EngineMessage
	Snippet []Part
}

type Page struct {
	Results []Result
	Next    uint64
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

func (s *Service) Search(ctx context.Context, q Query) (Page, error) {
	var only domain.PersonaID
	if q.Persona != "" {
		id, err := domain.ParsePersonaID(q.Persona)
		if err != nil {
			return Page{}, err
		}
		only = id
	}
	words := terms(q.Text)
	if len(words) == 0 {
		return Page{}, nil
	}
	var page Page
	err := s.store.ChatLines(ctx, words, q.Before, func(line Line) bool {
		if !onAPage(line) || only != "" && line.Persona != only || q.OwnChat && !ownChat(line) {
			return true
		}
		result := resultOf(line, words)
		if result.Role == RoleSchedule && !slices.ContainsFunc(result.Snippet, func(p Part) bool { return p.Match }) {
			return true
		}
		if len(page.Results) == PageSize {
			page.Next = page.Results[PageSize-1].Seq
			return false
		}
		page.Results = append(page.Results, result)
		return true
	})
	if err != nil {
		return Page{}, err
	}
	return page, nil
}

func (s *Service) Around(ctx context.Context, persona domain.PersonaID, seq uint64, each int) ([]Line, error) {
	lines, err := s.store.ChatAround(ctx, seq, each)
	if err != nil {
		return nil, err
	}
	lines = slices.DeleteFunc(lines, func(l Line) bool { return l.Persona != persona || !onAPage(l) || !ownChat(l) })
	if !slices.ContainsFunc(lines, func(l Line) bool { return l.Seq == seq }) {
		return nil, fmt.Errorf("%w: message %d", domain.ErrNotFound, seq)
	}
	return lines, nil
}

func ownChat(l Line) bool {
	if l.Room != "" {
		return false
	}
	return l.Engine().Kind != domain.EngineBriefing
}

func (l Line) Engine() domain.EngineMessage {
	if !l.Owner {
		return domain.EngineMessage{}
	}
	message, _ := domain.EngineMessageOf(l.Text)
	return message
}

func onAPage(l Line) bool {
	if l.Room != "" {
		return true
	}
	return l.Persona != "" && !thread.HiddenWorkspace(l.Workspace) && !(l.Owner && thread.EngineWrote(l.Text))
}

func resultOf(l Line, words []string) Result {
	out := Result{Seq: l.Seq, At: l.At, Kind: KindChat, Persona: l.Persona, Run: l.Run, Room: l.Room, Role: RolePersona, Engine: l.Engine(), Snippet: snippet(l.Text, words)}
	if l.Room != "" {
		out.Kind = KindRoom
	}
	if l.Owner {
		out.Role = RoleOwner
		if notice, ok := domain.ScheduleNoticeOf(l.Text); ok && l.Room == "" {
			out.Role = RoleSchedule
			out.Snippet = snippet(notice.Name+". "+notice.Text+" "+notice.Read, words)
		}
	}
	return out
}
