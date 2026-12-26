package thread

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const historyLimit = 1000

const (
	DefaultPageRuns = 50
	MaxPageRuns     = 200
)

type Reader interface {
	History(ctx context.Context, persona domain.PersonaID, cursor uint64, limit int) (run.HistoryView, error)
	Detail(ctx context.Context, runID string, after uint64, limit int) (run.RunDetail, error)
}

type GoalCard struct {
	Seq  uint64
	Goal goal.GoalView
}

type Goals interface {
	Cards(ctx context.Context) ([]GoalCard, error)
}

type TaskCard struct {
	Seq      uint64
	Task     string
	Title    string
	State    string
	Goal     string
	Attempts int
	Verdict  string
	Kind     string
}

type Tasks interface {
	Cards(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]TaskCard, error)
}

type RoomCard struct {
	Seq      uint64
	Room     string
	Topic    string
	Role     string
	State    string
	Decision string
	Task     string
	Goal     string
}

type Rooms interface {
	Cards(ctx context.Context, persona domain.PersonaID) ([]RoomCard, error)
}

type AskCard struct {
	Seq   uint64
	At    time.Time
	Run   string
	Ask   string
	Kind  string
	Title string
	State string
	To    string
	From  string
}

type Asks interface {
	Cards(ctx context.Context, persona domain.PersonaID) ([]AskCard, error)
}

type ShareCard struct {
	Seq   uint64
	Share domain.Share
}

type Shares interface {
	Cards(ctx context.Context, persona domain.PersonaID) ([]ShareCard, error)
}

type ScheduleNotes interface {
	NoteSchedule(ctx context.Context, note domain.ScheduleNote) error
	ScheduleNotes(ctx context.Context, persona domain.PersonaID) ([]domain.ScheduleCard, error)
}

type ScheduleCard struct {
	domain.ScheduleCard
	Current *schedules.Entry
}

type Schedules interface {
	Cards(ctx context.Context, persona domain.PersonaID) ([]ScheduleCard, error)
}

const (
	RoomParty     = "party"
	RoomModerator = "moderator"
)

const (
	ItemRoom     = "room"
	ItemAsk      = "ask"
	ItemShare    = "share"
	ItemSchedule = "schedule"
	ItemTask     = "task"
	ItemOwner    = "owner"
	ItemNotice   = "schedule_notice"
	ItemPersona  = "persona"
	ItemGoal     = "goal"
	ItemQueued   = "queued"
	ItemCompact  = "compaction"
)

type Item struct {
	Kind      string
	Seq       uint64
	At        time.Time
	Run       string
	MessageID string
	Text      string
	Goal      *goal.GoalView
	Task      *TaskCard
	Room      *RoomCard
	Ask       *AskCard
	Share     *ShareCard
	Schedule  *ScheduleCard
	Notice    *domain.ScheduleNotice
}

type Suggestion struct {
	ID      string
	Brief   string
	At      time.Time
	From    string
	Project string
}

type Cursor struct {
	Position uint64
	Below    uint64
}

func (c Cursor) IsZero() bool { return c == Cursor{} }

func (c Cursor) String() string {
	if c.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d-%d", c.Position, c.Below)
}

var ErrBadCursor = errors.New("thread: the cursor is not one this thread gave out")

func ParseCursor(s string) (Cursor, error) {
	if s == "" {
		return Cursor{}, nil
	}
	position, below, found := strings.Cut(s, "-")
	if !found {
		return Cursor{}, ErrBadCursor
	}
	p, perr := strconv.ParseUint(position, 10, 63)
	b, berr := strconv.ParseUint(below, 10, 63)
	if perr != nil || berr != nil || p == 0 {
		return Cursor{}, ErrBadCursor
	}
	return Cursor{Position: p, Below: b}, nil
}

type Page struct {
	Before Cursor
	Runs   int
}

