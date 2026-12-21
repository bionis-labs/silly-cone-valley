package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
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
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

type pushMemory struct {
	mu      sync.Mutex
	state   push.State
	account []byte
}

func (m *pushMemory) Load(context.Context) (push.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.state
	state.Registrations = slices.Clone(m.state.Registrations)
	return state, nil
}

func (m *pushMemory) Save(_ context.Context, state push.State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
	return nil
}

func (m *pushMemory) ReadServiceAccount(context.Context) (domain.ServiceAccount, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.account == nil {
		return domain.ServiceAccount{}, false, nil
	}
	account, err := domain.ParseServiceAccount(m.account)
	return account, err == nil, err
}

func (m *pushMemory) WriteServiceAccount(_ context.Context, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.account = bytes.Clone(data)
	return nil
}

type pushSends struct {
	mu   sync.Mutex
	sent []domain.PushMessage
}

func (p *pushSends) Send(_ context.Context, m domain.PushMessage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, m)
	return nil
}

type pushRig struct {
	service *push.Service
	memory  *pushMemory
	sends   *pushSends
	opts    *httpapi.Options
}

func (r *pushRig) options() httpapi.Options { return *r.opts }

func newPushRig(keys *phones.Service, opts *httpapi.Options) *pushRig {
	rig := &pushRig{memory: &pushMemory{}, sends: &pushSends{}, opts: opts}
	rig.service = push.New(push.Deps{
		Needs:  func(ctx context.Context) ([]domain.Need, error) { return httpapi.NeedsOf(*opts)(ctx) },
		Prefs:  opts.NotifyPrefs,
		Paired: keys,
		Store:  rig.memory,
		Files:  pushDisk{},
		Sender: rig.sends,
		Now:    time.Now,
		After:  time.After,
	})
	return rig
}

var pushKey = func() func() *rsa.PrivateKey {
	var once sync.Once
	var key *rsa.PrivateKey
	return func() *rsa.PrivateKey {
		once.Do(func() { key, _ = rsa.GenerateKey(rand.Reader, 2048) })
		return key
	}
}()

func pushKeyFile(t *testing.T, project string) (text, secret string) {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(pushKey())
	require.NoError(t, err)
	secret = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	data, err := json.Marshal(map[string]any{"type": "service_account", "project_id": project, "client_email": "pusher@" + project + ".iam.example.test", "private_key": secret})
	require.NoError(t, err)
	return string(data), secret
}

func pushGoogleServices(t *testing.T, project, packageName string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"project_info": map[string]any{"project_number": "123456789", "project_id": project},
		"client": []any{map[string]any{
			"client_info": map[string]any{"mobilesdk_app_id": "1:123456789:android:abc123", "android_client_info": map[string]any{"package_name": packageName}},
			"api_key":     []any{map[string]any{"current_key": "demo-api-key"}},
		}},
	})
	require.NoError(t, err)
	return string(data)
}

type pushShape struct {
	Enabled   bool   `json:"enabled"`
	ProjectID string `json:"project_id"`
	HasKey    bool   `json:"has_key"`
	Phones    int    `json:"phones"`
	Settings  *struct {
		ProjectID string `json:"project_id"`
		AppID     string `json:"app_id"`
		APIKey    string `json:"api_key"`
		SenderID  string `json:"sender_id"`
	} `json:"settings"`
}

func (h *harness) pushSnapshot(t *testing.T) (pushShape, string) {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/push", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	var raw bytes.Buffer
	_, err := raw.ReadFrom(resp.Body)
	require.NoError(t, err)
	var shape pushShape
	require.NoError(t, json.Unmarshal(raw.Bytes(), &shape))
	return shape, raw.String()
}

func (h *harness) pushCommand(t *testing.T, kind, payload string) *http.Response {
	t.Helper()
	h.keys++
	return h.command(t, fmt.Sprintf("push-%d", h.keys), fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload))
}

type pushDisk struct{}

func (pushDisk) ReadPicked(_ context.Context, path string, limit int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, push.ErrFileUnreadable
	}
	return data[:min(len(data), limit)], nil
}

func fileBody(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picked.json")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	encoded, err := json.Marshal(map[string]string{"path": path})
	require.NoError(t, err)
	return string(encoded)
}

func TestPush_OnlyTheSignedInOwnerReachesTheSnapshot(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/push", "", nil).StatusCode)
}

