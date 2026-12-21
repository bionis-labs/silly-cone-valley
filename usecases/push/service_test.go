package push_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

const demoPackage = "com.bionislabs.scvmobile"

var demoKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

func serviceAccountJSON(t *testing.T, project string) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(demoKey())
	require.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"type": "service_account", "project_id": project, "client_email": "pusher@" + project + ".iam.example.test",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	require.NoError(t, err)
	return data
}

func googleServicesJSON(t *testing.T, project, packageName string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"project_info": map[string]any{"project_number": "123456789", "project_id": project},
		"client": []any{map[string]any{
			"client_info": map[string]any{"mobilesdk_app_id": "1:123456789:android:abc123", "android_client_info": map[string]any{"package_name": packageName}},
			"api_key":     []any{map[string]any{"current_key": "demo-api-key"}},
		}},
	})
	require.NoError(t, err)
	return data
}

type memoryStore struct {
	mu      sync.Mutex
	state   push.State
	account []byte
	saves   int
	loadErr error
	readErr error
}

func (m *memoryStore) Load(context.Context) (push.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loadErr != nil {
		return push.State{}, m.loadErr
	}
	state := m.state
	state.Registrations = slices.Clone(m.state.Registrations)
	return state, nil
}

func (m *memoryStore) Save(_ context.Context, state push.State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
	m.state.Registrations = slices.Clone(state.Registrations)
	m.saves++
	return nil
}

func (m *memoryStore) ReadServiceAccount(context.Context) (domain.ServiceAccount, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readErr != nil {
		return domain.ServiceAccount{}, false, m.readErr
	}
	if m.account == nil {
		return domain.ServiceAccount{}, false, nil
	}
	account, err := domain.ParseServiceAccount(m.account)
	return account, err == nil, err
}

func (m *memoryStore) WriteServiceAccount(_ context.Context, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.account = bytes.Clone(data)
	return nil
}

type fakeFiles struct {
	contents map[string][]byte
	limit    int
}

func (f *fakeFiles) ReadPicked(_ context.Context, path string, limit int) ([]byte, error) {
	f.limit = limit
	data, found := f.contents[path]
	if !found {
		return nil, push.ErrFileUnreadable
	}
	return data, nil
}

func (r *rig) pick(path string, data []byte) string {
	if r.files.contents == nil {
		r.files.contents = map[string][]byte{}
	}
	r.files.contents[path] = data
	return path
}

type fakeSender struct {
	mu   sync.Mutex
	sent []domain.PushMessage
	fail map[string]error
}

func (f *fakeSender) Send(_ context.Context, m domain.PushMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail[m.Token]; err != nil {
		return err
	}
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeSender) mend() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = map[string]error{}
}

func (f *fakeSender) messages() []domain.PushMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

type rig struct {
	t       *testing.T
	store   *memoryStore
	files   *fakeFiles
	sender  *fakeSender
	logs    *bytes.Buffer
	needs   []domain.Need
	looks   int
	prefs   domain.NotifyPrefs
	paired  []domain.PairedPhone
	pairErr error
	now     time.Time
	service *push.Service
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, store: &memoryStore{}, files: &fakeFiles{}, sender: &fakeSender{fail: map[string]error{}}, logs: &bytes.Buffer{}, now: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}
	r.paired = []domain.PairedPhone{{Fingerprint: "SHA256:phone-a"}, {Fingerprint: "SHA256:phone-b"}}
	r.service = push.New(push.Deps{
		Needs:  func(context.Context) ([]domain.Need, error) { r.looks++; return slices.Clone(r.needs), nil },
		Prefs:  prefsFunc(func() domain.NotifyPrefs { return r.prefs }),
		Paired: pairedFunc(func() ([]domain.PairedPhone, error) { return r.paired, r.pairErr }),
		Store:  r.store,
		Files:  r.files,
		Sender: r.sender,
		Now:    func() time.Time { return r.now },
		After:  time.After,
		Log:    slog.New(slog.NewTextHandler(r.logs, nil)),
	})
	return r
}

type prefsFunc func() domain.NotifyPrefs

func (f prefsFunc) Get(context.Context) (domain.NotifyPrefs, error) { return f(), nil }

type pairedFunc func() ([]domain.PairedPhone, error)

