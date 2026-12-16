package e2e_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRolesWalk_AGoalWithAPMDocumentAQACodeTaskAndADevopsCodeTaskIsPlannedBuiltReviewedAndMerged(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=roles")
	a := serveAPI(t, w)

	submitted := a.submit(w)
	proposed := a.awaitGoal(submitted.ID, "proposed")
	require.ElementsMatch(t, []string{"prd", "suite", "pipeline"}, planKeys(proposed.Goal))

	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")

	require.Equal(t, 3, ready.Goal.Merged)
	var page kindedGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &page)
	ids := map[string]string{}
	for _, tk := range page.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
		switch tk.Key {
		case "prd":
			require.Equal(t, domain.RolePM, roleOfPersona(t, tk.Persona))
			require.Equal(t, "document", tk.Kind)
		case "suite":
			require.Equal(t, domain.RoleQA, roleOfPersona(t, tk.Persona))
			require.Equal(t, "code", tk.Kind)
		case "pipeline":
			require.Equal(t, domain.RoleDevops, roleOfPersona(t, tk.Persona))
			require.Equal(t, "code", tk.Kind)
		}
	}
	require.Len(t, ids, 3)
	require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "artifact": "pass", "review": "pass"}, gateVerdicts(t, w, domain.TaskID(ids["prd"])))
	require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "review": "pass"}, gateVerdicts(t, w, domain.TaskID(ids["suite"])))
	require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "review": "pass"}, gateVerdicts(t, w, domain.TaskID(ids["pipeline"])))

	tl := w.timelineOf(t, submitted.ID, ids)
	for key, who := range map[string]string{"prd": "you are a PM and", "suite": "you are a QA engineer and", "pipeline": "you are a devops engineer and"} {
		texts, _ := w.runTexts(t, tl.started(key)[0].RunID.String())
		require.True(t, hasText(texts, who), key)
	}
}

func TestRolesWalk_OnAHostOnlyTeamEachOfTheThreeRolesIsAskedForAsAHire(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOpts(t, true, func(c *config.Config) { c.Team = config.TeamHost }, nil, "SCV_FAKE_CLAUDE=roles")
	a := serveAPI(t, w)

	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "running")

	for _, role := range []string{"pm", "qa", "devops"} {
		board := a.awaitHire(role)
		need := board.Hires[slices.IndexFunc(board.Hires, func(h hireNeedShape) bool { return h.Role == role })]
		require.NotEmpty(t, need.Candidates, role)
		require.NotEmpty(t, need.Tasks, role)
		for _, tk := range board.Tasks {
			if tk.State == "ready" && len(need.Tasks) > 0 && tk.Title == need.Tasks[0].Title {
				require.Equal(t, "no "+role+" on the floor yet", tk.Waiting)
			}
		}
	}
	require.Equal(t, "running", a.goalPage(submitted.ID).Goal.State, "nothing failed and no attempt was spent")
}
