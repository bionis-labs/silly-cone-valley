package domain

import "slices"

type TaskAttempt struct {
	Persona PersonaID
	Number  int
	Events  []Event
}

func TaskAttempts(history []Event) []TaskAttempt {
	var attempts []TaskAttempt
	for _, e := range history {
		if started, ok := e.(TaskStarted); ok {
			attempts = append(attempts, TaskAttempt{Persona: started.PersonaID, Number: started.Attempt})
		}
		if len(attempts) > 0 {
			latest := &attempts[len(attempts)-1]
			latest.Events = append(latest.Events, e)
		}
	}
	return attempts
}

type AttemptCommit struct {
	Root   RootID
	Commit string
}

func (a TaskAttempt) Commits() []AttemptCommit {
	var commits []AttemptCommit
	for _, e := range a.Events {
		var commit string
		switch ev := e.(type) {
		case TaskSubmitted:
			commit = ev.Commit
		case TaskChangesRequested:
			commit = ev.Commit
		case TaskVerified:
			commit = ev.Commit
		}
		found := []AttemptCommit{{Commit: commit}}
		if roots := a.RootsOf(commit); roots != nil {
			found = found[:0]
			for _, r := range roots {
				if !r.InFolder() {
					found = append(found, AttemptCommit{Root: r.Root, Commit: r.Subject.Commit().String()})
				}
			}
		}
		for _, c := range found {
			if c.Commit != "" && !slices.Contains(commits, c) {
				commits = append(commits, c)
			}
		}
	}
	return commits
}

func (a TaskAttempt) RootsOf(commit string) []RootSubject {
	for _, e := range slices.Backward(a.Events) {
		if s, ok := e.(TaskSubmitted); ok && s.Commit == commit && (len(s.Delivery) > 1 || slices.ContainsFunc(s.Delivery, RootSubject.InFolder)) {
			return slices.DeleteFunc(slices.Clone(s.Delivery), func(r RootSubject) bool { return !r.Changed() })
		}
	}
	return nil
}

func SpentAttempts(started int, history []Event) int {
	for _, e := range history {
		if failed, ok := e.(TaskMergeFailed); ok && len(failed.Conflicts) > 0 {
			started--
		}
	}
	return started
}