func (f pairedFunc) Paired(context.Context) ([]domain.PairedPhone, error) { return f() }

func (r *rig) ready(registrations ...push.Registration) {
	r.t.Helper()
	ctx := r.t.Context()
	require.NoError(r.t, r.service.SetServiceAccount(ctx, serviceAccountJSON(r.t, "demo-project")))
	require.NoError(r.t, r.service.SetSettings(ctx, googleServicesJSON(r.t, "demo-project", demoPackage)))
	require.NoError(r.t, r.service.SetEnabled(ctx, true))
	for _, registration := range registrations {
		require.NoError(r.t, r.service.Register(ctx, registration))
	}
}

func (r *rig) look() { r.service.Look(r.t.Context()) }

func (r *rig) registrations() []push.Registration {
	state, err := r.store.Load(r.t.Context())
	require.NoError(r.t, err)
	return state.Registrations
}

var (
	phoneA = push.Registration{Token: "token-a", Remote: "remote-1", Phone: "SHA256:phone-a"}
	phoneB = push.Registration{Token: "token-b", Remote: "remote-2", Phone: "SHA256:phone-b"}
	aNeed  = domain.Need{Key: "ask:1", Kind: domain.NeedAsk, Detail: "Dinesh asks which store the cache should use.", Href: "#/questions/1"}
)

func TestRun_SendsOneMessagePerPairedRegisteredPhoneForANewNeed(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA, phoneB)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()
	r.look()

	messages := r.sender.messages()
	require.Len(t, messages, 2, "one per phone, and the same need is not sent twice")
	require.ElementsMatch(t, []domain.PushMessage{
		{Token: "token-a", Title: "A question for you", Body: "Dinesh asks which store the cache should use.", Href: "#/questions/1", Remote: "remote-1"},
		{Token: "token-b", Title: "A question for you", Body: "Dinesh asks which store the cache should use.", Href: "#/questions/1", Remote: "remote-2"},
	}, messages)
}

func TestRun_DoesNothingWhileDisabledOrWithoutAKey(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	require.NoError(t, r.service.Register(ctx, phoneA))
	r.needs = []domain.Need{aNeed}
	r.look()
	require.Zero(t, r.looks, "the needs are not even read while the push is off")

	r.ready()
	r.look()
	require.Equal(t, 1, r.looks)
	r.store.account = nil
	r.look()
	require.Equal(t, 1, r.looks, "nor while the key file is gone")

	require.NoError(t, r.store.WriteServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	r.look()
	require.Equal(t, 2, r.looks)
	require.Empty(t, r.sender.messages(), "what waited while the push could not send is not announced when it can")

	require.NoError(t, r.service.SetEnabled(ctx, false))
	r.needs = append(r.needs, domain.Need{Key: "ask:2", Kind: domain.NeedAsk, Detail: "Another.", Href: "#/questions/2"})
	r.look()
	require.NoError(t, r.service.SetEnabled(ctx, true))
	r.look()
	require.Empty(t, r.sender.messages(), "the push that was off primes again when it is switched back on")
}

func TestRun_DoesNothingWithoutARegistration(t *testing.T) {
	r := newRig(t)
	r.ready()

	r.look()

	require.Zero(t, r.looks)
}

func TestRun_TheFirstLookPrimesAndSendsNothing(t *testing.T) {
	r := newRig(t)
	r.needs = []domain.Need{aNeed}
	r.ready(phoneA)

	r.look()
	r.look()

	require.Empty(t, r.sender.messages())
}

func TestRun_QuietHoursHoldANoticeUntilTheyEnd(t *testing.T) {
	r := newRig(t)
	prefs, err := domain.NewNotifyPrefs(nil, "22:00-07:00")
	require.NoError(t, err)
	r.prefs = prefs
	r.now = time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	r.ready(phoneA)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()
	r.now = r.now.Add(3 * time.Hour)
	r.look()
	require.Empty(t, r.sender.messages())

	r.now = time.Date(2026, 12, 22, 7, 0, 5, 0, time.UTC)
	r.look()
	require.Len(t, r.sender.messages(), 1)
}

func TestRun_SkipsAKindTheOwnerSwitchedOff(t *testing.T) {
	r := newRig(t)
	prefs, err := domain.NewNotifyPrefs([]string{"done"}, "")
	require.NoError(t, err)
	r.prefs = prefs
	r.ready(phoneA)
	r.look()

	r.needs = []domain.Need{{Key: "done:g1", Kind: domain.NeedDone, Detail: "Ship it was pushed.", Href: "#/goals/g1"}}
	r.look()
	require.Empty(t, r.sender.messages())

	r.needs = append(r.needs, aNeed)
	r.look()
	require.Len(t, r.sender.messages(), 1)
	require.Equal(t, "A question for you", r.sender.messages()[0].Title)
}

func TestRun_AGoalUpdateIsPushedWithItsOwnTitle(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA)
	r.look()

	r.needs = []domain.Need{{Key: "done:g1", Kind: domain.NeedDone, Detail: "Ship it was pushed.", Href: "#/goals/g1"}}
	r.look()

	require.Equal(t, []domain.PushMessage{{Token: "token-a", Title: "Goal update", Body: "Ship it was pushed.", Href: "#/goals/g1", Remote: "remote-1"}}, r.sender.messages())
}

