package e2e_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/fcm"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const pushLook = 50 * time.Millisecond

type fakeFirebase struct {
	server  *httptest.Server
	mu      sync.Mutex
	sent    []sentPush
	grants  int
	failing atomic.Bool
}

type sentPush struct {
	Bearer  string
	Message struct {
		Token   string            `json:"token"`
		Data    map[string]string `json:"data"`
		Android map[string]string `json:"android"`
	} `json:"message"`
}

func newFakeFirebase(t *testing.T) *fakeFirebase {
	t.Helper()
	f := &fakeFirebase{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.grants++
		f.mu.Unlock()
		_, _ = fmt.Fprint(w, `{"access_token":"fake-access","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("POST /send", func(w http.ResponseWriter, r *http.Request) {
		var push sentPush
		if err := json.UnmarshalRead(r.Body, &push); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		push.Bearer = r.Header.Get("Authorization")
		if f.failing.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprintf(w, `{"error":{"status":"INTERNAL","message":"%s %s %s"}}`, push.Message.Token, push.Bearer, push.Message.Data["body"])
			return
		}
		f.mu.Lock()
		f.sent = append(f.sent, push)
		f.mu.Unlock()
		_, _ = fmt.Fprint(w, `{"name":"projects/demo-project/messages/1"}`)
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeFirebase) endpoints() fcm.Endpoints {
	return fcm.Endpoints{Token: f.server.URL + "/token", Send: f.server.URL + "/send"}
}

func (f *fakeFirebase) pushes() []sentPush {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

func (f *fakeFirebase) awaitPushes(t *testing.T, count int) []sentPush {
	t.Helper()
	eventually.Until(t, func() bool { return len(f.pushes()) >= count }, 20*time.Second, 20*time.Millisecond, "Firebase should have been sent %d pushes", count)
	return f.pushes()
}

func (f *fakeFirebase) stillPushes(t *testing.T, count int) {
	t.Helper()
	time.Sleep(10 * pushLook)
	require.Len(t, f.pushes(), count)
}

func pushServiceAccountText(t *testing.T) (text, privateKey string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	privateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	data, err := json.Marshal(map[string]any{"type": "service_account", "project_id": "demo-project", "client_email": "pusher@demo-project.iam.example.test", "private_key": privateKey})
	require.NoError(t, err)
	return string(data), privateKey
}

func pushGoogleServicesText(t *testing.T) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"project_info": map[string]any{"project_number": "123456789", "project_id": "demo-project"},
		"client": []any{map[string]any{
			"client_info": map[string]any{"mobilesdk_app_id": "1:123456789:android:abc123", "android_client_info": map[string]any{"package_name": "com.bionislabs.scvmobile"}},
			"api_key":     []any{map[string]any{"current_key": "demo-api-key"}},
		}},
	})
	require.NoError(t, err)
	return string(data)
}

func fileCommand(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picked.json")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	data, err := json.Marshal(map[string]string{"path": path})
	require.NoError(t, err)
	return string(data)
}

func (w *taskWorld) proposeGoal(t *testing.T) domain.GoalID {
	t.Helper()
	projectID, err := domain.ParseProjectID(w.project)
	require.NoError(t, err)
	project, err := w.store.GetProject(t.Context(), projectID)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := w.b.Git.BaseCommit(t.Context(), project.Home().Repository(), branch)
	require.NoError(t, err)
	id := domain.GoalID(newUUID(t))
	brief, _ := domain.ParseBrief("Write the report")
	submitted, events := domain.SubmitGoal(id, projectID, brief, []domain.RootCommit{{Root: project.Home().ID(), Commit: rootBase}}, time.Now())
	require.NoError(t, w.store.SaveGoal(t.Context(), submitted, events...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "walk", Items: []domain.PlanItemInput{{
		Key: "a", Role: "builder", Size: "S",
		Contract: domain.ContractInput{Title: "Task a", Objective: "commit a.txt", Criteria: []string{"the file exists"}},
		Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The walk asks for the whole review."},
	}}})
	require.NoError(t, err)
	_, err = w.store.UpdateGoal(t.Context(), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, events, err := g.Propose(plan, time.Now())
		return proposed, events, err
	})
	require.NoError(t, err)
	return id
}

func quietAround(now time.Time) string {
	return now.Add(-time.Hour).Format("15:04") + "-" + now.Add(time.Hour).Format("15:04")
}

func enablePush(t *testing.T, w *taskWorld, a *api) (privateKey string) {
	t.Helper()
	address, err := url.Parse(a.base)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	require.NoError(t, w.b.Listening(port, filepath.Join(t.TempDir(), "scvd")))
	var host struct {
		Port    int    `json:"port"`
		Command string `json:"command"`
	}
	a.get("/api/v1/snapshot/phone-host", &host)
	keyLine := phoneKeyType + " " + phoneKeyBlob(t) + " alex-phone"
	phoneKey, err := domain.ParsePhoneKey(keyLine)
	require.NoError(t, err)
	_, err = w.b.Phones.Authorize(t.Context(), phones.Input{PublicKey: keyLine, Port: host.Port, Command: host.Command})
	require.NoError(t, err)

	keyText, privateKey := pushServiceAccountText(t)
	a.ok("push.set_service_account", fileCommand(t, keyText))
	a.ok("push.set_settings", fileCommand(t, pushGoogleServicesText(t)))
	a.ok("push.set", `{"enabled":true}`)
	a.ok("push.register", fmt.Sprintf(`{"token":"device-token","remote":"remote-lan","phone":%q}`, phoneKey.Fingerprint()))
	a.ok("push.register", fmt.Sprintf(`{"token":"device-token","remote":"remote-tailscale","phone":%q}`, phoneKey.Fingerprint()))
	return privateKey
}

func TestPushWalk_ANeedBuzzesAFakeFirebaseOnceAndAGoalUpdateOnceAfterQuietHours(t *testing.T) {
	t.Parallel()
	firebase := newFakeFirebase(t)
	logs := &lockedBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	w := newTaskWorldLogged(t, true, nil, []bridges.Option{bridges.WithPushEndpoints(firebase.endpoints()), bridges.WithPushInterval(pushLook)}, logger)
	a := serveAPI(t, w)

	privateKey := enablePush(t, w, a)

	var snapshot struct {
		Enabled  bool           `json:"enabled"`
		HasKey   bool           `json:"has_key"`
		Phones   int            `json:"phones"`
		Settings map[string]any `json:"settings"`
	}
	a.get("/api/v1/snapshot/push", &snapshot)
	require.True(t, snapshot.Enabled)
	require.True(t, snapshot.HasKey)
	require.Equal(t, 1, snapshot.Phones, "one phone saved twice is one phone")
	require.Equal(t, "demo-api-key", snapshot.Settings["api_key"])
	status, raw := a.do(http.MethodGet, "/api/v1/snapshot/push", "", false)
	require.Equal(t, http.StatusOK, status)
	require.NotContains(t, string(raw), "PRIVATE")
	info, err := os.Stat(filepath.Join(w.cfg.PushDir(), "service-account.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	var tested struct {
		Result struct {
			Sent int `json:"sent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("push.test", `{}`), &tested))
	require.Equal(t, 1, tested.Result.Sent)
	first := firebase.awaitPushes(t, 1)[0]
	require.Equal(t, "Bearer fake-access", first.Bearer)
	require.Equal(t, "device-token", first.Message.Token)
	require.Equal(t, map[string]string{"title": "Test push", "body": "Push to phone works.", "href": "", "remote": "remote-tailscale"}, first.Message.Data)
	require.Equal(t, map[string]string{"priority": "HIGH"}, first.Message.Android)

	time.Sleep(10 * pushLook)
	a.ok("notify.set", fmt.Sprintf(`{"disabled":[],"quiet":%q}`, quietAround(time.Now())))
	goalID := w.proposeGoal(t)
	w.b.Finished.Record("done:"+goalID.String(), "Write the report was pushed.", "#/goals/"+goalID.String())
	firebase.stillPushes(t, 1)

	a.ok("notify.set", `{"disabled":[],"quiet":""}`)
	summary := firebase.awaitPushes(t, 2)[1]
	require.Equal(t, map[string]string{"title": "2 things need you", "body": "1 plan, 1 goal update waiting.", "href": "#/inbox", "remote": "remote-tailscale"}, summary.Message.Data)
	firebase.stillPushes(t, 2)

	w.b.Finished.Record("done:later", "Tidy the board was pushed.", "#/goals/later")
	update := firebase.awaitPushes(t, 3)[2]
	require.Equal(t, map[string]string{"title": "Goal update", "body": "Tidy the board was pushed.", "href": "#/goals/later", "remote": "remote-tailscale"}, update.Message.Data)
	firebase.stillPushes(t, 3)

	firebase.failing.Store(true)
	status, refusal := a.command("push.test", `{}`)
	require.Equal(t, http.StatusConflict, status)
	require.Contains(t, string(refusal), "Firebase did not accept the push, the engine log says why.")
	for _, secret := range []string{privateKey, strings.TrimSpace(strings.Split(privateKey, "-----")[2]), "fake-access", "device-token", "Push to phone works.", "Tidy the board", "Write the report"} {
		require.NotContains(t, string(refusal), secret)
		require.NotContains(t, logs.String(), secret, "no logged line carries a secret or message text")
	}
	require.Contains(t, logs.String(), "push: a message could not be sent", "the failure is logged, so the check above looked at something")
}

func TestPushWalk_AScheduledStandupBuzzesAMorningBriefOnceAndStandupNowBuzzesNone(t *testing.T) {
	t.Parallel()
	firebase := newFakeFirebase(t)
	today := time.Now()
	clock := fakeclock.New(time.Date(today.Year(), today.Month(), today.Day(), 8, 0, 0, 0, today.Location()))
	options := []bridges.Option{bridges.WithPushEndpoints(firebase.endpoints()), bridges.WithPushInterval(pushLook), bridges.WithStandupClock(clock)}
	w := newTaskWorldLogged(t, true, func(cfg *config.Config) { cfg.Standup = config.Standup{At: 9 * 60, NoLede: true} }, options, nil)
	<-w.b.Records.Ready()
	a := serveAPI(t, w)
	enablePush(t, w, a)
	a.ok("notify.set", `{"disabled":[],"quiet":""}`)
	time.Sleep(10 * pushLook)

	a.writeStandup()
	firebase.stillPushes(t, 0)

	clock.Pump(t, func() bool { return len(a.standups().Records) == 2 }, 5*time.Minute, nil)
	brief := firebase.awaitPushes(t, 1)[0]
	require.Equal(t, map[string]string{"title": "Morning brief", "body": "Your morning brief is ready.", "href": "#/brief", "remote": "remote-tailscale"}, brief.Message.Data)
	firebase.stillPushes(t, 1)
}

const pushSecret = "SECRET-sk-live-123"

func newPushedWorld(t *testing.T, prepare func(w *taskWorld, a *api), options ...bridges.Option) (*fakeFirebase, *taskWorld, *api) {
	t.Helper()
	firebase := newFakeFirebase(t)
	options = append(options, bridges.WithPushEndpoints(firebase.endpoints()), bridges.WithPushInterval(pushLook))
	w := newTaskWorldOpts(t, true, nil, options, "SCV_FAKE_CLAUDE=hostplan")
	a := serveAPI(t, w)
	prepare(w, a)
	enablePush(t, w, a)
	a.ok("notify.set", `{"disabled":[],"quiet":""}`)
	time.Sleep(10 * pushLook)
	return firebase, w, a
}

func requireOnePush(t *testing.T, firebase *fakeFirebase, title, body, href string) {
	t.Helper()
	push := firebase.awaitPushes(t, 1)[0]
	require.Equal(t, map[string]string{"title": title, "body": body, "href": href, "remote": "remote-tailscale"}, push.Message.Data)
	firebase.stillPushes(t, 1)
}

func TestPushWalk_AChangeToARunningGoalBuzzesOnceTheOwnerStopsItsHoldAndNotBefore(t *testing.T) {
	t.Parallel()
	var goalID string
	firebase, w, a := newPushedWorld(t, func(w *taskWorld, a *api) {
		submitted, err := w.b.Goal.Submit(t.Context(), w.project, pushSecret+" goal")
		require.NoError(t, err)
		goalID = submitted.ID
		w.awaitGoal(t, goalID, "proposed")
		a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goalID))
		a.awaitGoal(goalID, "running")
	}, bridges.WithHoldClock(fakeclock.New(time.Now())))

	changed, err := w.b.Goal.ProposeAmendment(t.Context(), goalID, domain.AmendmentInput{
		Reason: pushSecret + " reason",
		Brief:  pushSecret + " brief",
		Add: []domain.PlanItemInput{{
			Key: "faq", Kind: "code", Role: "builder", Size: "S", DependsOn: []string{"alpha"},
			Contract: domain.ContractInput{Title: pushSecret + " title", Objective: pushSecret + " objective", Criteria: []string{"The FAQ exists."}},
			Review:   domain.ReviewChoiceInput{Level: "light", Reason: "A small addition."},
		}},
	})
	require.NoError(t, err)
	require.False(t, changed.Auto.HeldUntil.IsZero(), "the change is held: %s", changed.Auto.Reason)
	firebase.stillPushes(t, 0)

	a.ok("goal.stop_auto_approval", fmt.Sprintf(`{"goal_id":%q}`, goalID))

	requireOnePush(t, firebase, "A plan needs you", "A change to a running goal is ready for you to read.", "#/goals/"+goalID)
}

func TestPushWalk_ASuggestedGoalBuzzesOnceWithoutItsBrief(t *testing.T) {
	t.Parallel()
	firebase, w, _ := newPushedWorld(t, func(*taskWorld, *api) {})

	_, err := w.b.Suggestion.Suggest(t.Context(), "erlich", pushSecret+" suggestion", "")
	require.NoError(t, err)

	requireOnePush(t, firebase, "A suggested goal", "The host suggests a goal.", "#/inbox")
}

func TestPushWalk_ANoteToAcceptBuzzesOnceWithoutItsTitleOrText(t *testing.T) {
	t.Parallel()
	firebase, w, _ := newPushedWorld(t, func(_ *taskWorld, a *api) {
		a.ok("persona.set_memory", `{"persona_id":"erlich","notes_proposals":true}`)
	})

	_, err := w.b.Memory.Remember(t.Context(), "erlich", domain.RunID(newUUID(t)), pushSecret+" title", pushSecret+" text")
	require.NoError(t, err)

	requireOnePush(t, firebase, "A note to accept", "Erlich has a note for you to accept.", "#/inbox")
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}
