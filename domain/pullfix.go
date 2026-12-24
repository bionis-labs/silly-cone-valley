package domain

import (
	"cmp"
	"slices"
)

const (
	MaxFixTries    = 2
	maxFixRecords  = 80
	RedHostOff     = "host_off"
	RedTriesSpent  = "tries_spent"
	RedNotFinished = "not_finished"
)

type PullFix struct {
	Told  string
	Tries int
	Spent bool
}

type PullFixes map[string]PullFix

type RedPull struct {
	Ref     PullRef
	Address string
	Title   string
	Tries   int
	Reason  string
}

func (s PullSight) own() bool { return s.AuthoredByWatcher && !s.Fork && s.State == PullOpen }

func (s PullSight) OwnFailing() bool { return s.own() && s.Checks == ChecksFailing }

func (s PullSight) OwnRed() bool {
	return s.OwnFailing() || s.own() && s.Checks == ChecksUnfinished
}

func (f PullFixes) Settle(s PullSight) {
	if s.Checks == ChecksPassing || s.State != PullOpen {
		delete(f, PullKey(s.Address))
	}
}

func (f PullFixes) News(s PullSight) (PullEventKind, bool) {
	if !s.AuthoredByWatcher || s.State != PullOpen || s.Checks != ChecksFailing {
		return "", false
	}
	fix := f[PullKey(s.Address)]
	switch {
	case fix.Tries >= MaxFixTries:
		return EventFixesSpent, !fix.Spent
	case fix.Told == s.Head && s.Head != "":
		return "", false
	}
	return EventChecksFailed, true
}

func (f PullFixes) Told(e PullEvent) {
	if e.Kind != EventChecksFailed && e.Kind != EventFixesSpent {
		return
	}
	key := PullKey(e.Pull.Address)
	fix := f[key]
	fix.Told = e.Pull.Head
	fix.Spent = fix.Spent || e.Kind == EventFixesSpent
	f[key] = fix
}

func (f PullFixes) Spent(address string) bool { return f[PullKey(address)].Tries >= MaxFixTries }

func (f PullFixes) Tried(address string) {
	key := PullKey(address)
	fix := f[key]
	fix.Tries++
	f[key] = fix
}

func (f PullFixes) Restart(address string) {
	key := PullKey(address)
	fix := f[key]
	fix.Tries, fix.Spent = 0, false
	f[key] = fix
}

func (f PullFixes) Clear(address string) { delete(f, PullKey(address)) }

func (f PullFixes) Trim(seen map[string]bool) {
	for address := range f {
		if len(f) <= maxFixRecords {
			return
		}
		if !seen[address] {
			delete(f, address)
		}
	}
}

type PullsInWork map[string]bool

func InWork(addresses ...[]string) PullsInWork {
	work := PullsInWork{}
	for _, list := range addresses {
		for _, address := range list {
			work[PullKey(address)] = true
		}
	}
	return work
}

func (w PullsInWork) Has(address string) bool { return w[PullKey(address)] }

func RedPulls(sights []PullSight, fixes PullFixes, hostActs bool, working PullsInWork) []RedPull {
	red := []RedPull{}
	for _, s := range sights {
		if !s.OwnRed() || working.Has(s.Address) {
			continue
		}
		reason := ""
		switch {
		case fixes.Spent(s.Address):
			reason = RedTriesSpent
		case s.Checks == ChecksUnfinished:
			reason = RedNotFinished
		case !hostActs:
			reason = RedHostOff
		default:
			continue
		}
		red = append(red, RedPull{Ref: s.Ref, Address: s.Address, Title: s.Title, Tries: fixes[PullKey(s.Address)].Tries, Reason: reason})
	}
	slices.SortFunc(red, func(a, b RedPull) int { return cmp.Compare(a.Address, b.Address) })
	return red
}