func TestRun_DropsATokenTheSenderReportsGone(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = fmt.Errorf("send: %w", domain.ErrPushTokenGone)
	r.ready(phoneA, phoneB)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()

	require.Equal(t, []string{"token-b"}, tokensOf(r.registrations()))
	require.Len(t, r.sender.messages(), 1)
}

func TestRun_ASingleRegisteredPhoneWhoseTokenIsUnregisteredIsDroppedAndNotTriedAgain(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = fmt.Errorf("send: %w", domain.ErrPushTokenUnregistered)
	r.ready(phoneA)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()
	r.look()

	require.Empty(t, r.registrations())
	require.Empty(t, r.sender.messages())
	require.NotContains(t, r.logs.String(), "level=WARN")
}

func TestRun_ASingleRegisteredPhoneWhoseTokenIsABareNotFoundIsKept(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = domain.ErrPushTokenGone
	r.ready(phoneA)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()

	require.Equal(t, []string{"token-a"}, tokensOf(r.registrations()))
}

func TestRun_KeepsEveryTokenWhenEverySendOfAPassReportsGone(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = domain.ErrPushTokenGone
	r.sender.fail["token-b"] = domain.ErrPushTokenGone
	r.ready(phoneA, phoneB)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()

	require.Equal(t, []string{"token-a", "token-b"}, tokensOf(r.registrations()), "a wrong Firebase project must not wipe the phones")
	require.Contains(t, r.logs.String(), "level=WARN")
	require.NotContains(t, r.logs.String(), "token-a")
	require.NotContains(t, r.logs.String(), "token-b")
}

func TestRun_AFailedSendIsLoggedWithoutTheTokenOrTheTextAndDoesNotStopTheOthers(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = errors.New("fcm: send failed with status 500 (INTERNAL)")
	r.ready(phoneA, phoneB)
	r.look()

	r.needs = []domain.Need{aNeed}
	r.look()

	require.Len(t, r.sender.messages(), 1)
	require.Equal(t, []string{"token-a", "token-b"}, tokensOf(r.registrations()), "a failure that is not a gone token drops nothing")
	logged := r.logs.String()
	require.Contains(t, logged, "status 500")
	require.NotContains(t, logged, "token-a")
	require.NotContains(t, logged, "Dinesh")
}

func TestRun_AnUnreadablePushFileForOnePassDoesNotMakeTheNextPassForgetWhatItSaw(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.store.loadErr = errors.New("too many open files")

	r.look()
	r.store.loadErr = nil
	r.look()

	require.Len(t, r.sender.messages(), 1, "the need is announced, not taken for one that was already there")
}

func TestRun_APairedPhoneListThatCannotBeReadKeepsTheNeedForTheNextPass(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.pairErr = errors.New("permission denied")

	r.look()
	require.Empty(t, r.sender.messages())
	r.pairErr = nil
	r.look()

	require.Len(t, r.sender.messages(), 1)
}

func TestRun_ANoticeEveryPhoneRefusedIsTriedAgainOnTheNextPass(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = errors.New("fcm: send failed with status 500 (INTERNAL)")
	r.ready(phoneA)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.look()
	require.Empty(t, r.sender.messages())

	r.sender.mend()
	r.look()
	r.look()

	require.Len(t, r.sender.messages(), 1, "delivered once it can be, and not again")
}

