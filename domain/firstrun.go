package domain

import "time"

type FirstRunState string

const (
	FirstRunOpen     FirstRunState = "open"
	FirstRunFinished FirstRunState = "finished"
	FirstRunSkipped  FirstRunState = "skipped"
)

func ParseFirstRunEnd(s string) (FirstRunState, error) {
	switch state := FirstRunState(s); state {
	case FirstRunFinished, FirstRunSkipped:
		return state, nil
	}
	return "", invalid("how", "is not finished or skipped")
}

type FirstRun struct{ state FirstRunState }

func RestoreFirstRun(s string) (FirstRun, error) {
	switch state := FirstRunState(s); state {
	case "", FirstRunOpen:
		return FirstRun{}, nil
	case FirstRunFinished, FirstRunSkipped:
		return FirstRun{state: state}, nil
	}
	return FirstRun{}, invalid("first_run", "has a state that is not open, finished or skipped")
}

func (f FirstRun) State() FirstRunState {
	if f.state == "" {
		return FirstRunOpen
	}
	return f.state
}

func (f FirstRun) Closed() bool { return f.state != "" }

func (f FirstRun) Close(end FirstRunState, at time.Time) (FirstRun, []Event) {
	if f.Closed() {
		return f, nil
	}
	return FirstRun{state: end}, []Event{FirstRunClosed{State: end, At: at}}
}

type FirstRunClosed struct {
	State FirstRunState
	At    time.Time
}

func (FirstRunClosed) EventName() string { return "firstrun.closed" }

func (e FirstRunClosed) OccurredAt() time.Time { return e.At }
