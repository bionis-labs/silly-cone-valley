package e2e_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const emptyStateAsk = "Does the empty state say what to do next?"

type consultShape struct {
	Role string `json:"role"`
	Ask  string `json:"ask"`
}

type consultedTaskPage struct {
	Task struct {
		State   string `json:"state"`
		Waiting string `json:"waiting"`
		Review  struct {
			Level    string         `json:"level"`
			Consults []consultShape `json:"consults"`
		} `json:"review"`
	} `json:"task"`
	Receipts []struct {
		Gate    string `json:"gate"`
		Verdict string `json:"verdict"`
	} `json:"receipts"`
}

func (p consultedTaskPage) verdicts() []string {
	var out []string
	for _, r := range p.Receipts {
		if r.Gate == "review" || r.Gate == "consult-ux" {
			out = append(out, r.Gate+" "+r.Verdict)
		}
	}
	return out
}

func TestConsultsWalk_AUXConsultWaitsForAHireThenSendsTheWorkBackOnceAndApprovesTheFix(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=consults")
	a := serveAPI(t, w)
	a.ok("persona.dismiss", `{"persona_id":"monica"}`)
	a.ok("persona.dismiss", `{"persona_id":"becky"}`)

	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	var plan struct {
		Goal struct {
			Plan struct {
				Items []struct {
					Key    string `json:"key"`
					Review struct {
						Consults []consultShape `json:"consults"`
					} `json:"review"`
				} `json:"items"`
			} `json:"plan"`
		} `json:"goal"`
	}
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &plan)
	require.Equal(t, []consultShape{{Role: "ux", Ask: emptyStateAsk}}, plan.Goal.Plan.Items[0].Review.Consults, "the plan card carries the consult")

	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	taskID := a.goalPage(submitted.ID).Goal.Tasks[0].TaskID
	page := func() consultedTaskPage {
		var p consultedTaskPage
		a.get("/api/v1/snapshot/task/"+taskID+"?limit=1000", &p)
		return p
	}

	board := a.awaitHire("ux")
	need := board.Hires[slices.IndexFunc(board.Hires, func(h hireNeedShape) bool { return h.Role == "ux" })]
	require.Contains(t, need.Candidates, "monica")
	require.Contains(t, need.Reason, "waiting for a UX designer")
	waiting := page()
	require.Equal(t, "verifying", waiting.Task.State)
	require.Equal(t, "no ux on the floor yet", waiting.Task.Waiting)
	require.Equal(t, []string{"review pass"}, waiting.verdicts(), "the review ran and the consult waits with no failed gate")
	require.Equal(t, []consultShape{{Role: "ux", Ask: emptyStateAsk}}, waiting.Task.Review.Consults)

	a.ok("persona.hire", `{"persona_id":"monica"}`)

	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, 1, ready.Goal.Merged)
	done := page()
	require.Equal(t, []string{"review pass", "consult-ux fail", "review pass", "consult-ux pass"}, done.verdicts())
	eventually.Until(t, func() bool { return len(a.hires().Hires) == 0 }, time.Minute, 50*time.Millisecond, "no hire is needed any more")

	desk, err := everyRun(t, w.b.Run)
	require.NoError(t, err)
	consults := 0
	for _, r := range desk.Runs {
		texts, _ := w.runTexts(t, r.ID)
		if hasText(texts, "You are consulted as a UX designer") {
			consults++
			require.Equal(t, "monica", string(r.PersonaID))
			require.True(t, hasText(texts, "which is the only category below: "+emptyStateAsk))
		}
	}
	require.Equal(t, 2, consults, "the consult read the first hand-in and the fix")
}
