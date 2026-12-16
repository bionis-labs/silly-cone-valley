package e2e_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type hireNeedShape struct {
	Role       string   `json:"role"`
	Reason     string   `json:"reason"`
	Candidates []string `json:"candidates"`
	Tasks      []struct {
		Title string `json:"title"`
	} `json:"tasks"`
}

type boardHires struct {
	Hires []hireNeedShape `json:"hires"`
	Tasks []struct {
		Title   string `json:"title"`
		State   string `json:"state"`
		Waiting string `json:"waiting"`
	} `json:"tasks"`
}

func (a *api) hires() boardHires {
	a.t.Helper()
	var board boardHires
	a.get("/api/v1/snapshot/board", &board)
	return board
}

func (a *api) awaitHire(role string) boardHires {
	a.t.Helper()
	var board boardHires
	eventually.Until(a.t, func() bool {
		board = a.hires()
		return slices.ContainsFunc(board.Hires, func(h hireNeedShape) bool { return h.Role == role })
	}, time.Minute, 50*time.Millisecond, "the board asks for a %s", role)
	return board
}

type eventStream struct {
	names chan string
}

func (c *client) stream(after uint64) *eventStream {
	c.t.Helper()
	ctx, cancel := context.WithCancel(c.t.Context())
	c.t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/events?after=%d", c.base, after), nil)
	require.NoError(c.t, err)
	patient := *c.http
	patient.Timeout = 0
	resp, err := patient.Do(req)
	require.NoError(c.t, err)
	c.t.Cleanup(func() { resp.Body.Close() })
	out := &eventStream{names: make(chan string, 4096)}
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			if name, ok := strings.CutPrefix(scanner.Text(), "event: "); ok {
				out.names <- name
			}
		}
	}()
	return out
}

func (e *eventStream) await(t *testing.T, name string, within time.Duration) {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case got := <-e.names:
			if got == name {
				return
			}
		case <-deadline:
			t.Fatalf("the event stream never carried %s", name)
		}
	}
}

func TestHiringWalk_AGoalOnAHostOnlyTeamWaitsForABuilderThenForAReviewerAndFinishesOnceTheyAreHired(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOpts(t, true, func(c *config.Config) { c.Team = config.TeamHost }, nil, "SCV_FAKE_CLAUDE=floordemo")
	a := serveAPI(t, w)
	var roster struct {
		Personas []struct {
			ID string `json:"id"`
		} `json:"personas"`
	}
	a.get("/api/v1/snapshot/roster", &roster)
	require.Len(t, roster.Personas, 1, "a new data folder starts with the host alone")
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")

	var seq struct {
		AsOf uint64 `json:"as_of_seq"`
	}
	a.get("/api/v1/snapshot/roster", &seq)
	events := a.stream(seq.AsOf)
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "running")

	board := a.awaitHire("builder")
	need := board.Hires[0]
	require.Equal(t, "builder", need.Role)
	require.Equal(t, []string{"dinesh", "bighead", "carla", "gabe", "gwart"}, need.Candidates, "the cast, in the show's order")
	require.NotEmpty(t, need.Tasks)
	for _, tk := range board.Tasks {
		if tk.State == "ready" && tk.Title == "Build the alpha module" {
			require.Equal(t, "no builder on the floor yet", tk.Waiting)
		}
	}
	require.Equal(t, "running", a.goalPage(submitted.ID).Goal.State, "nothing failed and no attempt was spent")

	for _, id := range need.Candidates[:3] {
		a.ok("persona.hire", fmt.Sprintf(`{"persona_id":%q}`, id))
	}
	events.await(t, "task.review_waiting", 2*time.Minute)
	board = a.hires()
	require.Equal(t, "reviewer", board.Hires[len(board.Hires)-1].Role)
	require.Contains(t, board.Hires[len(board.Hires)-1].Candidates, "gilfoyle")
	require.True(t, strings.Contains(board.Hires[len(board.Hires)-1].Reason, "waiting for a reviewer"), board.Hires[len(board.Hires)-1].Reason)
	require.Equal(t, "running", a.goalPage(submitted.ID).Goal.State, "a review that waits for a reviewer is no failed gate")

	a.ok("persona.hire", `{"persona_id":"gilfoyle"}`)

	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, 5, ready.Goal.Merged)
	eventually.Until(t, func() bool { return len(a.hires().Hires) == 0 }, time.Minute, 50*time.Millisecond, "no hire is needed any more")
}

func TestHiringWalk_WorkOfPeopleSentHomeWhileTheEngineWasDownWaitsForThemInsteadOfRunningOffTheFloor(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	started := f.awaitLive(t, "x")
	builder := started.Persona
	require.NotEmpty(t, builder)
	require.NoError(t, f.b.Drain(t.Context()))
	require.NoError(t, f.b.Close())
	var away []domain.PersonaID
	for _, p := range domain.Cast() {
		if p.Role() != domain.RoleHost {
			away = append(away, p.ID())
		}
	}
	_, err := f.store.UpdatePersonas(t.Context(), away, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		var gone []domain.Persona
		var events []domain.Event
		for _, p := range rows {
			next, more := p.GoHome(time.Now())
			gone, events = append(gone, next), append(events, more...)
		}
		return gone, events, nil
	})
	require.NoError(t, err)
	topic, err := domain.ParseRoomTopic("Which helper do we share?")
	require.NoError(t, err)
	opening := domain.RoomOpening{ID: domain.RoomID(newUUID(t)), Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"gabe", "gwart"}, Moderator: "erlich", Topic: topic}
	waiting, events, err := domain.OpenRoom(opening, time.Now())
	require.NoError(t, err)
	_, _, err = f.store.OpenRoom(t.Context(), waiting, events...)
	require.NoError(t, err)
	opened := struct{ ID string }{ID: string(opening.ID)}

	f.open(t)

	eventually.Until(t, func() bool {
		view, err := f.b.Room.Get(t.Context(), opened.ID)
		return err == nil && view.State == "escalated"
	}, time.Minute, 50*time.Millisecond, "the war room of two people sent home goes to the owner")
	view, err := f.b.Room.Get(t.Context(), opened.ID)
	require.NoError(t, err)
	require.Contains(t, view.Ending, "was sent home")
	roster, err := f.b.Roster.List(t.Context())
	require.NoError(t, err)
	require.Len(t, roster.Personas, 1, "the host is the only one left")
	var reason string
	eventually.Until(t, func() bool {
		reason = f.b.Schedule.Reasons(t.Context())[f.tasks["x"]].Text
		return strings.HasSuffix(reason, "was sent home")
	}, time.Minute, 50*time.Millisecond, "the task says who it waits for, not that its run stopped")
	_, hires := f.b.Schedule.Waits(t.Context())
	require.Len(t, hires, 1)
	require.Equal(t, "builder", hires[0].Role.String())
	require.Equal(t, builder, hires[0].Candidates[0].String(), "the person the run belongs to comes first")

	_, err = f.b.Work.Resume(t.Context(), f.tasks["x"].String())
	require.ErrorContains(t, err, "is not on the floor. Hire them back first.")
	_, err = f.b.Run.Resume(t.Context(), started.Run)
	require.ErrorContains(t, err, "is not on the floor. Hire them back first.")

	_, err = f.b.Roster.Hire(t.Context(), roster2hire(builder))
	require.NoError(t, err)
	f.awaitLive(t, "x")
}

func roster2hire(id string) roster.HireInput { return roster.HireInput{PersonaID: id} }
