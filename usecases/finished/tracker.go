package finished

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	freshFor     = 12 * time.Hour
	maxTitleRune = 72
	untitled     = "A goal"
	briefLine    = "Your morning brief is ready."
	briefHref    = "#/brief"
)

type entry struct {
	fact  domain.NeedDoneFact
	brief bool
	at    time.Time
}

type Tracker struct {
	now     func() time.Time
	mu      sync.Mutex
	entries []entry
}

func New(now func() time.Time) *Tracker { return &Tracker{now: now} }

func (t *Tracker) Record(key, line, href string) { t.record(false, key, line, href) }

func (t *Tracker) Briefed(day time.Time) {
	t.record(true, "brief:"+day.Format(time.DateOnly), briefLine, briefHref)
}

func (t *Tracker) record(brief bool, key, line, href string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	t.dropStale(now)
	if slices.ContainsFunc(t.entries, func(e entry) bool { return e.fact.Key == key }) {
		return
	}
	t.entries = append(t.entries, entry{fact: domain.NeedDoneFact{Key: key, Line: line, Href: href}, brief: brief, at: now})
}

func (t *Tracker) Fresh() []domain.NeedDoneFact { return t.fresh(false) }

func (t *Tracker) FreshBriefs() []domain.NeedDoneFact { return t.fresh(true) }

func (t *Tracker) fresh(brief bool) []domain.NeedDoneFact {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.dropStale(t.now())
	facts := make([]domain.NeedDoneFact, 0, len(t.entries))
	for _, e := range t.entries {
		if e.brief == brief {
			facts = append(facts, e.fact)
		}
	}
	return facts
}

func (t *Tracker) dropStale(now time.Time) {
	t.entries = slices.DeleteFunc(t.entries, func(e entry) bool { return now.Sub(e.at) >= freshFor })
}

func (t *Tracker) Pushed(g domain.Goal) {
	t.recordGoal(g, "", " was pushed.")
}

func (t *Tracker) Published(g domain.Goal) {
	t.recordGoal(g, "", " was published.")
}

func (t *Tracker) PushFailed(g domain.Goal) {
	t.recordGoal(g, ":push-failed", " could not be pushed.")
}

func (t *Tracker) recordGoal(g domain.Goal, keyTail, sentenceTail string) {
	t.Record("done:"+g.ID().String()+keyTail, titleOf(g)+sentenceTail, domain.GoalHref(g.ID()))
}

func titleOf(g domain.Goal) string {
	first, _, _ := strings.Cut(strings.TrimSpace(g.Brief().String()), "\n")
	title := domain.ClipAtWord(domain.PlainDetail(first), maxTitleRune)
	if title == "" {
		return untitled
	}
	return title
}
