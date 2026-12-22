package httpapi_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginehttp"
)

type needsShape struct {
	AsOfSeq uint64 `json:"as_of_seq"`
	Needs   []struct {
		Key    string `json:"key"`
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
		Href   string `json:"href"`
		Card   string `json:"card"`
	} `json:"needs"`
}

func (h *harness) needs(t *testing.T) needsShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/needs", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[needsShape](t, resp)
}

func TestNeeds_AnIdleEngineHasNoneAndAnswersWithAnEmptyList(t *testing.T) {
	h := start(t)
	h.login(t)

	got := h.needs(t)

	require.NotNil(t, got.Needs)
	require.Empty(t, got.Needs)
}

func TestNeeds_ACardWaitingAndAGoalReadyToPushAreTwoNeedsInTheWordsTheInboxUses(t *testing.T) {
	r := startConfirming(t)
	card := r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	ready := r.readyGoal(t, r.addProject(t).ID)

	got := r.needs(t)

	byKey := map[string]string{}
	for _, need := range got.Needs {
		byKey[need.Key] = need.Detail
	}
	require.Equal(t, map[string]string{
		"approval:" + card:           "Dinesh is waiting for your approval.",
		"goal:" + ready.ID + ":ship": "A goal is ready to push.",
	}, byKey)
	require.NotZero(t, got.AsOfSeq)
}

func TestNeeds_AreTheNeedsOfTheSameRuleOverTheFiveSnapshotsTheShellUsedToRead(t *testing.T) {
	r := startConfirming(t)
	r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	r.seedCard(t, 2, "jared", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/other"}`)
	r.readyGoal(t, r.addProject(t).ID)

	got := r.needs(t)

	desk := decode[struct {
		Runs []struct {
			PersonaID string `json:"persona_id"`
			Approvals []struct {
				ID string `json:"id"`
			} `json:"approvals"`
		} `json:"runs"`
	}](t, r.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil))
	goals := decode[struct {
		Goals []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"goals"`
	}](t, r.do(t, http.MethodGet, "/api/v1/snapshot/goals", "", nil))
	var facts domain.NeedFacts
	names := map[string]string{"dinesh": "Dinesh", "jared": "Jared"}
	for _, run := range desk.Runs {
		for _, approval := range run.Approvals {
			facts.Approvals = append(facts.Approvals, domain.NeedApprovalFact{ID: approval.ID, Persona: names[run.PersonaID]})
		}
	}
	for _, goal := range goals.Goals {
		facts.Goals = append(facts.Goals, domain.NeedGoalFact{ID: goal.ID, State: goal.State})
	}
	var want []string
	for _, need := range domain.NeedsOf(facts) {
		want = append(want, need.Key+"|"+string(need.Kind)+"|"+need.Detail+"|"+need.Href)
	}
	var have []string
	for _, need := range got.Needs {
		have = append(have, need.Key+"|"+need.Kind+"|"+need.Detail+"|"+need.Href)
	}
	require.ElementsMatch(t, want, have)
	require.Len(t, have, 3)
}

func TestNeeds_OnlyAPlainCardCarriesItsIdAndAPushingOneAndEveryOtherNeedNeverDo(t *testing.T) {
	r := startConfirming(t)
	plain := r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	pushing := r.seedCard(t, 2, "jared", domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`)
	ready := r.readyGoal(t, r.addProject(t).ID)

	got := r.needs(t)

	cards := map[string]string{}
	for _, need := range got.Needs {
		cards[need.Key] = need.Card
	}
	require.Equal(t, map[string]string{
		"approval:" + plain:          plain,
		"approval:" + pushing:        "",
		"goal:" + ready.ID + ":ship": "",
	}, cards)
}

func (n needsShape) keys() map[string]string {
	byKey := map[string]string{}
	for _, need := range n.Needs {
		byKey[need.Key] = need.Kind
	}
	return byKey
}

func TestNeeds_AGoalTaskForARoleNobodyHoldsIsAHireNeed(t *testing.T) {
	h := start(t)
	h.login(t)
	h.runningGoal(t, h.addProject(t).ID)
	for _, p := range h.roster(t).Personas {
		if p.Role == "builder" {
			require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"`+p.ID+`"}`).StatusCode)
		}
	}

	got := h.needs(t).keys()

	require.Equal(t, "hire", got["hire:builder"], "the board's hire list reaches the needs")
}

func TestNeeds_ATaskThatWaitsForTheOwnerIsATaskNeedAndOneThatWaitsForATaskIsNot(t *testing.T) {
	h := start(t)
	h.login(t)
	running := h.runningGoal(t, h.addProject(t).ID)
	first, second := running.Tasks[0].TaskID, running.Tasks[1].TaskID
	require.Empty(t, h.needs(t).keys(), "a task that waits for another asks nothing of the owner")

	require.Equal(t, http.StatusOK, h.send(t, "task.cancel", `{"task_id":"`+first+`"}`).StatusCode)
	got := h.needs(t).keys()

	require.Equal(t, "task", got["task:"+second], "waiting on a cancelled task is the owner's to settle")
}

func TestNeeds_NeedASession(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/needs", "", nil).StatusCode)
}

func TestNeeds_TheAnswerOfANotificationButtonIsTheCommandTheInboxSendsAndTheCardLeavesTheNeeds(t *testing.T) {
	for _, action := range []domain.NoticeAction{domain.NoticeApprove, domain.NoticeDeny} {
		t.Run(string(action), func(t *testing.T) {
			r := startConfirming(t)
			card := r.liveCard(t, "Read", `{"file_path":"/srv/outside"}`)
			require.Contains(t, r.needs(t).keys(), "approval:"+card.ID)
			c, err := enginehttp.Dial(t.Context(), r.base+"/#t="+launchToken)
			require.NoError(t, err)
			id, err := domain.ParseApprovalID(card.ID)
			require.NoError(t, err)

			require.NoError(t, c.Command(t.Context(), "notice-"+string(action)+"-"+card.ID, "approval.decide", map[string]string{"approval_id": id.String(), "decision": string(action.Decision()), "note": ""}))

			require.NotContains(t, r.needs(t).keys(), "approval:"+card.ID)
		})
	}
}

func TestNeeds_AGitHubEventTheWatchSawIsANeedAndTheFirstLookIsNot(t *testing.T) {
	h := start(t)
	h.login(t)
	pull := domain.PullSight{Ref: domain.PullRef{Repo: "o/r", Number: 7}, Title: "Add it", Address: "https://github.com/o/r/pull/7", Author: "zhad", State: domain.PullOpen, Checks: domain.ChecksPassing}
	red := pull
	red.Checks = domain.ChecksFailing
	h.pulls.looks = [][]domain.PullSight{{pull}, {red}}
	require.Equal(t, http.StatusOK, h.command(t, "gh-needs", `{"type":"github.set","payload":{"watch":true,"host_acts":false,"personas_act":false,"delivery":"draft_pr"}}`).StatusCode)

	require.NoError(t, h.watch.Poll(t.Context()))
	require.Empty(t, h.needs(t).Needs, "the first look is only a baseline")

	require.NoError(t, h.watch.Poll(t.Context()))
	got := h.needs(t).Needs
	require.Len(t, got, 1)
	require.Equal(t, "github", got[0].Kind)
	require.Equal(t, "github:checks_failed:https://github.com/o/r/pull/7:"+strconv.FormatInt(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC).Unix(), 10), got[0].Key)
	require.Equal(t, `the checks failed on: o/r#7 "Add it"`, got[0].Detail)
	require.Equal(t, "#/settings", got[0].Href)
}

func TestNeeds_AFinishedGoalTheTrackerKeepsIsADoneNeedWithItsLineAndLink(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Empty(t, h.needs(t).Needs)

	h.finished.Record("done:g1", "Fix the login was pushed.", "#/goals/g1")

	got := h.needs(t).Needs
	require.Len(t, got, 1)
	require.Equal(t, "done", got[0].Kind)
	require.Equal(t, "done:g1", got[0].Key)
	require.Equal(t, "Fix the login was pushed.", got[0].Detail)
	require.Equal(t, "#/goals/g1", got[0].Href)
}

func TestNeeds_AChangeTheHostProposesToARunningGoalIsANeedUntilTheOwnerDecides(t *testing.T) {
	h := start(t)
	h.login(t)
	running := h.runningGoal(t, h.addProject(t).ID)
	key := "goal:" + running.ID + ":amendment"
	change := domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"b"}}

	h.holdAmendment(t, running.ID, change)
	require.Equal(t, "plan", h.needs(t).keys()[key])

	require.Equal(t, http.StatusOK, h.send(t, "goal.reject_amendment", `{"goal_id":"`+running.ID+`"}`).StatusCode)
	require.NotContains(t, h.needs(t).keys(), key)

	h.holdAmendment(t, running.ID, change)
	require.Contains(t, h.needs(t).keys(), key, "a second change to the same goal is a need again")
}

