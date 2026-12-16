package run

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const historyPage = 1000

type MetricsView struct {
	AsOf                  uint64
	Opened                int
	Decided               int
	ActiveSeconds         float64
	CardsPerAgentHour     *float64
	MedianDecisionSeconds *float64
}

type inboxProjection struct {
	mu           sync.Mutex
	after        uint64
	runs         map[domain.RunID]*measuredRun
	opened       int
	closedActive time.Duration
	active       map[domain.RunID]time.Time
	decisions    []time.Duration
	unsorted     bool
}

type measuredRun struct {
	tally     *domain.InboxTally
	after     uint64
	opened    int
	closed    time.Duration
	decisions int
}

// shortcut: one tally stays in memory for every run read since the process started (a few hundred bytes each), upgrade to dropping a run's tally once it has ended and nothing is open if that memory ever matters.
func (p *inboxProjection) track(id domain.RunID) *measuredRun {
	if p.runs == nil {
		p.runs, p.active = map[domain.RunID]*measuredRun{}, map[domain.RunID]time.Time{}
	}
	if p.runs[id] == nil {
		p.runs[id] = &measuredRun{tally: domain.NewInboxTally()}
	}
	return p.runs[id]
}

func (p *inboxProjection) settle(id domain.RunID, m *measuredRun) {
	p.opened += m.tally.Opened() - m.opened
	m.opened = m.tally.Opened()
	p.closedActive += m.tally.ActiveTime() - m.closed
	m.closed = m.tally.ActiveTime()
	if fresh := m.tally.Decisions()[m.decisions:]; len(fresh) > 0 {
		p.decisions = append(p.decisions, fresh...)
		p.unsorted = true
	}
	m.decisions = len(m.tally.Decisions())
	if since, active := m.tally.ActiveSince(); active {
		p.active[id] = since
	} else {
		delete(p.active, id)
	}
}

func (s *Service) Metrics(ctx context.Context) (MetricsView, error) {
	p := &s.inbox
	p.mu.Lock()
	defer p.mu.Unlock()
	touched, err := s.repo.RunsTouchedAfter(ctx, p.after)
	if err != nil {
		return MetricsView{}, err
	}
	for _, id := range touched.Runs {
		m := p.track(id)
		if err := s.readInto(ctx, id, m); err != nil {
			return MetricsView{}, err
		}
		p.settle(id, m)
	}
	if p.unsorted {
		slices.Sort(p.decisions)
		p.unsorted = false
	}
	p.after = touched.AsOf
	now := s.env.Now()
	activeTime := p.closedActive
	for _, since := range p.active {
		activeTime += now.Sub(since)
	}
	measured := domain.InboxMetrics{Opened: p.opened, Decided: len(p.decisions), ActiveTime: activeTime, MedianDecision: domain.MedianDuration(p.decisions)}
	view := MetricsView{AsOf: touched.AsOf, Opened: measured.Opened, Decided: measured.Decided, ActiveSeconds: measured.ActiveTime.Seconds()}
	if perHour, ok := measured.CardsPerAgentHour(); ok {
		view.CardsPerAgentHour = &perHour
	}
	if measured.HasDecisions() {
		median := measured.MedianDecision.Seconds()
		view.MedianDecisionSeconds = &median
	}
	return view, nil
}

func (s *Service) readInto(ctx context.Context, id domain.RunID, m *measuredRun) error {
	for {
		page, err := s.repo.RunHistory(ctx, id, m.after, historyPage)
		if err != nil {
			return err
		}
		for _, entry := range page {
			m.tally.Take(entry.Event)
			m.after = entry.Seq
		}
		if len(page) < historyPage {
			return nil
		}
	}
}

func (s *Service) wholeHistory(ctx context.Context, id domain.RunID) ([]domain.Event, error) {
	var events []domain.Event
	for after := uint64(0); ; {
		page, err := s.repo.RunHistory(ctx, id, after, historyPage)
		if err != nil {
			return nil, err
		}
		for _, entry := range page {
			events = append(events, entry.Event)
			after = entry.Seq
		}
		if len(page) < historyPage {
			return events, nil
		}
	}
}
