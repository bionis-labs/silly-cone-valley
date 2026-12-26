package records

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultLimit  = 100
	maxLimit      = 500
	maxSearchHits = 50
	searchBatch   = 256
	searchBudget  = 2 * time.Second
	maxQueryBytes = 200
	historyLimit  = 50
	snippetRunes  = 60
)

type ListInput struct {
	Type   string
	Author string
	Item   string
	Status string
	Query  string
	Limit  int
}

type Entry struct {
	ID        string
	Type      string
	Title     string
	Status    string
	Author    string
	DecidedBy string
	Item      string
	Run       string
	Project   string
	Created   time.Time
	Updated   time.Time
	Readable  bool
	Problem   string
	Snippet   string
	Untrusted bool

	SnippetFrom int
	SnippetTo   int
}

type Listing struct {
	Indexing   bool
	Vault      string
	Counts     Counts
	NotRecords int
	Partial    bool
	Records    []Entry
	State      State
}

type Link struct {
	Target string
	ID     string
	Title  string
}

type Backlink struct {
	ID    string
	Type  string
	Title string
}

type Detail struct {
	Record         Entry
	Body           string
	BaseHash       string
	Editable       bool
	Links          []Link
	Backlinks      []Backlink
	History        []Revision
	HistoryProblem string
	Sources        []Source
}

type filter struct {
	recordType domain.RecordType
	author     domain.RecordAuthor
	item       string
	status     domain.RecordStatus
}

func parseFilter(in ListInput) (filter, error) {
	var f filter
	var err error
	if in.Type != "" {
		if f.recordType, err = domain.ParseRecordType(in.Type); err != nil {
			return f, err
		}
	}
	if in.Author != "" {
		if f.author, err = domain.ParseRecordAuthor(in.Author); err != nil {
			return f, err
		}
	}
	if in.Status != "" {
		if f.status, err = domain.ParseRecordStatus(in.Status); err != nil {
			return f, err
		}
	}
	if len(in.Query) > maxQueryBytes || !utf8.ValidString(in.Query) {
		return f, &domain.ValidationError{Field: "q", Reason: fmt.Sprintf("must be text of at most %d bytes", maxQueryBytes)}
	}
	f.item = in.Item
	return f, nil
}

func (f filter) matches(e entry) bool {
	if f.recordType != "" && e.kind() != f.recordType {
		return false
	}
	if f.author == "" && f.item == "" && f.status == "" {
		return true
	}
	return e.readable() && (f.author == "" || e.front.Author == f.author) && (f.item == "" || e.front.Item == f.item) && (f.status == "" || e.front.Status == f.status)
}

func entryView(e entry) Entry {
	view := Entry{ID: e.claimed.String(), Type: string(e.kind()), Readable: e.readable(), Problem: e.problem, Untrusted: e.kind() == domain.RecordResearch && !e.readable()}
	if !e.readable() {
		return view
	}
	f := e.front
	view.Title, view.Status, view.Author, view.DecidedBy = f.Title, string(f.Status), f.Author.String(), f.DecidedBy.String()
	view.Item, view.Run, view.Project, view.Created, view.Updated = f.Item, f.Run.String(), f.Project.String(), f.Created, f.Updated
	view.Untrusted = f.Untrusted
	return view
}

func newestFirst(a, b entry) int {
	return cmp.Or(b.front.Created.Compare(a.front.Created), naturalCompare(string(b.claimed), string(a.claimed)))
}

