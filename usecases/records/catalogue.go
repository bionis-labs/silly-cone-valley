package records

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	syncEvery         = 5 * time.Second
	ProblemUnreadable = "the file could not be read"
	ProblemDecisions  = "the decisions of approved plans could not be checked against the vault's history"
	ProblemScan       = "some records could not be read"
	HistoryBusy       = "git is busy"
	HistoryUnreadable = "the history could not be read"
)

type entry struct {
	path    string
	pathID  domain.RecordID
	claimed domain.RecordID
	front   domain.Frontmatter
	links   []string
	problem string
}

func (e entry) readable() bool { return e.problem == "" }

func (e entry) kind() domain.RecordType {
	if e.readable() {
		return e.front.Type
	}
	return e.pathID.Type()
}

func entryOf(f Found) entry {
	e := entry{path: f.Path, pathID: f.ID, claimed: f.ID}
	if f.Problem != "" {
		e.problem = f.Problem
		return e
	}
	e.front = f.Record.Front()
	e.claimed = e.front.ID
	e.links = f.Record.Links()
	return e
}

type Counts struct {
	Note      int
	Decision  int
	Standup   int
	Research  int
	Knowledge int
}

type index struct {
	items      []entry
	newest     []entry
	byID       map[domain.RecordID]entry
	backlinks  map[domain.RecordID][]domain.RecordID
	counts     Counts
	notRecords int
}

type Service struct {
	vault   Vault
	history History
	env     Environment

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	ready  chan struct{}

	gate     sync.Mutex
	syncing  bool
	closed   bool
	lastSync time.Time

	mu               sync.RWMutex
	files            map[string]entry
	notRecords       map[string]struct{}
	index            index
	head             string
	built            bool
	rebuilding       bool
	replay           []entry
	written          map[string]struct{}
	scanProblem      string
	decisionsProblem string
	starting         sync.Once
	deciding         sync.Mutex
	publishing       sync.Mutex
	opener           Opener
}

func New(vault Vault, history History, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		vault: vault, history: history, env: env, ctx: ctx, cancel: cancel, ready: make(chan struct{}),
		files: map[string]entry{}, notRecords: map[string]struct{}{}, written: map[string]struct{}{}, rebuilding: true, syncing: true,
	}
}

func (s *Service) Start() {
	s.starting.Do(func() {
		s.gate.Lock()
		defer s.gate.Unlock()
		if s.closed {
			return
		}
		s.wg.Go(func() {
			defer close(s.ready)
			s.synchronise(s.ctx)
			s.endSync()
		})
	})
}

func (s *Service) Close() {
	s.gate.Lock()
	s.closed = true
	s.gate.Unlock()
	s.cancel()
	s.wg.Wait()
}

func (s *Service) Ready() <-chan struct{} { return s.ready }

func (s *Service) syncIfDue(ctx context.Context) {
	done := s.beginSync()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (s *Service) beginSync() <-chan struct{} {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || s.syncing || !s.lastSync.IsZero() && s.env.Now().Sub(s.lastSync) < syncEvery {
		return nil
	}
	s.syncing = true
	done := make(chan struct{})
	s.wg.Go(func() {
		defer close(done)
		s.synchronise(s.ctx)
		s.endSync()
	})
	return done
}

func (s *Service) endSync() {
	s.gate.Lock()
	defer s.gate.Unlock()
	s.syncing = false
	s.lastSync = s.env.Now()
}

func (s *Service) isSyncing() bool {
	s.gate.Lock()
	defer s.gate.Unlock()
	return s.syncing
}

func (s *Service) synchronise(ctx context.Context) {
	known := s.knownHead()
	batch := s.takeWritten()
	changes, err := s.history.Sync(ctx, known)
	switch {
	case err != nil && !s.isBuilt():
		s.rebuild(ctx, "")
	case err != nil:
		s.restoreWritten(batch)
	case changes.Rescan || known == "":
		s.rebuild(ctx, changes.Head)
	default:
		s.apply(ctx, changes, batch)
	}
}

func (s *Service) takeWritten() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch := slices.Collect(maps.Keys(s.written))
	clear(s.written)
	return batch
}

func (s *Service) restoreWritten(batch []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range batch {
		s.written[p] = struct{}{}
	}
}

func (s *Service) knownHead() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.head
}

func (s *Service) isBuilt() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.built
}