type View struct {
	Persona       string
	Role          string
	Conversation  string
	Live          bool
	LiveRun       string
	Chat          bool
	TakesMessages bool
	TurnRunning   bool
	Background    []domain.BackgroundWork
	Context       int
	Window        int
	Items         []Item
	Suggestions   []Suggestion
	Next          Cursor
	Floor         uint64
}

func (s *Service) WithReader(reader Reader, goals Goals) *Service {
	s.reader, s.goals = reader, goals
	return s
}

func (s *Service) WithTasks(tasks Tasks) *Service {
	s.tasks = tasks
	return s
}

func (s *Service) WithRooms(rooms Rooms) *Service {
	s.rooms = rooms
	return s
}

func (s *Service) WithAsks(asks Asks) *Service {
	s.asks = asks
	return s
}

func (s *Service) WithShares(shares Shares) *Service {
	s.shares = shares
	return s
}

var taskRoles = append(domain.WorkingRoles(), domain.RoleReviewer)

func (s *Service) WithSchedules(schedules Schedules) *Service {
	s.schedules = schedules
	return s
}

func (s *Service) Thread(ctx context.Context, personaID string) (View, error) {
	return s.ThreadPage(ctx, personaID, Page{})
}

func (s *Service) ThreadPage(ctx context.Context, personaID string, page Page) (View, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return View{}, err
	}
	persona, err := s.personas.Get(ctx, id)
	if err != nil {
		return View{}, err
	}
	newest := page.Before.IsZero()
	view := View{Persona: id.String(), Role: persona.Role().String(), Conversation: persona.Conversation().String()}
	live, held, err := s.runs.LiveOf(ctx, id)
	if err != nil {
		return View{}, err
	}
	view.Live, view.LiveRun, view.Chat, view.TakesMessages, view.TurnRunning, view.Background = held, live.ID, live.Chat, live.TakesMessages, live.TurnRunning, live.Background
	var liveRun *run.RunView
	if held && live.ID != "" {
		liveRun = &live.RunView
	}
	window, err := s.messagesOf(ctx, id, page, newest, liveRun)
	if err != nil {
		return View{}, err
	}
	view.Items, view.Context, view.Next, view.Floor = window.items, window.context, window.next, window.floor
	view.Window = s.windowOf(persona.Role())
	cards, err := s.cardsOf(ctx, persona, window)
	if err != nil {
		return View{}, err
	}
	view.Items = append(view.Items, cards...)
	slices.SortStableFunc(view.Items, func(a, b Item) int { return int(a.Seq) - int(b.Seq) })
	if !newest {
		return view, nil
	}
	for _, m := range persona.Queued() {
		view.Items = append(view.Items, Item{Kind: ItemQueued, At: m.At, MessageID: m.ID.String(), Text: m.Text.String()})
	}
	for _, g := range persona.Suggestions() {
		view.Suggestions = append(view.Suggestions, Suggestion{ID: g.ID.String(), Brief: g.Brief.String(), At: g.At, From: g.From.String(), Project: string(g.Project)})
	}
	return view, nil
}

func (s *Service) cardsOf(ctx context.Context, persona domain.Persona, window messageWindow) ([]Item, error) {
	id := persona.ID()
	cards := func(seq uint64) bool { return seq >= window.floor && seq < window.ceiling }
	var items []Item
	if persona.Role() == domain.RoleHost && s.goals != nil {
		found, err := s.goals.Cards(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemGoal, Seq: c.Seq, Goal: &c.Goal})
			}
		}
	}
	if s.tasks != nil && slices.Contains(taskRoles, persona.Role()) {
		found, err := s.tasks.Cards(ctx, id, persona.Role())
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemTask, Seq: c.Seq, Task: &c})
			}
		}
	}
	if s.rooms != nil {
		found, err := s.rooms.Cards(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemRoom, Seq: c.Seq, Room: &c})
			}
		}
	}
	if s.asks != nil {
		found, err := s.asks.Cards(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemAsk, Seq: c.Seq, At: c.At, Run: c.Run, Ask: &c})
			}
		}
	}
	if s.shares != nil {
		found, err := s.shares.Cards(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemShare, Seq: c.Seq, At: c.Share.CreatedAt(), Run: c.Share.Origin().Run.String(), Share: &c})
			}
		}
	}
	if s.schedules != nil {
		found, err := s.schedules.Cards(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if cards(c.Seq) {
				items = append(items, Item{Kind: ItemSchedule, Seq: c.Seq, At: c.At, Run: c.Run.String(), Schedule: &c})
			}
		}
	}
	return items, nil
}

