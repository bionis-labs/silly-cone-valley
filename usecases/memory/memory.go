package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxNotes    = 500
	recallLimit = 8
	recentLimit = 12
)

type Note struct {
	ID    string
	Title string
	Text  string
	At    time.Time
}

type LogEntry struct {
	At      time.Time
	Kind    string
	Subject string
	Text    string
}

type Notes interface {
	Save(ctx context.Context, persona domain.PersonaID, run domain.RunID, note Note) error
	List(ctx context.Context, persona domain.PersonaID) ([]Note, error)
}

type Log interface {
	Entries(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]LogEntry, error)
}

type Roster interface {
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
}

type Proposer interface {
	Propose(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note) (waiting int, err error)
}

type Service struct {
	notes    Notes
	log      Log
	roster   Roster
	now      func() time.Time
	proposer Proposer
}

func (s *Service) WithProposer(p Proposer) *Service {
	s.proposer = p
	return s
}

func New(notes Notes, log Log, roster Roster, now func() time.Time) *Service {
	return &Service{notes: notes, log: log, roster: roster, now: now}
}

type Recollection struct {
	Persona string
	Role    string
	Log     []LogEntry
	Notes   []Note
	Zone    *time.Location
}

func (s *Service) Recall(ctx context.Context, askerID, subjectID domain.PersonaID, query string) (Recollection, error) {
	subject, err := s.roster.Get(ctx, cmp.Or(subjectID, askerID))
	if err != nil {
		return Recollection{}, err
	}
	entries, err := s.log.Entries(ctx, subject.ID(), subject.Role())
	if err != nil {
		return Recollection{}, err
	}
	notes, err := s.notes.List(ctx, subject.ID())
	if err != nil {
		return Recollection{}, err
	}
	slices.SortStableFunc(entries, func(a, b LogEntry) int { return b.At.Compare(a.At) })
	slices.SortStableFunc(notes, func(a, b Note) int { return b.At.Compare(a.At) })
	terms := termsOf(query)
	if len(terms) == 0 {
		return Recollection{Persona: subject.ID().String(), Role: subject.Role().String(), Log: head(entries, recentLimit), Notes: head(notes, recentLimit), Zone: s.now().Location()}, nil
	}
	return Recollection{
		Persona: subject.ID().String(), Role: subject.Role().String(),
		Log:   best(entries, terms, func(e LogEntry) string { return e.Kind + " " + e.Subject + " " + e.Text }),
		Notes: best(notes, terms, func(n Note) string { return n.Title + " " + n.Text }),
		Zone:  s.now().Location(),
	}, nil
}

type Remembered struct {
	Note     Note
	Proposed bool
	Waiting  int
}

func (s *Service) Remember(ctx context.Context, persona domain.PersonaID, run domain.RunID, title, text string) (Remembered, error) {
	saver, err := s.roster.Get(ctx, persona)
	if err != nil {
		return Remembered{}, err
	}
	if !saver.NotesEnabled() {
		return Remembered{}, fmt.Errorf("%w: saving notes is switched off for you. Carry on without a note; the owner can switch it on from your profile", domain.ErrConflict)
	}
	parsed, err := domain.ParseNote(title, text)
	if err != nil {
		return Remembered{}, err
	}
	note := Note{Title: parsed.Title(), Text: parsed.Text(), At: s.now()}
	if saver.NotesProposed() {
		return s.propose(ctx, persona, run, parsed, note)
	}
	existing, err := s.notes.List(ctx, persona)
	if err != nil {
		return Remembered{}, err
	}
	if len(existing) >= MaxNotes {
		return Remembered{}, fmt.Errorf("%w: this persona already has %d notes, ask the owner to tidy them", domain.ErrConflict, MaxNotes)
	}
	return Remembered{Note: note}, s.notes.Save(ctx, persona, run, note)
}

func (s *Service) propose(ctx context.Context, persona domain.PersonaID, run domain.RunID, parsed domain.Note, note Note) (Remembered, error) {
	if s.proposer == nil {
		return Remembered{}, fmt.Errorf("%w: notes are set to wait for the owner, and nobody is wired to take them", domain.ErrConflict)
	}
	waiting, err := s.proposer.Propose(ctx, persona, run, parsed)
	return Remembered{Note: note, Proposed: true, Waiting: waiting}, err
}

func (s *Service) NotesEnabled(ctx context.Context, id domain.PersonaID) bool {
	p, err := s.roster.Get(ctx, id)
	return err != nil || p.NotesEnabled()
}

func (s *Service) Notes(ctx context.Context, persona domain.PersonaID) ([]Note, error) {
	notes, err := s.notes.List(ctx, persona)
	slices.SortStableFunc(notes, func(a, b Note) int { return b.At.Compare(a.At) })
	return notes, err
}

func (s *Service) Entries(ctx context.Context, persona domain.PersonaID) ([]LogEntry, error) {
	p, err := s.roster.Get(ctx, persona)
	if err != nil {
		return nil, err
	}
	entries, err := s.log.Entries(ctx, persona, p.Role())
	slices.SortStableFunc(entries, func(a, b LogEntry) int { return b.At.Compare(a.At) })
	return entries, err
}

func head[T any](items []T, n int) []T {
	if len(items) > n {
		return items[:n]
	}
	return items
}

func termsOf(query string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(word) >= 3 && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	return out
}

func best[T any](items []T, terms []string, text func(T) string) []T {
	type scored struct {
		item  T
		score int
	}
	var hits []scored
	for _, item := range items {
		haystack := strings.ToLower(text(item))
		score := 0
		for _, term := range terms {
			if strings.Contains(haystack, term) {
				score++
			}
		}
		if score > 0 {
			hits = append(hits, scored{item, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int { return b.score - a.score })
	out := make([]T, 0, min(len(hits), recallLimit))
	for _, h := range head(hits, recallLimit) {
		out = append(out, h.item)
	}
	return out
}
