package e2e_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func (c *client) park(kind, payload string) confirmation {
	c.t.Helper()
	return parkedFrom(c.t, kind)(c.raw(kind, payload))
}

func (c *client) parkKeyed(key, kind, payload string) confirmation {
	c.t.Helper()
	return parkedFrom(c.t, kind)(c.doKeyed(http.MethodPost, "/api/v1/commands", fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload), key))
}

func parkedFrom(t *testing.T, kind string) func(int, []byte) confirmation {
	return func(status int, body []byte) confirmation {
		t.Helper()
		require.Equal(t, http.StatusAccepted, status, "%s waits for the owner: %s", kind, body)
		var parked waiting
		require.NoError(t, json.Unmarshal(body, &parked))
		require.Equal(t, "confirmation_required", parked.Code)
		require.Equal(t, kind, parked.Confirmation.Command)
		require.Equal(t, "open", parked.Confirmation.State)
		return parked.Confirmation
	}
}

func (c *client) decideConfirmation(id, decision string) jsontext.Value {
	c.t.Helper()
	status, body := c.raw("confirmation.decide", fmt.Sprintf(`{"confirmation_id":%q,"decision":%q}`, id, decision))
	require.Equal(c.t, http.StatusOK, status, "%s %s: %s", decision, id, body)
	var decided struct {
		Result jsontext.Value `json:"result"`
	}
	require.NoError(c.t, json.Unmarshal(body, &decided))
	return decided.Result
}

func (c *client) confirmations() (open, recent []confirmation) {
	c.t.Helper()
	var list struct {
		Open   []confirmation `json:"open"`
		Recent []confirmation `json:"recent"`
	}
	c.get("/api/v1/snapshot/confirmations", &list)
	return list.Open, list.Recent
}

func (c *client) openIDs() []string {
	c.t.Helper()
	open, _ := c.confirmations()
	var ids []string
	for _, waiting := range open {
		ids = append(ids, waiting.ID)
	}
	return ids
}

type need struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

func (c *client) needs() map[string]need {
	c.t.Helper()
	var list struct {
		Needs []need `json:"needs"`
	}
	c.get("/api/v1/snapshot/needs", &list)
	out := map[string]need{}
	for _, n := range list.Needs {
		out[n.Key] = n
	}
	return out
}

func (w *taskWorld) eventCount(t *testing.T, kind string) int {
	t.Helper()
	entries, err := w.store.After(t.Context(), 0, 1_000_000)
	require.NoError(t, err)
	n := 0
	for _, e := range entries {
		if e.Event.EventName() == kind {
			n++
		}
	}
	return n
}

func TestConfirmWalk_AGoalsPushWaitsForTheOwnersClickADenyPushesNothingAndAnAllowPushesOnce(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove")
	a := serveAPI(t, w)
	ready, _ := a.runGoal(w, "[one] Build the solo module")
	goalID := ready.Goal.ID
	ship := fmt.Sprintf(`{"goal_id":%q}`, goalID)
	branch := "refs/heads/" + ready.Goal.Branch
	pushed := func() string { return shell(t, w.origin, "git", "for-each-ref", "--format=%(refname) %(objectname)") }

	first := a.parkKeyed("ship-1", "goal.ship", ship)

	require.Contains(t, first.Text, "Push the goal branch")
	require.Contains(t, first.Text, ready.Goal.Branch)
	require.Contains(t, a.openIDs(), first.ID, "the card waits in the confirmations snapshot")
	require.NotContains(t, a.needs(), "confirmation:"+first.ID, "the goal's own ship need counts the push once")
	require.Contains(t, a.needs(), "goal:"+goalID+":ship")
	require.NotContains(t, pushed(), branch, "nothing was pushed before the owner's click")
	require.Equal(t, "ready_to_ship", a.goalPage(goalID).Goal.State)
	require.Equal(t, first.ID, a.parkKeyed("ship-1", "goal.ship", ship).ID, "the same key asked again gets the same card")
	require.Equal(t, first.ID, a.park("goal.ship", ship).ID, "a second click under another key gets the same card")

	var denied confirmation
	require.NoError(t, json.Unmarshal(a.decideConfirmation(first.ID, "deny"), &denied))

	require.Equal(t, "denied", denied.State)
	require.NotContains(t, pushed(), branch, "a deny pushes nothing")
	require.Equal(t, "ready_to_ship", a.goalPage(goalID).Goal.State)
	require.NotContains(t, a.needs(), "confirmation:"+first.ID)
	status, body := a.doKeyed(http.MethodPost, "/api/v1/commands", fmt.Sprintf(`{"type":"goal.ship","payload":%s}`, ship), "ship-1")
	require.Equal(t, http.StatusConflict, status)
	require.Contains(t, string(body), domain.ConfirmationDenial)

	second := a.park("goal.ship", ship)
	require.NotEqual(t, first.ID, second.ID, "a denied request does not hold a new one back")
	program := newClient(t, a.base, "a-program", apiToken, 2*time.Minute)

	allowed := program.decideConfirmation(second.ID, "allow")

	var shipped struct {
		Goal apiGoal `json:"goal"`
	}
	require.NoError(t, json.Unmarshal(allowed, &shipped))
	require.Equal(t, "shipped", shipped.Goal.State, "a program holding the launch token allowed it: the owner accepted that on 8 December 2026")
	after := pushed()
	require.Contains(t, after, branch)
	again := a.decideConfirmation(second.ID, "allow")
	require.JSONEq(t, string(allowed), string(again), "deciding twice answers the same result")
	require.Equal(t, after, pushed(), "and pushes nothing again")
	require.Equal(t, 1, w.eventCount(t, "goal.shipped"))
	_, recent := a.confirmations()
	outcomes := map[string]string{}
	for _, c := range recent {
		outcomes[c.ID] = c.State + "/" + c.Outcome
	}
	require.Equal(t, map[string]string{first.ID: "denied/", second.ID: "allowed/ok"}, outcomes)
	require.Empty(t, a.openIDs())
}

