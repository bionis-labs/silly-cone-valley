package wrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	ReadBudget    = 20 * time.Second
	readPage      = 1000
	logSlack      = time.Hour
	listedRecords = 500
	maxTied       = 3
)

var ErrFuture = fmt.Errorf("%w: that week has not started", domain.ErrInvalid)

type Events interface {
	After(ctx context.Context, seq uint64, limit int) ([]feed.Entry, error)
}

type Goals interface {
	List(ctx context.Context) (goal.GoalList, error)
}

type Receipts interface {
	Receipts(ctx context.Context, id string) ([]task.ReceiptView, error)
}

type Records interface {
	List(ctx context.Context, in records.ListInput) (records.Listing, error)
}

type Board interface {
	Snapshot(ctx context.Context) (domain.Board, error)
}

type Clock func() time.Time

type Shipment struct {
	Goal      domain.GoalID
	Title     string
	Tasks     int
	At        time.Time
	Published bool
}

type Leaders struct {
	Count   int
	Persona []domain.PersonaID
}

type Decision struct {
	ID    string
	Title string
	At    time.Time
}

type Longest struct {
	Streak   int
	Players  []domain.PersonaID
	At       time.Time
	ThisWeek bool
}

type Wrap struct {
	Week      domain.Week
	Current   bool
	Partial   bool
	Days      [7]domain.WeekDayCount
	Verified  int
	Shipments []Shipment
	Biggest   int
	Busiest   Leaders
	Reviewers Leaders
	Rooms     []domain.WeekRoom
	Longest   *Longest
	Decisions []Decision
}

type Sources struct {
	Events   Events
	Goals    Goals
	Receipts Receipts
	Records  Records
	Board    Board
}

type Service struct {
	src Sources
	now Clock
}

func New(src Sources, now Clock) *Service {
	return &Service{src: src, now: now}
}

func (s *Service) Week(text string) (domain.Week, error) {
	now := s.now()
	if text == "" {
		return domain.WeekOf(now, now.Location()).Plus(-1), nil
	}
	return domain.ParseWeek(text, now.Location())
}

func (s *Service) Of(ctx context.Context, week domain.Week) (Wrap, error) {
	now := s.now()
	if !week.Started(now) {
		return Wrap{}, ErrFuture
	}
	ctx, cancel := context.WithTimeout(ctx, ReadBudget)
	defer cancel()
	facts, partial, err := s.read(ctx, week)
	if err != nil {
		return Wrap{}, err
	}
	out := Wrap{Week: week, Current: !week.Over(now), Partial: partial, Days: facts.Days, Verified: len(facts.Verified), Rooms: facts.Rooms}
	if out.Shipments, out.Biggest, err = s.shipments(ctx, facts.Shipments); err != nil {
		return Wrap{}, err
	}
	out.Busiest = leadersOf(facts.Starts)
	if out.Reviewers, err = s.reviewers(ctx, facts.Reviews); err != nil {
		return Wrap{}, err
	}
	if out.Longest, err = s.longest(ctx, week); err != nil {
		return Wrap{}, err
	}
	if out.Decisions, err = s.decisions(ctx, week); err != nil {
		return Wrap{}, err
	}
	return out, nil
}

func (s *Service) read(ctx context.Context, week domain.Week) (domain.WeekFacts, bool, error) {
	tally := domain.NewWeekTally(week)
	from, err := s.firstSeqFrom(ctx, week.Start().Add(-logSlack))
	if err != nil {
		return domain.WeekFacts{}, false, err
	}
	stop := week.End().Add(logSlack)
	for after := from - 1; ; {
		page, err := s.src.Events.After(ctx, after, readPage)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return tally.Facts(), true, nil
		}
		if err != nil {
			return domain.WeekFacts{}, false, err
		}
		for _, e := range page {
			if e.Event.OccurredAt().After(stop) {
				return tally.Facts(), false, nil
			}
			tally.Add(e.Event)
			after = e.Seq
		}
		if len(page) < readPage {
			return tally.Facts(), false, nil
		}
	}
}