type messageWindow struct {
	items   []Item
	context int
	next    Cursor
	floor   uint64
	ceiling uint64
}

func (s *Service) messagesOf(ctx context.Context, persona domain.PersonaID, page Page, newest bool, live *run.RunView) (messageWindow, error) {
	window := messageWindow{ceiling: math.MaxInt64}
	if s.reader == nil {
		return window, nil
	}
	if !newest {
		window.ceiling = page.Before.Below
	}
	history, err := s.reader.History(ctx, persona, page.Before.Position, min(cmp.Or(page.Runs, DefaultPageRuns), MaxPageRuns))
	if err != nil {
		return messageWindow{}, err
	}
	var latest, latestSeq uint64
	lowest := window.ceiling
	for _, r := range history.Runs {
		derived, err := s.visibleOf(ctx, r)
		if err != nil {
			return messageWindow{}, err
		}
		window.items = append(window.items, derived.items...)
		if derived.first != 0 {
			lowest = min(lowest, derived.first)
		}
		for _, item := range derived.items {
			lowest = min(lowest, item.Seq)
		}
		if !r.Detached && derived.context > 0 && derived.contextSeq >= latestSeq {
			latest, latestSeq = derived.context, derived.contextSeq
		}
	}
	if newest && live != nil && !slices.ContainsFunc(history.Runs, func(r run.RunView) bool { return r.ID == live.ID }) {
		derived, err := s.visibleOf(ctx, *live)
		if err != nil {
			return messageWindow{}, err
		}
		window.items = append(window.items, derived.items...)
		if !live.Detached && derived.context > 0 && derived.contextSeq >= latestSeq {
			latest, latestSeq = derived.context, derived.contextSeq
		}
	}
	if newest && latest == 0 && history.Next != 0 {
		latest, err = s.contextBeyond(ctx, persona, history.Next)
		if err != nil {
			return messageWindow{}, err
		}
	}
	window.context = int(latest)
	if history.Next != 0 {
		window.floor = lowest
		window.next = Cursor{Position: history.Next, Below: lowest}
	}
	return window, nil
}

func (s *Service) contextBeyond(ctx context.Context, persona domain.PersonaID, from uint64) (uint64, error) {
	// shortcut: the meter looks through the 200 runs after the newest page and no further, so a chat older than that shows no turns until the next message starts a newer run, upgrade to a store read for a persona's newest chat run.
	older, err := s.reader.History(ctx, persona, from, MaxPageRuns)
	if err != nil {
		return 0, err
	}
	var latest, latestSeq uint64
	for _, r := range older.Runs {
		if r.Detached {
			continue
		}
		derived, err := s.visibleOf(ctx, r)
		if err != nil {
			return 0, err
		}
		if derived.context > 0 && derived.contextSeq >= latestSeq {
			latest, latestSeq = derived.context, derived.contextSeq
		}
		if latest > 0 {
			break
		}
	}
	return latest, nil
}

func (s *Service) visibleOf(ctx context.Context, r run.RunView) (runItems, error) {
	if HiddenWorkspace(r.Workspace) {
		first, err := s.firstSeqOf(ctx, r.ID)
		return runItems{first: first}, err
	}
	return s.derivedOf(ctx, r)
}