func TestPush_ItIsOffAndEmptyUntilTheOwnerSetsItUp(t *testing.T) {
	h := start(t)
	h.login(t)

	shape, raw := h.pushSnapshot(t)

	require.Equal(t, pushShape{}, shape)
	require.JSONEq(t, `{"enabled":false,"project_id":"","has_key":false,"phones":0,"settings":null}`, raw)
}

func TestPush_TheOwnerSetsItUpWithTwoFilesAndTheKeyNeverComesBack(t *testing.T) {
	h := start(t)
	h.login(t)
	keyText, secret := pushKeyFile(t, "demo-project")
	body := strings.Builder{}
	collect := func(resp *http.Response) {
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var raw bytes.Buffer
		_, err := raw.ReadFrom(resp.Body)
		require.NoError(t, err)
		body.Write(raw.Bytes())
	}

	collect(h.pushCommand(t, "push.set_service_account", fileBody(t, keyText)))
	collect(h.pushCommand(t, "push.set_settings", fileBody(t, pushGoogleServices(t, "demo-project", "com.bionislabs.scvmobile"))))
	collect(h.pushCommand(t, "push.set", `{"enabled":true}`))
	shape, raw := h.pushSnapshot(t)
	body.WriteString(raw)

	require.True(t, shape.Enabled)
	require.True(t, shape.HasKey)
	require.Equal(t, "demo-project", shape.ProjectID)
	require.NotNil(t, shape.Settings)
	require.Equal(t, "demo-api-key", shape.Settings.APIKey)
	require.Equal(t, "1:123456789:android:abc123", shape.Settings.AppID)
	require.Equal(t, "123456789", shape.Settings.SenderID)
	require.NotContains(t, body.String(), "PRIVATE")
	require.NotContains(t, body.String(), strings.TrimSpace(strings.Split(secret, "-----")[2])[:40])
	require.NotContains(t, body.String(), "pusher@")
}

func TestPush_TheSettingsAreHandedOutOnlyWhileTheSwitchIsOn(t *testing.T) {
	h := start(t)
	h.login(t)
	keyText, _ := pushKeyFile(t, "demo-project")
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_service_account", fileBody(t, keyText)).StatusCode)
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_settings", fileBody(t, pushGoogleServices(t, "demo-project", "com.bionislabs.scvmobile"))).StatusCode)

	off, _ := h.pushSnapshot(t)
	require.Nil(t, off.Settings)

	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set", `{"enabled":true}`).StatusCode)
	on, _ := h.pushSnapshot(t)
	require.NotNil(t, on.Settings)
}

func TestPush_ABadFileOrAnotherProjectIsRefusedInOneSentenceAndChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	keyText, _ := pushKeyFile(t, "demo-project")
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_service_account", fileBody(t, keyText)).StatusCode)
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_settings", fileBody(t, pushGoogleServices(t, "demo-project", "com.bionislabs.scvmobile"))).StatusCode)
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set", `{"enabled":true}`).StatusCode)
	otherKey, _ := pushKeyFile(t, "other-project")

	for name, c := range map[string]struct{ kind, payload, message string }{
		"missing file":     {"push.set_service_account", `{"path":"/nonexistent/folder/key.json"}`, "That file could not be read."},
		"missing settings": {"push.set_settings", `{"path":"/nonexistent/folder/google-services.json"}`, "That file could not be read."},
		"not a key":        {"push.set_service_account", fileBody(t, "hello"), "That is not a Firebase service account key file."},
		"another project":  {"push.set_service_account", fileBody(t, otherKey), "The key is for the project other-project, the app settings are for"},
		"another app":      {"push.set_settings", fileBody(t, pushGoogleServices(t, "demo-project", "com.example.other")), "That is not a google-services.json file for the app com.bionislabs.scvmobile."},
		"settings project": {"push.set_settings", fileBody(t, pushGoogleServices(t, "other-project", "com.bionislabs.scvmobile")), "The app settings are for the project other-project, the key is for demo-project."},
	} {
		t.Run(name, func(t *testing.T) {
			failed := h.errorOf(t, h.pushCommand(t, c.kind, c.payload), http.StatusConflict)
			require.Equal(t, "conflict", failed.Error.Code)
			require.Contains(t, failed.Error.Message, c.message)
		})
	}
	shape, _ := h.pushSnapshot(t)
	require.Equal(t, "demo-project", shape.ProjectID)
	require.True(t, shape.HasKey)
}

