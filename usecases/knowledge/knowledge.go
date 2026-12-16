package knowledge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	folder       = "knowledge"
	defaultLimit = 200
	maxLimit     = 500
	historyLimit = 50
	maxQuery     = 200
)

type Entry struct {
	ID            domain.RecordID
	Place         domain.KnowledgePlace
	Title         string
	When          string
	Text          string
	Retired       bool
	Author        domain.RecordAuthor
	UpdatedBy     domain.RecordAuthor
	RetiredBy     domain.RecordAuthor
	RetiredReason string
	Item          string
	Run           domain.RunID
	Created       time.Time
	Updated       time.Time
	Stale         bool
	Hash          string
	record        domain.Record
}

func entryOf(f records.Found, now time.Time) Entry {
	front := f.Record.Front()
	place, _ := domain.KnowledgePlaceOf(f.ID)
	return Entry{
		ID: f.ID, Place: place, Title: front.Title, When: front.When, Text: f.Record.Body(), Retired: front.Status == domain.RecordRetired,
		Author: front.Author, UpdatedBy: cmp.Or(front.UpdatedBy, front.Author), RetiredBy: front.RetiredBy, RetiredReason: front.RetiredReason,
		Item: front.Item, Run: front.Run, Created: front.Created, Updated: front.Updated, Hash: f.Hash, record: f.Record,
		Stale: front.Status == domain.RecordAccepted && domain.KnowledgeStale(front.Updated, now),
	}
}

type Writer struct {
	Author domain.RecordAuthor
	Run    domain.RunID
	Item   string
}

func (w Writer) by() domain.KnowledgeBy {
	return domain.KnowledgeBy{Author: w.Author, Run: w.Run, Item: w.Item}
}

type RefusedError struct {
	Reason  string
	Current *Entry
}

func (e *RefusedError) Error() string { return e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }

type Service struct {
	vault   Vault
	history History
	places  Places
	env     Environment
	zone    *time.Location
	copies  Copies
	runsDir string

	mu       sync.Mutex
	offersMu sync.Mutex
	offers   map[domain.RunID]*offer
}

func New(vault Vault, history History, places Places, env Environment) *Service {
	return &Service{vault: vault, history: history, places: places, env: env, zone: time.Local, offers: map[domain.RunID]*offer{}}
}

func (s *Service) WithZone(zone *time.Location) *Service {
	s.zone = zone
	return s
}

func (s *Service) WithCopies(copies Copies, runsDir string) *Service {
	s.copies, s.runsDir = copies, runsDir
	return s
}

func (s *Service) Start(ctx context.Context) error {
	if s.copies == nil || s.runsDir == "" {
		return nil
	}
	return s.copies.DiscardAll(ctx, s.runsDir)
}

func (s *Service) all(ctx context.Context) ([]Entry, int, error) {
	now := s.env.Now()
	var entries []Entry
	unreadable := 0
	err := s.vault.Scan(ctx, folder, func(f records.Found) error {
		if !f.Readable() || f.Record.Front().Type != domain.RecordKnowledge || f.Record.ID() != f.ID {
			unreadable++
			return nil
		}
		entries = append(entries, entryOf(f, now))
		return nil
	})
	return entries, unreadable, err
}

func (s *Service) read(ctx context.Context, id domain.RecordID) (Entry, error) {
	found, err := s.vault.Read(ctx, id.Path())
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, records.ErrNotListed):
		return Entry{}, domain.NotFound("knowledge entry", id)
	case err != nil:
		return Entry{}, err
	case !found.Readable() || found.Record.Front().Type != domain.RecordKnowledge:
		return Entry{}, &records.ReadOnlyError{Reason: records.ReasonUnreadable}
	}
	return entryOf(found, s.env.Now()), nil
}

func parseEntryID(raw string) (domain.RecordID, error) {
	id, err := domain.ParseRecordID(raw)
	if err != nil {
		return "", err
	}
	if _, ok := domain.KnowledgePlaceOf(id); !ok {
		return "", &domain.ValidationError{Field: "id", Reason: "is not the id of a knowledge entry"}
	}
	return id, nil
}

type ListInput struct {
	Level   string
	Project string
	Root    string
	Author  string
	Item    string
	Query   string
	Retired bool
	Stale   bool
	Limit   int
}

type Count struct {
	Place domain.KnowledgePlace
	Count int
}

type Listing struct {
	Entries    []Entry
	Matched    int
	Counts     []Count
	Retired    int
	Stale      int
	Unreadable int
}

type filter struct {
	level   domain.KnowledgeLevel
	project domain.ProjectID
	root    domain.RootID
	author  domain.RecordAuthor
	item    string
	query   string
	retired bool
	stale   bool
}