func TestRun_AFailingRetryLoopLogsTheFailureOnce(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = errors.New("fcm: send failed with status 500 (INTERNAL)")
	r.ready(phoneA)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.look()
	for range 20 {
		r.now = r.now.Add(3 * time.Second)
		r.look()
	}

	require.Equal(t, 1, strings.Count(r.logs.String(), "push: a message could not be sent"))
}

func TestRun_ANoticeSomePhonesGotIsNotSentAgain(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = errors.New("fcm: send failed with status 500 (INTERNAL)")
	r.ready(phoneA, phoneB)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.look()

	r.sender.mend()
	r.look()

	messages := r.sender.messages()
	require.Len(t, messages, 1)
	require.Equal(t, "token-b", messages[0].Token)
}

func TestRun_ANoticeNoPhoneTookForTenMinutesIsGivenUp(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-a"] = errors.New("fcm: send failed with status 500 (INTERNAL)")
	r.ready(phoneA)
	r.look()
	r.needs = []domain.Need{aNeed}
	r.look()

	r.sender.mend()
	r.now = r.now.Add(11 * time.Minute)
	r.look()

	require.Empty(t, r.sender.messages())
}

func TestRegister_TheNewestRemoteForATokenWins(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA)
	r.look()
	require.NoError(t, r.service.Register(t.Context(), push.Registration{Token: "token-a", Remote: "remote-lan", Phone: "SHA256:phone-a"}))
	r.now = r.now.Add(time.Minute)
	require.NoError(t, r.service.Register(t.Context(), push.Registration{Token: "token-a", Remote: "remote-tailscale", Phone: "SHA256:phone-a"}))

	r.needs = []domain.Need{aNeed}
	r.look()

	registrations := r.registrations()
	require.Len(t, registrations, 1)
	require.Equal(t, "remote-tailscale", registrations[0].Remote)
	require.Equal(t, r.now, registrations[0].At)
	messages := r.sender.messages()
	require.Len(t, messages, 1, "one phone saved twice buzzes once")
	require.Equal(t, "remote-tailscale", messages[0].Remote)
}

func TestRegister_KeepsTheSixteenNewest(t *testing.T) {
	r := newRig(t)
	for i := range 18 {
		r.now = r.now.Add(time.Second)
		require.NoError(t, r.service.Register(t.Context(), push.Registration{Token: fmt.Sprintf("token-%02d", i), Remote: "r", Phone: fmt.Sprintf("SHA256:phone-%02d", i)}))
	}

	registrations := r.registrations()

	require.Len(t, registrations, 16)
	require.Equal(t, "token-02", registrations[0].Token)
	require.Equal(t, "token-17", registrations[15].Token)
}

func TestRegister_ANewTokenOfThePhoneReplacesItsOldOne(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA, phoneB)
	r.look()
	require.NoError(t, r.service.Register(t.Context(), push.Registration{Token: "token-a2", Remote: "remote-1", Phone: "SHA256:phone-a"}))

	r.needs = []domain.Need{aNeed}
	r.look()

	require.Equal(t, []string{"token-b", "token-a2"}, tokensOf(r.registrations()))
	require.Len(t, r.sender.messages(), 2, "a phone has one token at a time, so it buzzes once")
}

func TestRegister_RefusesWhatCannotBeATokenOrAPhone(t *testing.T) {
	r := newRig(t)
	for name, registration := range map[string]push.Registration{
		"no token":     {Remote: "r", Phone: "SHA256:phone-a"},
		"no phone":     {Token: "t", Remote: "r"},
		"no remote":    {Token: "t", Phone: "SHA256:phone-a"},
		"huge token":   {Token: strings.Repeat("t", 5000), Remote: "r", Phone: "SHA256:phone-a"},
		"huge remote":  {Token: "t", Remote: strings.Repeat("r", 500), Phone: "SHA256:phone-a"},
		"control char": {Token: "t\x00", Remote: "r", Phone: "SHA256:phone-a"},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, r.service.Register(t.Context(), registration), domain.ErrInvalid)
		})
	}
	require.Empty(t, r.registrations())
}

