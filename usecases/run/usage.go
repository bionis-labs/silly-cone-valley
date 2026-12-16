package run

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	chipUtilization = 0.8
	usagePoll       = 3 * time.Minute
)

type UsageSource interface {
	UsageWindows(ctx context.Context) ([]Status, error)
}

type WindowView struct {
	Kind          string
	Status        string
	Utilization   float64
	NoUtilization bool
	ResetsAt      time.Time
	SeenAt        time.Time
}

type PersonaUsage struct {
	PersonaID  string
	Runs       int
	Turns      int
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
	Context    int
}

type UsageView struct {
	AsOf     uint64
	Lane     LaneView
	Windows  []WindowView
	Chip     bool
	Limits   int
	Personas []PersonaUsage
}

func (s *Service) recordWindow(st Status) {
	if st.Window == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.env.Now()
	w := WindowView{Kind: st.Window, Status: string(st.Kind), Utilization: st.Utilization, NoUtilization: st.NoUtilization, ResetsAt: st.ResetsAt, SeenAt: now}
	if prev, ok := s.windows[st.Window]; ok && st.NoUtilization && !prev.NoUtilization && (prev.ResetsAt.IsZero() || prev.ResetsAt.After(now)) {
		w.Utilization, w.NoUtilization, w.ResetsAt = prev.Utilization, false, prev.ResetsAt
	}
	s.windows[st.Window] = w
}

func (s *Service) WithUsageSource(source UsageSource) *Service {
	go s.pollUsage(source)
	return s
}

func (s *Service) pollUsage(source UsageSource) {
	for {
		windows, err := source.UsageWindows(s.compacting)
		if err != nil {
			s.settings.Logger.Warn("run: the usage windows could not be read", "error", err)
		}
		for _, w := range windows {
			s.recordWindow(w)
		}
		select {
		case <-s.env.After(usagePoll):
		case <-s.laneStop:
			return
		}
	}
}

func (s *Service) diagnose(st Status) {
	if s.diagnostics == nil || st.Raw == "" {
		return
	}
	if err := s.diagnostics.Record(string(st.Kind), st.Detail, st.Raw); err != nil {
		s.settings.Logger.Warn("run: a limit event could not be written to the diagnostics log", "error", err)
	}
}

func (s *Service) Chip() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.env.Now()
	if s.lane.view(now).Reason == LaneUsage {
		return true
	}
	for _, w := range s.windows {
		if !w.NoUtilization && w.Utilization >= chipUtilization && (w.ResetsAt.IsZero() || w.ResetsAt.After(now)) {
			return true
		}
	}
	return false
}

func (s *Service) limitCleared() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lane.streak = 0
	for kind, w := range s.windows {
		if w.Status == string(StatusUsageLimit) {
			delete(s.windows, kind)
		}
	}
}

type usageTally struct {
	Runs, Turns, Input, Output, CacheRead, CacheWrite, Context int
}

func (s *Service) tallies(ctx context.Context, since time.Time, keyOf func(domain.Run) (string, bool)) (map[string]*usageTally, uint64, error) {
	snap, err := s.repo.Runs(ctx)
	if err != nil {
		return nil, 0, err
	}
	totals := map[string]*usageTally{}
	for _, r := range snap.Runs {
		key, counted := keyOf(r)
		if !counted {
			continue
		}
		history, err := s.wholeHistory(ctx, r.ID())
		if err != nil {
			return nil, 0, err
		}
		var turns []domain.RunTurnCompleted
		for _, e := range history {
			if done, ok := e.(domain.RunTurnCompleted); ok && !done.At.Before(since) {
				turns = append(turns, done)
			}
		}
		if !since.IsZero() && len(turns) == 0 {
			continue
		}
		total := totals[key]
		if total == nil {
			total = &usageTally{}
			totals[key] = total
		}
		total.Runs++
		for _, done := range turns {
			total.Turns++
			total.Input += done.Usage.Input
			total.Output += done.Usage.Output
			total.CacheRead += done.Usage.CacheRead
			total.CacheWrite += done.Usage.CacheWrite
			if done.Context > 0 {
				total.Context = done.Context
			}
		}
	}
	return totals, snap.AsOf, nil
}

func (s *Service) Usage(ctx context.Context, since time.Time) (UsageView, error) {
	totals, asOf, err := s.tallies(ctx, since, func(r domain.Run) (string, bool) { return r.PersonaID().String(), true })
	if err != nil {
		return UsageView{}, err
	}
	view := UsageView{AsOf: asOf, Lane: s.Lane(), Chip: s.Chip()}
	s.mu.Lock()
	for _, w := range s.windows {
		view.Windows = append(view.Windows, w)
	}
	view.Limits = s.limits
	s.mu.Unlock()
	slices.SortFunc(view.Windows, func(a, b WindowView) int { return cmp.Compare(a.Kind, b.Kind) })
	for persona, t := range totals {
		view.Personas = append(view.Personas, PersonaUsage{
			PersonaID: persona, Runs: t.Runs, Turns: t.Turns, Input: t.Input, Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite, Context: t.Context,
		})
	}
	slices.SortFunc(view.Personas, func(a, b PersonaUsage) int { return cmp.Compare(a.PersonaID, b.PersonaID) })
	return view, nil
}

type FolderUsage struct {
	Folder     string
	Runs       int
	Turns      int
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
}

func (s *Service) UsageByFolder(ctx context.Context, since time.Time, prefix string) ([]FolderUsage, error) {
	totals, _, err := s.tallies(ctx, since, func(r domain.Run) (string, bool) {
		folder := filepath.Base(r.Workspace().String())
		return folder, strings.HasPrefix(folder, prefix)
	})
	if err != nil {
		return nil, err
	}
	var out []FolderUsage
	for folder, t := range totals {
		out = append(out, FolderUsage{Folder: folder, Runs: t.Runs, Turns: t.Turns, Input: t.Input, Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite})
	}
	slices.SortFunc(out, func(a, b FolderUsage) int { return cmp.Compare(a.Folder, b.Folder) })
	return out, nil
}