func parseFilter(in ListInput) (filter, error) {
	f := filter{retired: in.Retired, stale: in.Stale, item: in.Item, query: strings.ToLower(strings.TrimSpace(in.Query))}
	var err error
	if in.Level != "" {
		if f.level, err = domain.ParseKnowledgeLevel(in.Level); err != nil {
			return f, err
		}
	}
	if in.Project != "" {
		if f.project, err = domain.ParseProjectID(in.Project); err != nil {
			return f, err
		}
	}
	if in.Root != "" {
		if f.root, err = domain.ParseRootID(in.Root); err != nil {
			return f, err
		}
	}
	if in.Author != "" {
		if f.author, err = domain.ParseRecordAuthor(in.Author); err != nil {
			return f, err
		}
	}
	if len(in.Query) > maxQuery {
		return f, &domain.ValidationError{Field: "query", Reason: fmt.Sprintf("must be at most %d bytes", maxQuery)}
	}
	return f, nil
}

func (f filter) matches(e Entry) bool {
	switch {
	case e.Retired && !f.retired, f.stale && !e.Stale:
		return false
	case f.level != "" && e.Place.Level != f.level:
		return false
	case f.project != "" && e.Place.Project != f.project, f.root != "" && e.Place.Root != f.root:
		return false
	case f.author != "" && e.Author != f.author, f.item != "" && e.Item != f.item:
		return false
	}
	return f.query == "" || slices.ContainsFunc([]string{e.Title, e.When, e.Text}, func(text string) bool { return strings.Contains(strings.ToLower(text), f.query) })
}

func (s *Service) List(ctx context.Context, in ListInput) (Listing, error) {
	f, err := parseFilter(in)
	if err != nil {
		return Listing{}, err
	}
	entries, unreadable, err := s.all(ctx)
	if err != nil {
		return Listing{}, err
	}
	listing := Listing{Entries: []Entry{}, Unreadable: unreadable}
	counts := map[domain.KnowledgePlace]int{}
	for _, e := range entries {
		switch {
		case e.Retired:
			listing.Retired++
		default:
			counts[e.Place]++
		}
		if e.Stale {
			listing.Stale++
		}
		if f.matches(e) {
			listing.Entries = append(listing.Entries, e)
		}
	}
	for place, n := range counts {
		listing.Counts = append(listing.Counts, Count{Place: place, Count: n})
	}
	slices.SortFunc(listing.Counts, func(a, b Count) int {
		return cmp.Or(cmp.Compare(a.Place.Project, b.Place.Project), cmp.Compare(a.Place.Root, b.Place.Root))
	})
	order := func(a, b Entry) int { return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID)) }
	if f.stale {
		order = func(a, b Entry) int { return cmp.Or(a.Updated.Compare(b.Updated), cmp.Compare(a.ID, b.ID)) }
	}
	slices.SortFunc(listing.Entries, order)
	listing.Matched = len(listing.Entries)
	limit := min(maxLimit, cmp.Or(max(in.Limit, 0), defaultLimit))
	listing.Entries = listing.Entries[:min(limit, len(listing.Entries))]
	return listing, nil
}

type Detail struct {
	Entry          Entry
	History        []records.Revision
	HistoryProblem string
}

type Tally struct {
	Kept    int
	Changed int
	Retired int
	Stale   int
}

func (s *Service) Tally(ctx context.Context, since, until time.Time) (Tally, error) {
	entries, _, err := s.all(ctx)
	if err != nil {
		return Tally{}, err
	}
	within := func(t time.Time) bool { return !t.Before(since) && t.Before(until) }
	var t Tally
	for _, e := range entries {
		switch {
		case e.Retired && within(e.Updated):
			t.Retired++
		case within(e.Created):
			t.Kept++
		case within(e.Updated):
			t.Changed++
		}
		if e.Stale {
			t.Stale++
		}
	}
	return t, nil
}

func (s *Service) Get(ctx context.Context, raw string) (Detail, error) {
	id, err := parseEntryID(raw)
	if err != nil {
		return Detail{}, err
	}
	e, err := s.read(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Entry: e, History: []records.Revision{}}
	if revisions, err := s.history.Log(ctx, id.Path(), historyLimit); err != nil {
		detail.HistoryProblem = records.HistoryUnreadable
	} else if revisions != nil {
		detail.History = revisions
	}
	return detail, nil
}

func (s *Service) Diff(ctx context.Context, raw, rawCommit string) (records.RevisionDiff, error) {
	id, err := parseEntryID(raw)
	if err != nil {
		return records.RevisionDiff{}, err
	}
	hash, err := domain.ParseGitHash(rawCommit)
	if err != nil {
		return records.RevisionDiff{}, &domain.ValidationError{Field: "commit", Reason: "must be the 40 or 64 character hash of a revision"}
	}
	return s.history.Diff(ctx, id.Path(), hash.String())
}