func TestPush_TurningItOnIsRefusedInOneSentenceUntilBothFilesAreThere(t *testing.T) {
	h := start(t)
	h.login(t)

	failed := h.errorOf(t, h.pushCommand(t, "push.set", `{"enabled":true}`), http.StatusConflict)

	require.Equal(t, "Add the service account key and the app settings first.", failed.Error.Message)
	shape, _ := h.pushSnapshot(t)
	require.False(t, shape.Enabled)
}

func TestPush_APairedPhoneRegistersItsTokenAndTheSnapshotCountsIt(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedKeys(t, h.authorizedLine(t))
	fingerprint := h.pairedPhones(t).Phones[0].Fingerprint

	registered := h.pushCommand(t, "push.register", fmt.Sprintf(`{"token":"device-token","remote":"remote-1","phone":%q}`, fingerprint))
	require.Equal(t, http.StatusOK, registered.StatusCode)
	h.pushCommand(t, "push.register", `{"token":"stray-token","remote":"remote-1","phone":"SHA256:nobody"}`)

	shape, _ := h.pushSnapshot(t)
	require.Equal(t, 1, shape.Phones, "a token whose phone is not paired is not counted")
}

func TestPush_ARegistrationWithoutATokenIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)

	failed := h.errorOf(t, h.pushCommand(t, "push.register", `{"remote":"remote-1","phone":"SHA256:a"}`), http.StatusBadRequest)

	require.Equal(t, "invalid", failed.Error.Code)
}

func TestPush_TheTestButtonAnswersHowManyPhonesGotIt(t *testing.T) {
	h := start(t)
	h.login(t)
	keyText, _ := pushKeyFile(t, "demo-project")
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_service_account", fileBody(t, keyText)).StatusCode)
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set_settings", fileBody(t, pushGoogleServices(t, "demo-project", "com.bionislabs.scvmobile"))).StatusCode)
	h.seedKeys(t, h.authorizedLine(t))
	fingerprint := h.pairedPhones(t).Phones[0].Fingerprint
	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.register", fmt.Sprintf(`{"token":"device-token","remote":"remote-1","phone":%q}`, fingerprint)).StatusCode)

	off := h.errorOf(t, h.pushCommand(t, "push.test", `{}`), http.StatusConflict)
	require.Equal(t, "Push to phone is off.", off.Error.Message)

	require.Equal(t, http.StatusOK, h.pushCommand(t, "push.set", `{"enabled":true}`).StatusCode)
	tested := decode[struct {
		Result struct {
			Sent int `json:"sent"`
		} `json:"result"`
	}](t, h.pushCommand(t, "push.test", `{}`))

	require.Equal(t, 1, tested.Result.Sent)
	require.Equal(t, []domain.PushMessage{{Token: "device-token", Title: "Test push", Body: "Push to phone works.", Remote: "remote-1"}}, h.push.sends.sent)
}

func TestPush_TheHelloNamesTheSnapshotAndTheFiveCommands(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	for _, name := range []string{"snapshot.push", "push.set", "push.set_service_account", "push.set_settings", "push.register", "push.test"} {
		require.Contains(t, hello.Capabilities, name)
	}
}

func TestPush_TheNeedsTheServiceReadsAreTheOnesTheNeedsSnapshotAnswers(t *testing.T) {
	h := startConfirming(t)
	h.finished.Record("done:g1", "Ship it was pushed.", "#/goals/g1")
	snoozed := "approval:" + h.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	h.seedCard(t, 2, "jared", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/other"}`)
	require.Equal(t, http.StatusOK, h.command(t, "snooze-push", `{"type":"need.snooze","payload":{"key":"`+snoozed+`","for":"hour"}}`).StatusCode)

	served := h.needs(t).keys()
	needs, err := httpapi.NeedsOf(h.push.options())(t.Context())

	require.NoError(t, err)
	read := map[string]string{}
	for _, need := range needs {
		read[need.Key] = string(need.Kind)
	}
	require.Equal(t, served, read)
	require.Equal(t, "done", read["done:g1"])
	require.NotContains(t, read, snoozed, "a snoozed need is not read by the push service")
}