func TestConfirmWalk_ANewRepositoryRootIsAddedAtOnceWithNoConfirmation(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true)
	a := serveAPI(t, w)
	second := filepath.Join(filepath.Dir(w.source), "second")
	require.NoError(t, os.MkdirAll(second, 0o755))
	shell(t, second, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, second, "git", "config", "user.name", "Owner")
	shell(t, second, "git", "config", "user.email", "owner@example.com")
	writeFile(t, second, "README.md", "second\n")
	shell(t, second, "git", "add", ".")
	shell(t, second, "git", "commit", "--quiet", "-m", "base")
	rootsOf := func() int {
		board, err := w.b.Task.Board(t.Context())
		require.NoError(t, err)
		return len(board.Projects[0].Roots)
	}
	require.Equal(t, 1, rootsOf())

	a.ok("project.root_add", fmt.Sprintf(`{"project_id":%q,"repository":%q,"branch":"main"}`, w.project, second))

	require.Equal(t, 2, rootsOf(), "a root is added when it is asked for")
	require.Equal(t, 1, w.eventCount(t, "project.root_added"))
	require.Empty(t, a.openIDs(), "no confirmation waits for it")
}

func TestConfirmWalk_AnAgentsPushCardTurnsIntoAConfirmationAndATooLongOneIsRefusedWhole(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove")
	a := serveAPI(t, w)
	cardOf := func(persona string) string {
		var id string
		eventually.Until(t, func() bool {
			desk, err := w.b.Run.Snapshot(t.Context())
			require.NoError(t, err)
			for _, r := range desk.Runs {
				if r.PersonaID == persona && len(r.Approvals) == 1 {
					id = r.Approvals[0].ID
					return true
				}
			}
			return false
		}, time.Minute, 50*time.Millisecond, "%s's push asks the owner", persona)
		return id
	}
	repliesOf := func(persona, want string) {
		eventually.Until(t, func() bool { return strings.Contains(a.peek("/api/v1/snapshot/thread/"+persona), want) }, time.Minute, 50*time.Millisecond, "%s says %q", persona, want)
	}

	a.ok("thread.send", `{"persona_id":"dinesh","text":"fake:regular ask Bash {\"command\":\"git push origin main\"}"}`)
	card := cardOf("dinesh")
	push := fmt.Sprintf(`{"approval_id":%q,"decision":"allow","note":""}`, card)

	parked := a.park("approval.decide", push)

	require.Equal(t, "dinesh", parked.PersonaID)
	require.Equal(t, card, parked.ApprovalID)
	require.Contains(t, parked.Text, "git push origin main")
	require.Equal(t, "Dinesh's push waits for your confirmation.", a.needs()["confirmation:"+parked.ID].Detail)
	a.decideConfirmation(parked.ID, "allow")
	repliesOf("dinesh", "ran Bash")

	a.ok("thread.send", `{"persona_id":"gilfoyle","text":"fake:pushlong"}`)
	long := cardOf("gilfoyle")
	status, body := a.raw("approval.decide", fmt.Sprintf(`{"approval_id":%q,"decision":"allow","note":""}`, long))

	require.Equal(t, http.StatusBadRequest, status, "%s", body)
	require.Contains(t, string(body), "This request is too long to confirm here (")
	require.Contains(t, string(body), "at most 20")
	for _, open := range a.openIDs() {
		require.NotEqual(t, long, open)
	}
	a.ok("approval.decide", fmt.Sprintf(`{"approval_id":%q,"decision":"deny","note":"too long to read"}`, long))
	repliesOf("gilfoyle", "the owner said no")
}
