package domain_test

import (
	"encoding/json/v2"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type scenarioNeed struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

type scenarioNotice struct {
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Href  string   `json:"href"`
	Keys  []string `json:"keys"`
}

type scenarioStep struct {
	At       string          `json:"at"`
	Needs    []scenarioNeed  `json:"needs"`
	Expect   *scenarioNotice `json:"expect"`
	Disabled *[]string       `json:"disabled"`
	Quiet    *string         `json:"quiet"`
}

type scenario struct {
	Name     string         `json:"name"`
	Disabled []string       `json:"disabled"`
	Quiet    string         `json:"quiet"`
	Steps    []scenarioStep `json:"steps"`
}

func TestNotifier_RunsTheSharedScenarios(t *testing.T) {
	raw, err := os.ReadFile("testdata/notify_scenarios.json")
	require.NoError(t, err)
	var file struct {
		Scenarios []scenario `json:"scenarios"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Scenarios)
	for _, sc := range file.Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			disabled, quiet := sc.Disabled, sc.Quiet
			notifier := domain.NewNotifier()
			for i, step := range sc.Steps {
				if step.Disabled != nil {
					disabled = *step.Disabled
				}
				if step.Quiet != nil {
					quiet = *step.Quiet
				}
				prefs, err := domain.NewNotifyPrefs(disabled, quiet)
				require.NoError(t, err)
				at, err := time.Parse("2006-01-02T15:04:05", step.At)
				require.NoError(t, err)
				needs := make([]domain.Need, 0, len(step.Needs))
				for _, n := range step.Needs {
					needs = append(needs, domain.Need{Key: n.Key, Kind: domain.NeedKind(n.Kind), Detail: n.Detail, Href: n.Href})
				}
				got, posted := notifier.Step(at, needs, prefs)
				if step.Expect == nil {
					require.Falsef(t, posted, "step %d at %s posted %+v", i, step.At, got)
					continue
				}
				require.Truef(t, posted, "step %d at %s posted nothing", i, step.At)
				require.Equal(t, domain.Notice{Title: step.Expect.Title, Body: step.Expect.Body, Href: step.Expect.Href, Keys: step.Expect.Keys}, got, "step %d", i)
			}
		})
	}
}

func TestNewNotifyPrefs_RefusesWhatItDoesNotKnow(t *testing.T) {
	for _, tc := range []struct {
		disabled []string
		quiet    string
	}{
		{[]string{"sound"}, ""},
		{nil, "22:00"},
		{nil, "22:00-22:00"},
		{nil, "24:00-07:00"},
		{nil, "22:60-07:00"},
		{nil, "+2:00-07:00"},
		{nil, "7:00-08:00"},
	} {
		_, err := domain.NewNotifyPrefs(tc.disabled, tc.quiet)
		require.ErrorIs(t, err, domain.ErrInvalid, "%v %q", tc.disabled, tc.quiet)
	}
	prefs, err := domain.NewNotifyPrefs([]string{"hire", "plan", "hire"}, "22:00-07:00")
	require.NoError(t, err)
	require.Equal(t, []domain.NeedKind{"hire", "plan"}, prefs.Disabled())
	require.False(t, prefs.Wants(domain.NeedHire))
	require.True(t, prefs.Wants(domain.NeedShip))
	require.Equal(t, "22:00-07:00", prefs.Quiet().String())
}

func TestNotice_NeverCarriesAnythingButTheClosedPhrases(t *testing.T) {
	facts := domain.NeedFacts{
		Approvals:       []domain.NeedApprovalFact{{ID: "a1", Persona: "Richard"}},
		Goals:           []domain.NeedGoalFact{{ID: "g1", State: "proposed"}},
		Tasks:           []domain.NeedTaskFact{{ID: "t1", Attention: "blocked"}},
		BlockedRuntimes: []domain.RuntimeKind{domain.RuntimeClaude},
	}
	for _, need := range domain.NeedsOf(facts) {
		notice := domain.NoticeOf([]domain.Need{need})
		require.NotEmpty(t, notice.Title)
		require.Less(t, len(notice.Body), 80, "one short line")
		require.NotContains(t, notice.Body+notice.Title, "\n")
	}
}

func TestCardIsPlain_OnlyARuntimeAskThatCannotPublishCanBeDecidedFromANotice(t *testing.T) {
	for name, tc := range map[string]struct {
		cause domain.ApprovalCause
		tool  string
		input string
		plain bool
	}{
		"a test run":               {domain.CauseRuntimeAsk, "Bash", `{"command":"go test ./..."}`, true},
		"a file read":              {domain.CauseRuntimeAsk, "Read", `{"file_path":"/tmp/a"}`, true},
		"a file edit":              {domain.CauseRuntimeAsk, "Edit", `{"file_path":"/tmp/a","old_string":"a","new_string":"b"}`, true},
		"a push":                   {domain.CauseRuntimeAsk, "Bash", `{"command":"git push origin main"}`, false},
		"a push after a cd":        {domain.CauseRuntimeAsk, "Bash", `{"command":"cd x && git push"}`, false},
		"a command it cannot read": {domain.CauseRuntimeAsk, "Bash", `{"command":"echo $(git push)"}`, false},
		"an input that is no JSON": {domain.CauseRuntimeAsk, "Bash", `git status`, false},
		"another cause":            {domain.ApprovalCause("question"), "Bash", `{"command":"go test ./..."}`, false},
		"no cause":                 {"", "Bash", `{"command":"go test ./..."}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.plain, domain.CardIsPlain(tc.cause, tc.tool, []byte(tc.input)))
		})
	}
}

