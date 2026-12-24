package domain

import (
	"cmp"
	"slices"
)

const (
	MaxFixTries   = 2
	maxFixRecords = 80
	RedHostOff    = "host_off"
	RedTriesSpent = "tries_spent"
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

func (s PullSight) OwnRed() bool {
	return s.AuthoredByWatcher && !s.Fork && s.State == PullOpen && s.Checks == ChecksFailing
}

func (f PullFixes) Settle(s PullSight) {
	if s.Checks == ChecksPassing || s.State != PullOpen {
		delete(f, s.Address)
	}
}

func (f PullFixes) News(s PullSight) (PullEventKind, bool) {
	if !s.AuthoredByWatcher || s.State != PullOpen || s.Checks != ChecksFailing {
		return "", false
	}
	fix := f[s.Address]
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
	fix := f[e.Pull.Address]
	fix.Told = e.Pull.Head
	fix.Spent = fix.Spent || e.Kind == EventFixesSpent
	f[e.Pull.Address] = fix
}

func (f PullFixes) Spent(address string) bool { return f[address].Tries >= MaxFixTries }

func (f PullFixes) Tried(address string) {
	fix := f[address]
	fix.Tries++
	f[address] = fix
}

func (f PullFixes) Restart(address string) {
	fix := f[address]
	fix.Tries, fix.Spent = 0, false
	f[address] = fix
}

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

func RedPulls(sights []PullSight, fixes PullFixes, hostActs bool, working []string) []RedPull {
	red := []RedPull{}
	for _, s := range sights {
		if !s.OwnRed() || slices.Contains(working, s.Address) {
			continue
		}
		reason := ""
		switch {
		case fixes.Spent(s.Address):
			reason = RedTriesSpent
		case !hostActs:
			reason = RedHostOff
		default:
			continue
		}
		red = append(red, RedPull{Ref: s.Ref, Address: s.Address, Title: s.Title, Tries: fixes[s.Address].Tries, Reason: reason})
	}
	slices.SortFunc(red, func(a, b RedPull) int { return cmp.Compare(a.Address, b.Address) })
	return red
}