func TestNeeds_ASuggestedGoalIsANeedUntilItIsAcceptedOrDismissed(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	_, err := h.ideas.Suggest(t.Context(), "erlich", "Add a logo to the landing page", "")
	require.NoError(t, err)
	_, err = h.ideas.Suggest(t.Context(), "erlich", "Write the launch post", "")
	require.NoError(t, err)
	waiting := h.pendingOf(t, "erlich").Suggestions
	accepted, dismissed := "suggestion:"+waiting[0].ID, "suggestion:"+waiting[1].ID
	require.Equal(t, map[string]string{accepted: "suggestion", dismissed: "suggestion"}, h.needs(t).keys())

	require.Equal(t, http.StatusOK, h.send(t, "suggestion.dismiss", `{"persona_id":"erlich","suggestion_id":"`+waiting[1].ID+`"}`).StatusCode)
	require.NotContains(t, h.needs(t).keys(), dismissed)
	require.Equal(t, http.StatusOK, h.send(t, "suggestion.accept", `{"persona_id":"erlich","suggestion_id":"`+waiting[0].ID+`","project_id":"`+project.ID+`"}`).StatusCode)

	require.NotContains(t, h.needs(t).keys(), accepted)
}

func TestNeeds_ANoteHeldForApprovalIsANeedUntilItIsDecided(t *testing.T) {
	for _, command := range []string{"memory.accept", "memory.reject"} {
		t.Run(command, func(t *testing.T) {
			h := start(t)
			h.login(t)
			h.proposeAs(t, "gilfoyle", "Reviews")
			id := h.proposalsList(t).Proposals[0].ID
			got := h.needs(t).Needs
			require.Len(t, got, 1)
			require.Equal(t, "note:"+id, got[0].Key)
			require.Equal(t, "Gilfoyle has a note for you to accept.", got[0].Detail)

			require.Equal(t, http.StatusOK, h.send(t, command, `{"proposal_id":"`+id+`"}`).StatusCode)

			require.Empty(t, h.needs(t).Needs)
		})
	}
}

func TestNeeds_ASnoozedNoteLeavesTheNeedsUntilItWakes(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	key := "note:" + h.proposalsList(t).Proposals[0].ID

	require.Equal(t, http.StatusOK, h.command(t, "snooze-note", `{"type":"need.snooze","payload":{"key":"`+key+`","for":"hour"}}`).StatusCode)
	require.Empty(t, h.needs(t).Needs)
	h.clock.Advance(time.Hour)

	require.Contains(t, h.needs(t).keys(), key)
}
