package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type labelledTask struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	WorkType string `json:"work_type"`
	Owner    string `json:"owner"`
	Size     string `json:"size"`
	Role     string `json:"role"`
	GoalID   string `json:"goal_id"`
}

type claimsBoard struct {
	Tasks  []labelledTask `json:"tasks"`
	Claims []struct {
		First    string `json:"first"`
		Second   string `json:"second"`
		Patterns []struct {
			First  string `json:"first"`
			Second string `json:"second"`
		} `json:"patterns"`
	} `json:"claims"`
}

func (h *harness) createLabelled(t *testing.T, project, title, extra string) labelledTask {
	t.Helper()
	resp := h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":%q,"objective":"o","criteria":["c"],"constraints":[]%s}`, project, title, extra))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[labelledTask]](t, resp).Result
}

func TestTaskCreate_TheLabelsAreOptionalAndComeBackOnTheTaskTheBoardAndTheEvent(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)

	plain := h.createLabelled(t, project.ID, "Plain", `,"scope":[]`)
	labelled := h.createLabelled(t, project.ID, "Labelled", `,"scope":[],"work_type":"refactor","owner":"dinesh","size":"XL"`)

	require.Empty(t, plain.WorkType)
	require.Empty(t, plain.Owner)
	require.Empty(t, plain.Size)
	require.Equal(t, "refactor", labelled.WorkType)
	require.Equal(t, "dinesh", labelled.Owner)
	require.Equal(t, "XL", labelled.Size)
	require.Empty(t, labelled.Role)
	board := decode[claimsBoard](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	require.Equal(t, []labelledTask{plain, labelled}, board.Tasks)
	detail := decode[struct {
		Task   labelledTask `json:"task"`
		Events []struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		} `json:"events"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+labelled.ID, "", nil))
	require.Equal(t, labelled, detail.Task)
	require.Equal(t, "task.created", detail.Events[0].Type)
	require.Equal(t, map[string]any{"work_type": "refactor", "owner": "dinesh", "size": "XL"}, map[string]any{
		"work_type": detail.Events[0].Data["work_type"], "owner": detail.Events[0].Data["owner"], "size": detail.Events[0].Data["size"],
	})
	plainDetail := decode[struct {
		Events []struct {
			Data map[string]any `json:"data"`
		} `json:"events"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+plain.ID, "", nil))
	for _, field := range []string{"work_type", "owner", "size"} {
		require.NotContains(t, plainDetail.Events[0].Data, field)
	}
}

func TestTaskCreate_RefusesLabelsOutsideTheSetsWithoutSavingAnything(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	for name, extra := range map[string]string{
		"a work type that is not listed": `,"work_type":"party"`,
		"a kind as a work type":          `,"work_type":"code"`,
		"docs is a kind, not a type":     `,"work_type":"docs"`,
		"research is a kind, not a type": `,"work_type":"research"`,
		"a size past XL":                 `,"size":"XXL"`,
		"an owner with spaces":           `,"owner":"big head"`,
		"an owner who is a reviewer":     `,"owner":"gilfoyle"`,
		"an unknown field":               `,"priority":1`,
	} {
		resp := h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":"T","objective":"o","criteria":["c"],"constraints":[],"scope":[]%s}`, project.ID, extra))

		require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest), name)
	}
	require.Empty(t, h.board(t).Tasks)
}

func TestBoardSnapshot_ListsTheOverlapsBetweenOpenTasks(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	wide := h.createLabelled(t, project.ID, "Wide", `,"scope":["internal/**","docs/**"]`)
	narrow := h.createLabelled(t, project.ID, "Narrow", `,"scope":["internal/api/*.go"]`)
	h.createLabelled(t, project.ID, "Apart", `,"scope":["cmd/**"]`)

	board := decode[claimsBoard](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))

	require.Len(t, board.Claims, 1)
	claim := board.Claims[0]
	require.ElementsMatch(t, []string{wide.ID, narrow.ID}, []string{claim.First, claim.Second})
	require.Len(t, claim.Patterns, 1)

	h.send(t, "task.cancel", fmt.Sprintf(`{"task_id":%q}`, narrow.ID))

	require.Empty(t, decode[claimsBoard](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil)).Claims)
}

func TestBoardSnapshot_WithNothingOverlappingSaysSoWithAnEmptyList(t *testing.T) {
	h := start(t)
	h.login(t)

	body := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))

	require.Equal(t, []any{}, body["claims"])
	require.Equal(t, false, body["claims_too_many"])
}

func TestBoardSnapshot_HostileScopesCameBackAsTooManyToCompareWithNoClaims(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	for task := range 12 {
		patterns := make([]string, 50)
		for p := range patterns {
			segments := make([]string, 22)
			for k := range segments {
				segments[k] = "**"
				if k%2 == 1 {
					segments[k] = fmt.Sprintf("*%c*%c*", 'a'+rune((task+k)%26), 'a'+rune((p+k*3)%26))
				}
			}
			patterns[p] = `"` + strings.Join(segments, "/") + `"`
		}
		h.createLabelled(t, project.ID, fmt.Sprintf("Hostile %d", task), `,"scope":[`+strings.Join(patterns, ",")+`]`)
	}

	body := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))

	require.Equal(t, true, body["claims_too_many"])
	require.Equal(t, []any{}, body["claims"])
	require.Len(t, body["tasks"], 12)
}

func TestBoardSnapshot_AClaimShowsFivePatternPairsAndCountsTheRest(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	patterns := make([]string, 10)
	for i := range patterns {
		patterns[i] = fmt.Sprintf(`"src/%s"`, strings.Repeat("*", i+1))
	}
	scope := `,"scope":[` + strings.Join(patterns, ",") + `]`
	h.createLabelled(t, project.ID, "One", scope)
	h.createLabelled(t, project.ID, "Two", scope)

	board := decode[struct {
		Claims []struct {
			Patterns []struct{} `json:"patterns"`
			More     int        `json:"more"`
		} `json:"claims"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))

	require.Len(t, board.Claims, 1)
	require.Len(t, board.Claims[0].Patterns, 5)
	require.Equal(t, 95, board.Claims[0].More)
}