func TestRun_IgnoresATokenWhosePhoneIsNoLongerPaired(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA, phoneB)
	r.look()
	r.paired = []domain.PairedPhone{{Fingerprint: "SHA256:phone-b"}}

	r.needs = []domain.Need{aNeed}
	r.look()

	messages := r.sender.messages()
	require.Len(t, messages, 1)
	require.Equal(t, "token-b", messages[0].Token)
	require.Len(t, r.registrations(), 2, "the stored token stays, it is only not used")
}

func TestSetServiceAccount_WhilePushIsOnRefusesAKeyOfAnotherProjectThanTheSettings(t *testing.T) {
	r := newRig(t)
	r.ready()
	before := bytes.Clone(r.store.account)

	err := r.service.SetServiceAccount(t.Context(), serviceAccountJSON(t, "another-project"))

	var refused *domain.ConflictError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "The key is for the project another-project, the app settings are for demo-project.", refused.Reason)
	require.Equal(t, before, r.store.account)
}

func TestSetSettings_WhilePushIsOnRefusesSettingsOfAnotherProjectThanTheKey(t *testing.T) {
	r := newRig(t)
	r.ready()

	err := r.service.SetSettings(t.Context(), googleServicesJSON(t, "another-project", demoPackage))

	var refused *domain.ConflictError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "The app settings are for the project another-project, the key is for demo-project.", refused.Reason)
	state, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, "demo-project", state.Settings.ProjectID)
}

func TestSetFiles_WhilePushIsOffEitherFileMayMoveToAnotherProjectAndTheSwitchIsCheckedAtTurningOn(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	require.NoError(t, r.service.SetSettings(ctx, googleServicesJSON(t, "demo-project", demoPackage)))

	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "another-project")))
	var refused *domain.ConflictError
	require.ErrorAs(t, r.service.SetEnabled(ctx, true), &refused)
	require.Equal(t, "The key is for the project another-project, the app settings are for demo-project.", refused.Reason)

	require.NoError(t, r.service.SetSettings(ctx, googleServicesJSON(t, "another-project", demoPackage)))
	require.NoError(t, r.service.SetEnabled(ctx, true))
	snapshot, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, "another-project", snapshot.ProjectID)
}

func TestSetEnabled_IsRefusedUntilBothFilesAreThere(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	var refused *domain.ConflictError

	require.ErrorAs(t, r.service.SetEnabled(ctx, true), &refused)
	require.Equal(t, "Add the service account key and the app settings first.", refused.Reason)
	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	require.ErrorAs(t, r.service.SetEnabled(ctx, true), &refused)
	require.Equal(t, "Add the service account key and the app settings first.", refused.Reason)
	require.NoError(t, r.service.SetSettings(ctx, googleServicesJSON(t, "demo-project", demoPackage)))
	require.NoError(t, r.service.SetEnabled(ctx, true))
	require.NoError(t, r.service.SetEnabled(ctx, false), "turning it off never needs anything")
}

func TestSetEnabled_AKeyThatCannotBeReadIsAnErrorNotAMissingKey(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	require.NoError(t, r.service.SetSettings(ctx, googleServicesJSON(t, "demo-project", demoPackage)))
	r.store.readErr = errors.New("too many open files")

	err := r.service.SetEnabled(ctx, true)

	require.Error(t, err)
	var refused *domain.ConflictError
	require.NotErrorAs(t, err, &refused)
}

func TestSetSettings_AKeyThatCannotBeReadIsAnErrorAndTheMatchIsNotSkipped(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.store.readErr = errors.New("too many open files")

	err := r.service.SetSettings(t.Context(), googleServicesJSON(t, "another-project", demoPackage))

	require.Error(t, err)
	var refused *domain.ConflictError
	require.NotErrorAs(t, err, &refused)
	r.store.readErr = nil
	state, loadErr := r.store.Load(t.Context())
	require.NoError(t, loadErr)
	require.Equal(t, "demo-project", state.Settings.ProjectID)
}

func TestSetSettings_RefusesAFileOfAnotherAppAndSaysSoInOneSentence(t *testing.T) {
	r := newRig(t)

	err := r.service.SetSettings(t.Context(), googleServicesJSON(t, "demo-project", "com.example.other"))

	var refused *domain.ConflictError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "That is not a google-services.json file for the app com.bionislabs.scvmobile.", refused.Reason)
	require.NotContains(t, refused.Reason, "demo-api-key")
}