func TestNeedsOf_OnlyAPlainApprovalCarriesItsCardAndAConfirmationNever(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{
		Approvals: []domain.NeedApprovalFact{
			{ID: "plain", Persona: "Richard", Plain: true},
			{ID: "pushing", Persona: "Richard"},
			{ID: "confirmed", Persona: "Richard", Plain: true},
		},
		Confirmations: []domain.NeedConfirmationFact{{ID: "c1", Persona: "Richard", Card: "confirmed", Command: "approval.decide"}, {ID: "c2", Command: "goal.ship"}},
	})

	cards := map[string]string{}
	for _, need := range needs {
		cards[need.Key] = need.Card
	}
	require.Equal(t, map[string]string{"approval:plain": "plain", "approval:pushing": "", "confirmation:c1": ""}, cards)
}

func TestNoticeOf_OnlyASingleNeedWithACardGetsButtonsAndASummaryNever(t *testing.T) {
	plain := domain.Need{Key: "approval:a1", Kind: domain.NeedApproval, Detail: "Richard is waiting for your approval.", Href: "#/inbox", Card: "a1"}
	other := domain.Need{Key: "approval:a2", Kind: domain.NeedApproval, Detail: "Dinesh is waiting for your approval.", Href: "#/inbox", Card: "a2"}
	plan := domain.Need{Key: "goal:g1:plan", Kind: domain.NeedPlan, Detail: "A plan is ready for you to read.", Href: "#/goals/g1"}

	single := domain.NoticeOf([]domain.Need{plain})
	require.Equal(t, "a1", single.Card)
	require.Equal(t, []domain.NoticeAction{domain.NoticeApprove, domain.NoticeDeny}, single.Actions())
	require.Empty(t, domain.NoticeOf([]domain.Need{plan}).Actions())
	for _, many := range [][]domain.Need{{plain, other}, {plain, plan}} {
		summary := domain.NoticeOf(many)
		require.Empty(t, summary.Card)
		require.Empty(t, summary.Actions())
		require.Equal(t, "#/inbox", summary.Href)
	}
}

func TestNotifier_ACardNeedKeepsItsButtonsThroughHoldingAndQuietHoursAndAKindTheOwnerTurnedOffGetsNone(t *testing.T) {
	plain := domain.Need{Key: "approval:a1", Kind: domain.NeedApproval, Detail: "Richard is waiting for your approval.", Href: "#/inbox", Card: "a1"}
	at := time.Date(2026, 12, 3, 23, 0, 0, 0, time.Local)
	quiet, err := domain.NewNotifyPrefs(nil, "22:00-07:00")
	require.NoError(t, err)
	off, err := domain.NewNotifyPrefs([]string{"approval"}, "")
	require.NoError(t, err)
	open, err := domain.NewNotifyPrefs(nil, "")
	require.NoError(t, err)

	notifier := domain.NewNotifier()
	_, posted := notifier.Step(at, nil, quiet)
	require.False(t, posted)
	_, posted = notifier.Step(at.Add(time.Minute), []domain.Need{plain}, quiet)
	require.False(t, posted, "quiet hours hold it")
	got, posted := notifier.Step(at.Add(9*time.Hour), []domain.Need{plain}, open)
	require.True(t, posted)
	require.Equal(t, "a1", got.Card, "and it comes out with its buttons after the quiet")

	silenced := domain.NewNotifier()
	_, _ = silenced.Step(at, nil, off)
	_, posted = silenced.Step(at.Add(time.Minute), []domain.Need{plain}, off)
	require.False(t, posted, "a kind the owner turned off posts nothing, buttons or not")
}