func (s *Service) firstSeqOf(ctx context.Context, runID string) (uint64, error) {
	s.derivedMu.Lock()
	known := s.firsts[runID]
	s.derivedMu.Unlock()
	if known != 0 {
		return known, nil
	}
	page, err := s.reader.Detail(ctx, runID, 0, 1)
	if err != nil || len(page.Events) == 0 {
		return 0, err
	}
	s.derivedMu.Lock()
	s.firsts[runID] = page.Events[0].Seq
	s.derivedMu.Unlock()
	return page.Events[0].Seq, nil
}

type runItems struct {
	first      uint64
	items      []Item
	context    uint64
	contextSeq uint64
	lastSeq    uint64
	endedAt    time.Time
	ended      bool
}

func (s *Service) derivedOf(ctx context.Context, r run.RunView) (runItems, error) {
	s.derivedMu.Lock()
	known := s.derived[r.ID]
	s.derivedMu.Unlock()
	if known.ended {
		return known, nil
	}
	next, err := s.extend(ctx, r.ID, known)
	if err != nil {
		return runItems{}, err
	}
	next.ended = r.State == string(domain.RunStateEnded) && s.env.Now().Sub(next.endedAt) > run.SettleAfter
	if next.lastSeq > known.lastSeq || next.ended {
		s.derivedMu.Lock()
		if current := s.derived[r.ID]; !current.ended && (current.lastSeq < next.lastSeq || next.ended) {
			s.derived[r.ID] = next
		}
		s.derivedMu.Unlock()
	}
	return next, nil
}

func (s *Service) extend(ctx context.Context, runID string, known runItems) (runItems, error) {
	next := known
	var fresh []Item
	for after := known.lastSeq; ; {
		page, err := s.reader.Detail(ctx, runID, after, historyLimit)
		if err != nil {
			return runItems{}, err
		}
		for _, e := range page.Events {
			if next.first == 0 {
				next.first = e.Seq
			}
			next.lastSeq = e.Seq
			switch ev := e.Event.(type) {
			case domain.RunMessage:
				if item, ok := messageItem(e.Seq, runID, ev); ok {
					fresh = append(fresh, item)
				}
			case domain.RunTurnCompleted:
				if ev.Context > 0 && e.Seq >= next.contextSeq {
					next.context, next.contextSeq = uint64(ev.Context), e.Seq
				}
			case domain.RunEnded:
				next.endedAt = ev.At
			case domain.RunCompacted:
				fresh = append(fresh, Item{Kind: ItemCompact, Seq: e.Seq, At: ev.At, Run: runID, Text: ev.Result})
			}
		}
		if !page.More || len(page.Events) == 0 {
			break
		}
		after = page.Events[len(page.Events)-1].Seq
	}
	if len(fresh) > 0 {
		next.items = slices.Concat(known.items, fresh)
	}
	return next, nil
}

func messageItem(seq uint64, runID string, m domain.RunMessage) (Item, bool) {
	kind := ItemPersona
	if m.Role == domain.RoleOwner {
		if EngineWrote(m.Text) {
			return Item{}, false
		}
		if notice, ok := domain.ScheduleNoticeOf(m.Text); ok {
			return Item{Kind: ItemNotice, Seq: seq, At: m.At, Run: runID, Text: notice.Text, Notice: &notice}, true
		}
		kind = ItemOwner
	}
	return Item{Kind: kind, Seq: seq, At: m.At, Run: runID, Text: m.Text}, true
}

func HiddenWorkspace(workspace string) bool {
	folder := filepath.Base(workspace)
	return strings.HasPrefix(folder, standup.LedeScratch) || strings.HasPrefix(folder, room.FolderPrefix)
}

func EngineWrote(text string) bool {
	for _, marker := range []string{goal.PromptMarker, review.PromptMarker, work.PromptMarker, work.ResearchPromptMarker, handoff.PromptMarker} {
		if strings.HasPrefix(text, marker) {
			return true
		}
	}
	return false
}