func TestSetServiceAccount_RefusesWhatIsNotAKeyAndChangesNothing(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	before := bytes.Clone(r.store.account)

	for name, data := range map[string][]byte{
		"not json": []byte("hello"),
		"empty":    nil,
		"too big":  append(serviceAccountJSON(t, "demo-project"), bytes.Repeat([]byte(" "), 65<<10)...),
	} {
		t.Run(name, func(t *testing.T) {
			var refused *domain.ConflictError
			require.ErrorAs(t, r.service.SetServiceAccount(ctx, data), &refused)
			require.NotContains(t, refused.Reason, "BEGIN")
			require.True(t, strings.HasSuffix(refused.Reason, "."))
		})
	}
	require.Equal(t, before, r.store.account)
}

func TestSnapshot_NeverCarriesThePrivateKey(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA, phoneB, push.Registration{Token: "token-gone", Remote: "r", Phone: "SHA256:nobody"})

	snapshot, err := r.service.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, push.Snapshot{
		Enabled: true, ProjectID: "demo-project", HasKey: true, Phones: 2,
		Settings: &domain.FirebaseSettings{ProjectID: "demo-project", AppID: "1:123456789:android:abc123", APIKey: "demo-api-key", SenderID: "123456789"},
	}, snapshot)
	encoded, err := json.Marshal(snapshot)
	require.NoError(t, err)
	for _, shown := range []string{string(encoded), fmt.Sprintf("%+v", snapshot), fmt.Sprintf("%#v", snapshot)} {
		require.NotContains(t, shown, "BEGIN")
		require.NotContains(t, shown, "PRIVATE")
	}
	require.NotContains(t, r.logs.String(), "BEGIN")
}

func TestSnapshot_CountsEachPairedPhoneOnce(t *testing.T) {
	r := newRig(t)
	r.ready(phoneA)
	require.NoError(t, r.store.Save(t.Context(), push.State{Enabled: true, Registrations: []push.Registration{phoneA, {Token: "token-a2", Remote: "r", Phone: "SHA256:phone-a"}, phoneB}}))

	snapshot, err := r.service.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, 2, snapshot.Phones)
}

func TestSnapshot_HandsTheSettingsOutOnlyWhileEnabledAndConfigured(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	r.ready()
	r.store.account = nil

	noKey, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.Nil(t, noKey.Settings, "no key, so nothing can send")
	require.False(t, noKey.HasKey)
	require.Equal(t, "demo-project", noKey.ProjectID)

	require.NoError(t, r.store.WriteServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	require.NoError(t, r.service.SetEnabled(ctx, false))
	off, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.Nil(t, off.Settings)
	require.True(t, off.HasKey)

	empty, err := newRig(t).service.Snapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, push.Snapshot{}, empty)
}

func TestTest_SendsOneTestPushToEveryValidRegistration(t *testing.T) {
	r := newRig(t)
	r.sender.fail["token-b"] = errors.New("fcm: send failed with status 500")
	r.ready(phoneA, phoneB, push.Registration{Token: "token-c", Remote: "r", Phone: "SHA256:nobody"})

	sent, err := r.service.Test(t.Context())

	require.NoError(t, err)
	require.Equal(t, 1, sent)
	require.Equal(t, []domain.PushMessage{{Token: "token-a", Title: "Test push", Body: "Push to phone works.", Remote: "remote-1"}}, r.sender.messages())
}

func TestTest_AnswersInASentenceWhenTheCallCannotWork(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	require.NoError(t, r.service.Register(ctx, phoneA))

	_, err := r.service.Test(ctx)
	var refused *domain.ConflictError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "Push to phone is off.", refused.Reason)

	r.ready()
	r.store.account = nil
	_, err = r.service.Test(ctx)
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "Add the service account key and the app settings first.", refused.Reason)
	require.Empty(t, r.sender.messages())
}