func TestNoticeAction_AreTheTwoButtonsAndTheDecisionsTheInboxSends(t *testing.T) {
	for raw, want := range map[string]domain.ApprovalDecision{"approve": domain.ApprovalAllowed, "deny": domain.ApprovalDenied} {
		action, err := domain.ParseNoticeAction(raw)
		require.NoError(t, err)
		require.Equal(t, want, action.Decision())
	}
	for _, raw := range []string{"", "allow", "approve_always", "task", "Approve", "com.apple.UNNotificationDefaultActionIdentifier"} {
		_, err := domain.ParseNoticeAction(raw)
		require.ErrorIs(t, err, domain.ErrInvalid, raw)
	}
}

func notifierNeed(key string, kind domain.NeedKind) domain.Need {
	return domain.Need{Key: key, Kind: kind, Detail: "A plan is ready for you to read.", Href: "#/goals/g1"}
}

func openPrefs(t *testing.T, quiet string) domain.NotifyPrefs {
	t.Helper()
	prefs, err := domain.NewNotifyPrefs(nil, quiet)
	require.NoError(t, err)
	return prefs
}

func TestNotifier_PostsANewNeedWhateverTheWindowDoes(t *testing.T) {
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	notifier := domain.NewNotifier()
	_, posted := notifier.Step(at, nil, openPrefs(t, ""))
	require.False(t, posted)

	got, posted := notifier.Step(at.Add(time.Second), []domain.Need{notifierNeed("goal:g1:plan", domain.NeedPlan)}, openPrefs(t, ""))
	require.True(t, posted, "nothing is held back a moment, the owner may be looking at the window or not")
	require.Equal(t, []string{"goal:g1:plan"}, got.Keys)
}

func TestNotifier_FirstLookOnlyPrimes(t *testing.T) {
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	waiting := []domain.Need{notifierNeed("goal:g1:plan", domain.NeedPlan)}
	notifier := domain.NewNotifier()
	_, posted := notifier.Step(at, waiting, openPrefs(t, ""))
	require.False(t, posted, "what already waits when the first look is taken is not news")
	_, posted = notifier.Step(at.Add(time.Minute), waiting, openPrefs(t, ""))
	require.False(t, posted, "and it stays quiet while it keeps waiting")
}

func TestNotifier_QuietHoursHoldAndThenPost(t *testing.T) {
	at := time.Date(2026, 12, 3, 23, 0, 0, 0, time.Local)
	quiet := openPrefs(t, "22:00-07:00")
	waiting := []domain.Need{notifierNeed("goal:g1:plan", domain.NeedPlan)}
	notifier := domain.NewNotifier()
	_, _ = notifier.Step(at, nil, quiet)
	_, posted := notifier.Step(at.Add(time.Minute), waiting, quiet)
	require.False(t, posted)

	got, posted := notifier.Step(time.Date(2026, 12, 4, 7, 0, 0, 0, time.Local), waiting, quiet)
	require.True(t, posted)
	require.Equal(t, []string{"goal:g1:plan"}, got.Keys)
}

func TestNotifier_GapBatchesABurstIntoOneSummary(t *testing.T) {
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	prefs := openPrefs(t, "")
	first := notifierNeed("goal:g1:plan", domain.NeedPlan)
	second := notifierNeed("goal:g2:ship", domain.NeedShip)
	third := notifierNeed("hire:tester", domain.NeedHire)
	notifier := domain.NewNotifier()
	_, _ = notifier.Step(at, nil, prefs)
	_, posted := notifier.Step(at.Add(time.Second), []domain.Need{first}, prefs)
	require.True(t, posted)

	_, posted = notifier.Step(at.Add(3*time.Second), []domain.Need{first, second}, prefs)
	require.False(t, posted)
	_, posted = notifier.Step(at.Add(6*time.Second), []domain.Need{first, second, third}, prefs)
	require.False(t, posted)
	got, posted := notifier.Step(at.Add(time.Second+domain.NotifyGap), []domain.Need{first, second, third}, prefs)
	require.True(t, posted)
	require.Equal(t, []string{"goal:g2:ship", "hire:tester"}, got.Keys)
	require.Equal(t, "2 things need you", got.Title)
}