// shortcut: the log is read as time ordered within an hour of slack, upgrade to an index on events.at if the clock is ever set back further.
func (s *Service) firstSeqFrom(ctx context.Context, cutoff time.Time) (uint64, error) {
	exists := func(seq uint64) (feed.Entry, bool, error) {
		page, err := s.src.Events.After(ctx, seq-1, 1)
		if err != nil || len(page) == 0 {
			return feed.Entry{}, false, err
		}
		return page[0], true, nil
	}
	end := uint64(1)
	for {
		_, found, err := exists(end)
		if err != nil {
			return 0, err
		}
		if !found {
			break
		}
		end *= 2
	}
	low := uint64(1)
	for low < end {
		mid := low + (end-low)/2
		entry, found, err := exists(mid)
		if err != nil {
			return 0, err
		}
		if !found || !entry.Event.OccurredAt().Before(cutoff) {
			end = mid
		} else {
			low = mid + 1
		}
	}
	return low, nil
}

func (s *Service) shipments(ctx context.Context, shipped []domain.WeekShipment) ([]Shipment, int, error) {
	out := make([]Shipment, 0, len(shipped))
	if len(shipped) == 0 {
		return out, -1, nil
	}
	listed, err := s.src.Goals.List(ctx)
	if err != nil {
		return nil, 0, err
	}
	biggest := -1
	for _, sh := range shipped {
		item := Shipment{Goal: sh.Goal, At: sh.At, Published: sh.Published}
		if i := slices.IndexFunc(listed.Goals, func(g goal.GoalView) bool { return g.ID == sh.Goal.String() }); i >= 0 {
			item.Title, item.Tasks = domain.FirstLine(listed.Goals[i].Brief), listed.Goals[i].Total-listed.Goals[i].Cancelled
		}
		out = append(out, item)
		if item.Tasks > 0 && (biggest < 0 || item.Tasks > out[biggest].Tasks) {
			biggest = len(out) - 1
		}
	}
	return out, biggest, nil
}

func (s *Service) reviewers(ctx context.Context, reviews []domain.WeekReview) (Leaders, error) {
	byTask := map[domain.TaskID][]string{}
	for _, r := range reviews {
		byTask[r.Task] = append(byTask[r.Task], r.Receipt)
	}
	counts := map[domain.PersonaID]int{}
	for id, wanted := range byTask {
		views, err := s.src.Receipts.Receipts(ctx, id.String())
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return Leaders{}, err
		}
		for _, v := range views {
			if v.Review != nil && v.Review.Reviewer != "" && slices.Contains(wanted, v.ID) {
				counts[domain.PersonaID(v.Review.Reviewer)]++
			}
		}
	}
	ranked := make([]domain.PersonaCount, 0, len(counts))
	for p, n := range counts {
		ranked = append(ranked, domain.PersonaCount{Persona: p, Count: n})
	}
	return leadersOf(domain.RankPersonas(ranked)), nil
}

func leadersOf(ranked []domain.PersonaCount) Leaders {
	if len(ranked) == 0 {
		return Leaders{}
	}
	out := Leaders{Count: ranked[0].Count}
	for _, r := range ranked {
		if r.Count != out.Count || len(out.Persona) == maxTied {
			break
		}
		out.Persona = append(out.Persona, r.Persona)
	}
	return out
}

func (s *Service) longest(ctx context.Context, week domain.Week) (*Longest, error) {
	board, err := s.src.Board.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	best, played := board.Longest()
	if !played {
		return nil, nil
	}
	return &Longest{Streak: best.Streak, Players: best.Players, At: best.At, ThisWeek: week.Contains(best.At)}, nil
}

func (s *Service) decisions(ctx context.Context, week domain.Week) ([]Decision, error) {
	listing, err := s.src.Records.List(ctx, records.ListInput{Type: string(domain.RecordDecision), Limit: listedRecords})
	if err != nil {
		return nil, err
	}
	out := []Decision{}
	for _, e := range listing.Records {
		if e.Readable && week.Contains(e.Created) {
			out = append(out, Decision{ID: e.ID, Title: e.Title, At: e.Created})
		}
	}
	slices.SortFunc(out, func(a, z Decision) int { return a.At.Compare(z.At) })
	return out, nil
}