func TestTest_NamesTheClassOfTheFailureWhenNothingWasSent(t *testing.T) {
	for name, c := range map[string]struct {
		fail error
		want string
		kept int
	}{
		"key rejected": {fmt.Errorf("fcm: token request failed: %w", domain.ErrPushKeyRejected), "Firebase rejected the service account key.", 1},
		"unreachable":  {fmt.Errorf("fcm: send request: %w", domain.ErrPushUnreachable), "Firebase could not be reached.", 1},
		"other":        {errors.New("fcm: send failed with status 500 (INTERNAL)"), "Firebase did not accept the push, the engine log says why.", 1},
		"gone":         {domain.ErrPushTokenGone, "Firebase does not know this phone, check that the app settings and the key are from the same project.", 1},
		"mismatch":     {fmt.Errorf("fcm: send failed with status 403: %w", domain.ErrPushSenderMismatch), "Restart the phone app so it uses the new project.", 1},
		"unregistered": {domain.ErrPushTokenUnregistered, "The phone's push token expired, open the phone app so it registers again.", 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.sender.fail["token-a"] = c.fail
			r.ready(phoneA)

			sent, err := r.service.Test(t.Context())

			var refused *domain.ConflictError
			require.ErrorAs(t, err, &refused)
			require.Equal(t, c.want, refused.Reason)
			require.Zero(t, sent)
			require.Len(t, r.registrations(), c.kept)
		})
	}
}

func TestTest_WithNoPairedPhoneAnswersNothingSentWithoutAnError(t *testing.T) {
	r := newRig(t)
	r.ready(push.Registration{Token: "token-x", Remote: "r", Phone: "SHA256:nobody"})

	sent, err := r.service.Test(t.Context())

	require.NoError(t, err)
	require.Zero(t, sent)
}

func TestRun_StopsWhenItsContextEnds(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { r.service.Run(ctx); close(done) }()

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func tokensOf(registrations []push.Registration) []string {
	var tokens []string
	for _, registration := range registrations {
		tokens = append(tokens, registration.Token)
	}
	return tokens
}

func TestSetServiceAccountFile_ReadsTheChosenFileAndSavesItLikeTheTextWould(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()

	require.NoError(t, r.service.SetServiceAccountFile(ctx, r.pick("/picked/key.json", serviceAccountJSON(t, "demo-project"))))

	snapshot, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.True(t, snapshot.HasKey)
	require.Equal(t, "demo-project", snapshot.ProjectID)
	require.Equal(t, push.MaxServiceAccountBytes+1, r.files.limit)
}

func TestSetSettingsFile_ReadsTheChosenFileAndSavesItLikeTheTextWould(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()

	require.NoError(t, r.service.SetServiceAccount(ctx, serviceAccountJSON(t, "demo-project")))
	require.NoError(t, r.service.SetSettingsFile(ctx, r.pick("/picked/google-services.json", googleServicesJSON(t, "demo-project", demoPackage))))
	require.NoError(t, r.service.SetEnabled(ctx, true))

	snapshot, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.NotNil(t, snapshot.Settings)
	require.Equal(t, "demo-project", snapshot.Settings.ProjectID)
}

func TestFileSetters_AFileThatCannotBeReadIsOneSentenceAndChangesNothing(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()

	for name, set := range map[string]func(string) error{
		"key":      func(path string) error { return r.service.SetServiceAccountFile(ctx, path) },
		"settings": func(path string) error { return r.service.SetSettingsFile(ctx, path) },
	} {
		t.Run(name, func(t *testing.T) {
			var refused *domain.ConflictError
			require.ErrorAs(t, set("/picked/gone.json"), &refused)
			require.Equal(t, "That file could not be read.", refused.Reason)
		})
	}
	snapshot, err := r.service.Snapshot(ctx)
	require.NoError(t, err)
	require.False(t, snapshot.HasKey)
	require.Nil(t, snapshot.Settings)
}

func TestFileSetters_AFileOverTheLimitIsRefusedAsTooBig(t *testing.T) {
	r := newRig(t)
	big := bytes.Repeat([]byte("x"), push.MaxServiceAccountBytes+1)

	var refused *domain.ConflictError
	require.ErrorAs(t, r.service.SetServiceAccountFile(t.Context(), r.pick("/picked/big.json", big)), &refused)
	require.Equal(t, "That file is too big to be a Firebase service account key.", refused.Reason)
}