func (s *Service) rebuild(ctx context.Context, head string) {
	s.mu.Lock()
	s.rebuilding = true
	s.mu.Unlock()
	files := map[string]entry{}
	notRecords := map[string]struct{}{}
	err := s.vault.Scan(ctx, "", func(f Found) error {
		if f.NotRecord {
			notRecords[f.Path] = struct{}{}
			return nil
		}
		files[f.Path] = entryOf(f)
		return nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rebuilding = false
	replay := s.replay
	s.replay = nil
	if err != nil && s.built {
		return
	}
	s.files, s.notRecords, s.built = files, notRecords, true
	s.head, s.scanProblem = head, ""
	if err != nil {
		s.head, s.scanProblem = "", ProblemScan
	}
	for _, e := range replay {
		s.files[e.path] = e
	}
	s.resolveLocked()
}

type change struct {
	path      string
	found     Found
	gone      bool
	notRecord bool
}

func (s *Service) apply(ctx context.Context, changes Changes, written []string) {
	paths := slices.Concat(changes.Paths, written)
	slices.Sort(paths)
	paths = slices.Compact(paths)
	reads := s.vault.ReadMany(ctx, paths)
	if ctx.Err() != nil {
		s.restoreWritten(written)
		return
	}
	list := make([]change, 0, len(paths))
	var retry []string
	for i, p := range paths {
		found, err := reads[i].Found, reads[i].Err
		notAnID := recordPathError(p)
		switch {
		case err == nil && found.NotRecord:
			list = append(list, change{path: p, notRecord: true})
		case err == nil:
			list = append(list, change{path: p, found: found})
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, ErrNotListed), notAnID != nil:
			list = append(list, change{path: p, gone: true})
		default:
			retry = append(retry, p)
			list = append(list, change{path: p, found: Found{ID: domain.RecordID(strings.TrimSuffix(p, ".md")), Path: p, Problem: ProblemUnreadable}})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range retry {
		s.written[p] = struct{}{}
	}
	for _, c := range list {
		delete(s.files, c.path)
		delete(s.notRecords, c.path)
		switch {
		case c.gone:
		case c.notRecord:
			s.notRecords[c.path] = struct{}{}
		default:
			s.files[c.path] = entryOf(c.found)
		}
	}
	s.head = changes.Head
	s.resolveLocked()
}

func (s *Service) put(f Found) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := entryOf(f)
	s.files[e.path] = e
	s.written[e.path] = struct{}{}
	if s.rebuilding {
		s.replay = append(s.replay, e)
	}
	s.resolveLocked()
}

// shortcut: every change resolves duplicates, backlinks and both sort orders again, which costs O(n log n) in the records; index incrementally when a write at 100,000 records is slower than a second
func (s *Service) resolveLocked() {
	idx := index{byID: make(map[domain.RecordID]entry, len(s.files)), backlinks: map[domain.RecordID][]domain.RecordID{}, notRecords: len(s.notRecords)}
	owner := map[domain.RecordID]string{}
	for _, p := range slices.Sorted(maps.Keys(s.files)) {
		e := s.files[p]
		if first, taken := owner[e.claimed]; taken {
			e = duplicateOf(e, first)
		} else {
			owner[e.claimed] = p
			idx.byID[e.claimed] = e
		}
		idx.items = append(idx.items, e)
		idx.counts.add(e.kind())
	}
	for _, e := range idx.items {
		for _, target := range e.links {
			linked, ok := idx.byID[targetOf(target)]
			if !ok || linked.claimed == e.claimed {
				continue
			}
			from := idx.backlinks[linked.claimed]
			if len(from) == 0 || from[len(from)-1] != e.claimed {
				idx.backlinks[linked.claimed] = append(from, e.claimed)
			}
		}
	}
	idx.newest = slices.Clone(idx.items)
	slices.SortStableFunc(idx.newest, newestFirst)
	s.index = idx
}

func recordPathError(p string) error {
	id, isMarkdown := strings.CutSuffix(p, ".md")
	if !isMarkdown {
		return ErrNotListed
	}
	_, err := domain.ParseRecordID(id)
	return err
}

func targetOf(link string) domain.RecordID {
	name, _, _ := strings.Cut(link, "#")
	name, _, _ = strings.Cut(name, "^")
	name = strings.TrimSuffix(strings.TrimSpace(name), ".md")
	return domain.RecordID(name)
}

func duplicateOf(e entry, first string) entry {
	return entry{path: e.path, pathID: e.pathID, claimed: e.claimed, problem: e.path + " repeats the id of " + first + ", which comes first and keeps it"}
}

func (c *Counts) add(t domain.RecordType) {
	switch t {
	case domain.RecordNote:
		c.Note++
	case domain.RecordDecision:
		c.Decision++
	case domain.RecordStandup:
		c.Standup++
	case domain.RecordResearch:
		c.Research++
	case domain.RecordKnowledge:
		c.Knowledge++
	}
}
