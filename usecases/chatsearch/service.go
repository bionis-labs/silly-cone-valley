package chatsearch

import (
	"context"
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
	RoleOwner   = "owner"
	RolePersona = "persona"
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
}

type Query struct {
	Text    string
	Persona string
	Before  uint64
}

type Result struct {
	Seq     uint64
	At      time.Time
	Kind    string
	Persona domain.PersonaID
	Run     domain.RunID
	Room    domain.RoomID
	Role    string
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
		if !onAPage(line) || only != "" && line.Persona != only {
			return true
		}
		if len(page.Results) == PageSize {
			page.Next = page.Results[PageSize-1].Seq
			return false
		}
		page.Results = append(page.Results, resultOf(line, words))
		return true
	})
	if err != nil {
		return Page{}, err
	}
	return page, nil
}

func onAPage(l Line) bool {
	if l.Room != "" {
		return true
	}
	return l.Persona != "" && !thread.HiddenWorkspace(l.Workspace) && !(l.Owner && thread.EngineWrote(l.Text))
}

func resultOf(l Line, words []string) Result {
	out := Result{Seq: l.Seq, At: l.At, Kind: KindChat, Persona: l.Persona, Run: l.Run, Room: l.Room, Role: RolePersona, Snippet: snippet(l.Text, words)}
	if l.Room != "" {
		out.Kind = KindRoom
	}
	if l.Owner {
		out.Role = RoleOwner
	}
	return out
}