func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		runA, runB := digitRun(a), digitRun(b)
		if runA > 0 && runB > 0 {
			numA, numB := strings.TrimLeft(a[:runA], "0"), strings.TrimLeft(b[:runB], "0")
			if c := cmp.Or(cmp.Compare(len(numA), len(numB)), cmp.Compare(numA, numB)); c != 0 {
				return c
			}
			a, b = a[runA:], b[runB:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func digitRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func (s *Service) view() (index, bool, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.index, s.built, cmp.Or(s.scanProblem, s.decisionsProblem)
}

func (s *Service) scanned() (index, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.index, s.built && s.scanProblem == ""
}

func (s *Service) List(ctx context.Context, in ListInput) (Listing, error) {
	f, err := parseFilter(in)
	if err != nil {
		return Listing{}, err
	}
	s.syncIfDue(ctx)
	idx, built, scanProblem := s.view()
	state := s.history.State()
	state.Problem = cmp.Or(state.Problem, scanProblem)
	listing := Listing{Indexing: !built, Vault: s.vault.Dir(), Counts: idx.counts, NotRecords: idx.notRecords, State: state, Records: []Entry{}}
	if !built {
		return listing, nil
	}
	candidates := make([]entry, 0, len(idx.newest))
	for _, e := range idx.newest {
		if f.matches(e) {
			candidates = append(candidates, e)
		}
	}
	limit := min(maxLimit, cmp.Or(max(in.Limit, 0), defaultLimit))
	if query := strings.TrimSpace(in.Query); query != "" {
		listing.Records, listing.Partial = s.search(ctx, candidates, query, min(limit, maxSearchHits))
		return listing, nil
	}
	for _, e := range candidates[:min(limit, len(candidates))] {
		listing.Records = append(listing.Records, entryView(e))
	}
	return listing, nil
}

func (s *Service) search(ctx context.Context, candidates []entry, query string, limit int) ([]Entry, bool) {
	hits := []Entry{}
	partial := s.scan(ctx, candidates, func(e entry, body string) bool {
		if snippet, from, to, ok := snippetOf(e.front.Title, body, query); ok {
			view := entryView(e)
			view.Snippet, view.SnippetFrom, view.SnippetTo = snippet, from, to
			hits = append(hits, view)
		}
		return len(hits) < limit
	})
	return hits, partial
}

func (s *Service) Scan(ctx context.Context, types []domain.RecordType, visit func(entry Entry, body string) (more bool)) (partial bool, err error) {
	select {
	case <-s.ready:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	s.syncIfDue(ctx)
	idx, scanned := s.scanned()
	if !scanned {
		return false, ErrScanFailed
	}
	candidates := slices.DeleteFunc(slices.Clone(idx.newest), func(e entry) bool { return !slices.Contains(types, e.kind()) })
	partial = s.scan(ctx, candidates, func(e entry, body string) bool { return visit(entryView(e), body) })
	return partial, ctx.Err()
}

func (s *Service) scan(ctx context.Context, candidates []entry, visit func(e entry, body string) (more bool)) (partial bool) {
	start := s.env.Now()
	remaining := slices.DeleteFunc(slices.Clone(candidates), func(e entry) bool { return !e.readable() })
	stopped := false
	for len(remaining) > 0 {
		batch := remaining[:min(searchBatch, len(remaining))]
		remaining = remaining[len(batch):]
		paths := make([]string, len(batch))
		for i, e := range batch {
			paths[i] = e.path
		}
		for i, read := range s.vault.ReadMany(ctx, paths) {
			if stopped || s.env.Now().Sub(start) > searchBudget || ctx.Err() != nil {
				return true
			}
			if read.Err != nil || !read.Found.Readable() {
				continue
			}
			stopped = !visit(batch[i], read.Found.Record.Body())
		}
	}
	return false
}

func snippetOf(title, body, query string) (string, int, int, bool) {
	for _, text := range []string{title, body} {
		if from, to := indexFold(text, query); from >= 0 {
			snippet, start, end := around(text, from, to)
			return snippet, start, end, true
		}
	}
	return "", 0, 0, false
}

func around(text string, from, to int) (string, int, int) {
	before, match, after := []rune(text[:from]), []rune(text[from:to]), []rune(text[to:])
	var out []rune
	tail := ""
	if len(before) > snippetRunes {
		before, out = before[len(before)-snippetRunes:], []rune{'…'}
	}
	if len(after) > snippetRunes {
		after, tail = after[:snippetRunes], "…"
	}
	spaced := true
	emit := func(runes []rune) {
		for _, r := range runes {
			switch {
			case !unicode.IsSpace(r):
				out, spaced = append(out, r), false
			case !spaced:
				out, spaced = append(out, ' '), true
			}
		}
	}
	emit(before)
	start := len(out)
	emit(match)
	end := len(out)
	emit(after)
	if spaced && len(out) > 0 && out[len(out)-1] == ' ' {
		out = out[:len(out)-1]
	}
	return string(out) + tail, min(start, len(out)), min(end, len(out))
}

func indexFold(text, query string) (int, int) {
	first, _ := utf8.DecodeRuneInString(query)
	for i, r := range text {
		if foldEqual(r, first) {
			if end, ok := prefixFold(text[i:], query); ok {
				return i, i + end
			}
		}
	}
	return -1, -1
}

func prefixFold(text, query string) (int, bool) {
	n := 0
	for _, q := range query {
		if n >= len(text) {
			return 0, false
		}
		r, size := utf8.DecodeRuneInString(text[n:])
		if !foldEqual(r, q) {
			return 0, false
		}
		n += size
	}
	return n, true
}

func foldEqual(a, b rune) bool {
	return a == b || unicode.ToLower(unicode.ToUpper(a)) == unicode.ToLower(unicode.ToUpper(b))
}

func (s *Service) Get(ctx context.Context, rawID string) (Detail, error) {
	id, err := domain.ParseRecordID(rawID)
	if err != nil {
		return Detail{}, err
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return Detail{}, ctx.Err()
	}
	s.syncIfDue(ctx)
	idx, _, _ := s.view()
	e, ok := idx.byID[id]
	if !ok {
		return Detail{}, domain.NotFound("record", id)
	}
	found, err := s.vault.Read(ctx, e.path)
	detail := Detail{Record: entryView(e), Links: linksOf(idx, e), Backlinks: backlinksOf(idx, e)}
	switch {
	case ctx.Err() != nil:
		return Detail{}, ctx.Err()
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, ErrNotListed):
		return Detail{}, domain.NotFound("record", id)
	case err != nil:
		detail.Record.Readable, detail.Record.Problem = false, ProblemUnreadable
	default:
		detail.Body = cmp.Or(found.Raw, found.Record.Body())
		detail.BaseHash, detail.Editable = found.Hash, found.ReadOnlyReason() == ""
		if found.Record.Front().Type == domain.RecordResearch {
			detail.Sources = sourcesOf(idx, found.Record.Body())
		}
	}
	return s.withHistory(ctx, e, detail), nil
}

func linksOf(idx index, e entry) []Link {
	links := make([]Link, 0, len(e.links))
	for _, target := range e.links {
		link := Link{Target: target}
		if linked, ok := idx.byID[targetOf(target)]; ok {
			link.ID, link.Title = linked.claimed.String(), linked.front.Title
		}
		links = append(links, link)
	}
	return links
}

func backlinksOf(idx index, e entry) []Backlink {
	backlinks := make([]Backlink, 0, len(idx.backlinks[e.claimed]))
	for _, from := range idx.backlinks[e.claimed] {
		source := idx.byID[from]
		backlinks = append(backlinks, Backlink{ID: from.String(), Type: string(source.kind()), Title: source.front.Title})
	}
	slices.SortFunc(backlinks, func(a, b Backlink) int { return cmp.Compare(a.ID, b.ID) })
	return backlinks
}

func (s *Service) withHistory(ctx context.Context, e entry, detail Detail) Detail {
	if s.isSyncing() {
		detail.HistoryProblem, detail.History = HistoryBusy, []Revision{}
		return detail
	}
	revisions, err := s.history.Log(ctx, e.path, historyLimit)
	if err != nil {
		detail.HistoryProblem = HistoryUnreadable
	}
	detail.History = revisions
	if detail.History == nil {
		detail.History = []Revision{}
	}
	return detail
}

type Content struct {
	Type    domain.RecordType
	Item    string
	Author  string
	Project string
	Status  domain.RecordStatus
	Body    string
}

func (s *Service) Body(ctx context.Context, rawID string) (Content, error) {
	id, err := domain.ParseRecordID(rawID)
	if err != nil {
		return Content{}, err
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return Content{}, ctx.Err()
	}
	s.syncIfDue(ctx)
	idx, _, _ := s.view()
	e, ok := idx.byID[id]
	if !ok {
		return Content{}, domain.NotFound("record", id)
	}
	found, err := s.vault.Read(ctx, e.path)
	switch {
	case ctx.Err() != nil:
		return Content{}, ctx.Err()
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, ErrNotListed), err == nil && !found.Readable():
		return Content{}, domain.NotFound("record", id)
	case err != nil:
		return Content{}, err
	}
	front := found.Record.Front()
	return Content{Type: front.Type, Item: front.Item, Author: front.Author.String(), Project: front.Project.String(), Status: front.Status, Body: found.Record.Body()}, nil
}

var ErrBusy = fmt.Errorf("%w: git is busy", domain.ErrConflict)

func (s *Service) Diff(ctx context.Context, rawID, rawCommit string) (RevisionDiff, error) {
	id, err := domain.ParseRecordID(rawID)
	if err != nil {
		return RevisionDiff{}, err
	}
	hash, err := domain.ParseGitHash(rawCommit)
	if err != nil {
		return RevisionDiff{}, &domain.ValidationError{Field: "commit", Reason: "must be the 40 or 64 character hash of a revision"}
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return RevisionDiff{}, ctx.Err()
	}
	s.syncIfDue(ctx)
	idx, _, _ := s.view()
	e, ok := idx.byID[id]
	if !ok {
		return RevisionDiff{}, domain.NotFound("record", id)
	}
	if s.isSyncing() {
		return RevisionDiff{}, ErrBusy
	}
	return s.history.Diff(ctx, e.path, hash.String())
}
