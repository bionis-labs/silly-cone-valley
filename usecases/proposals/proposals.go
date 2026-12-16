package proposals

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const DecidedShown = 20

type Repository interface {
	AddProposal(ctx context.Context, p domain.NoteProposal, events ...domain.Event) (waiting int, err error)
	UpdateProposal(ctx context.Context, id domain.ProposalID, change func(domain.NoteProposal) (domain.NoteProposal, []domain.Event, error)) (domain.NoteProposal, error)
	GetProposal(ctx context.Context, id domain.ProposalID) (domain.NoteProposal, error)
	Proposals(ctx context.Context, decided int) (Snapshot, error)
}

type Snapshot struct {
	AsOf      uint64
	Proposals []domain.NoteProposal
}

type Notes interface {
	Find(ctx context.Context, persona domain.PersonaID, note domain.Note, at time.Time) (domain.RecordID, bool, error)
	SaveAccepted(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note, at time.Time) (domain.RecordID, error)
}

type Environment interface {
	Now() time.Time
	NewID() string
}

type Service struct {
	repo  Repository
	notes Notes
	env   Environment
	mu    sync.Mutex
}

func New(repo Repository, notes Notes, env Environment) *Service {
	return &Service{repo: repo, notes: notes, env: env}
}

type View struct {
	ID       string
	Persona  string
	Run      string
	Title    string
	Text     string
	State    string
	Proposed time.Time
	Decided  time.Time
	Record   string
	Reason   string
	Replayed bool
}

func viewOf(p domain.NoteProposal) View {
	return View{
		ID: p.ID().String(), Persona: p.PersonaID().String(), Run: p.RunID().String(), Title: p.Note().Title(), Text: p.Note().Text(),
		State: string(p.State()), Proposed: p.ProposedAt(), Decided: p.DecidedAt(), Record: p.Record().String(), Reason: p.Reason(),
	}
}

type Listing struct {
	AsOf  uint64
	Views []View
}

func (s *Service) Propose(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note) (waiting int, err error) {
	id, err := domain.ParseProposalID(s.env.NewID())
	if err != nil {
		return 0, err
	}
	proposal, events, err := domain.ProposeNote(id, persona, run, note, s.env.Now())
	if err != nil {
		return 0, err
	}
	return s.repo.AddProposal(ctx, proposal, events...)
}

func (s *Service) ListProposals(ctx context.Context) (Listing, error) {
	snap, err := s.repo.Proposals(ctx, DecidedShown)
	if err != nil {
		return Listing{}, err
	}
	views := make([]View, 0, len(snap.Proposals))
	for _, p := range snap.Proposals {
		views = append(views, viewOf(p))
	}
	return Listing{AsOf: snap.AsOf, Views: views}, nil
}

func (s *Service) AcceptProposal(ctx context.Context, proposalID string) (View, error) {
	ctx = context.WithoutCancel(ctx)
	id, err := domain.ParseProposalID(proposalID)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	proposal, err := s.repo.GetProposal(ctx, id)
	if err != nil {
		return View{}, err
	}
	var record domain.RecordID
	if proposal.Pending() {
		var found bool
		record, found, err = s.notes.Find(ctx, proposal.PersonaID(), proposal.Note(), proposal.ProposedAt())
		if err != nil {
			return View{}, err
		}
		if !found {
			if record, err = s.notes.SaveAccepted(ctx, proposal.PersonaID(), proposal.RunID(), proposal.Note(), proposal.ProposedAt()); err != nil {
				return View{}, err
			}
		}
	}
	decided, err := s.repo.UpdateProposal(ctx, id, func(current domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return current.Accept(record, s.env.Now())
	})
	if err != nil {
		return View{}, refusal(err)
	}
	view := viewOf(decided)
	view.Replayed = !proposal.Pending()
	return view, nil
}

func (s *Service) RejectProposal(ctx context.Context, proposalID, reason string) (View, error) {
	id, err := domain.ParseProposalID(proposalID)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	proposal, err := s.repo.GetProposal(ctx, id)
	if err != nil {
		return View{}, err
	}
	if proposal.Pending() {
		if _, written, err := s.notes.Find(ctx, proposal.PersonaID(), proposal.Note(), proposal.ProposedAt()); err != nil {
			return View{}, err
		} else if written {
			return View{}, &RefusedError{Reason: "This note was already written to the vault by an accept that did not finish. Accept it to finish, because it is not deleted from the vault."}
		}
	}
	decided, err := s.repo.UpdateProposal(ctx, id, func(current domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return current.Reject(reason, s.env.Now())
	})
	if err != nil {
		return View{}, refusal(err)
	}
	return viewOf(decided), nil
}

type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return domain.ErrConflict.Error() + ": " + e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }

func refusal(err error) error {
	if conflict, ok := errors.AsType[*domain.ConflictError](err); ok {
		return &RefusedError{Reason: conflict.Reason}
	}
	return err
}
