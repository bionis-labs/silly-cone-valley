package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

type stubChain struct {
	mu      sync.Mutex
	expire  chan time.Time
	inner   audit.Chain
	scan    *audit.Scan
	err     error
	entered chan struct{}
	release chan struct{}
}

func (c *stubChain) ScanChain(ctx context.Context) (audit.Scan, error) {
	c.mu.Lock()
	scan, err, entered, release := c.scan, c.err, c.entered, c.release
	c.mu.Unlock()
	if entered != nil {
		entered <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return audit.Scan{}, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	if err != nil {
		return audit.Scan{}, err
	}
	if scan != nil {
		return *scan, nil
	}
	return c.inner.ScanChain(ctx)
}

func (c *stubChain) Now() time.Time { return time.Now() }

func (c *stubChain) After(time.Duration) <-chan time.Time { return c.expire }

func (c *stubChain) answerWith(scan audit.Scan) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scan = &scan
}

func (c *stubChain) failWith(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

func (c *stubChain) hold() (entered chan struct{}, release chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entered, c.release = make(chan struct{}, 4), make(chan struct{})
	return c.entered, c.release
}

func waitFor[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

type auditShape struct {
	OK          bool      `json:"ok"`
	Events      uint64    `json:"events"`
	FirstBadSeq uint64    `json:"first_bad_seq"`
	Reason      string    `json:"reason"`
	CheckedAt   time.Time `json:"checked_at"`
}

func TestAudit_VerifyTheLogAnswersIntactWithTheEventCountAndTheTime(t *testing.T) {
	h := start(t)
	h.login(t)
	seed := domain.Cast()[:2]
	for _, p := range seed {
		require.NoError(t, h.store.Save(t.Context(), p, p.Created(time.Now())))
	}
	before := time.Now().Add(-time.Second)

	resp := h.send(t, "audit.verify", `{}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[auditShape]](t, resp)
	require.True(t, got.Accepted)
	require.True(t, got.Result.OK)
	require.GreaterOrEqual(t, got.Result.Events, uint64(2))
	require.Zero(t, got.Result.FirstBadSeq)
	require.Empty(t, got.Result.Reason)
	require.True(t, got.Result.CheckedAt.After(before))
}

func TestAudit_VerifyTheLogNamesTheFirstBadEventAndThePlainReason(t *testing.T) {
	for reason, scan := range map[string]audit.Scan{
		"hash_mismatch": {Events: 5200, Break: &audit.Break{Seq: 5201, Reason: audit.HashMismatch}},
		"link_broken":   {Events: 5200, Break: &audit.Break{Seq: 5201, Reason: audit.LinkBroken}},
		"sequence_gap":  {Events: 5200, Break: &audit.Break{Seq: 5201, Reason: audit.SequenceGap}},
	} {
		h := start(t)
		h.login(t)
		h.chain.answerWith(scan)

		resp := h.send(t, "audit.verify", `{}`)

		require.Equal(t, http.StatusOK, resp.StatusCode, reason)
		got := decode[commandResult[auditShape]](t, resp).Result
		require.False(t, got.OK, reason)
		require.EqualValues(t, 5200, got.Events, reason)
		require.EqualValues(t, 5201, got.FirstBadSeq, reason)
		require.Equal(t, reason, got.Reason)
	}
}

func TestAudit_VerifyTheLogNeedsASessionAndTheClientChecks(t *testing.T) {
	h := start(t)
	body := `{"type":"audit.verify","payload":{}}`

	require.Equal(t, http.StatusUnauthorized, h.command(t, "k1", body).StatusCode)

	h.login(t)
	noClient := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "Idempotency-Key": "k2", "Content-Type": "application/json"})
	require.Equal(t, http.StatusForbidden, noClient.StatusCode)
	foreign := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k3", "Content-Type": "application/json"})
	require.Equal(t, http.StatusForbidden, foreign.StatusCode)
	require.Equal(t, http.StatusOK, h.command(t, "k4", body).StatusCode)
}

func TestAudit_VerifyTheLogRefusesAPayloadItDoesNotKnow(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "audit.verify", `{"from":1}`)

	require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest))
}

func TestAudit_ASecondCallWhileOneRunsIsBusyAndTheFirstStillAnswers(t *testing.T) {
	h := start(t)
	h.login(t)
	entered, release := h.chain.hold()
	first := make(chan *http.Response, 1)
	go func() { first <- h.send(t, "audit.verify", `{}`) }()
	waitFor(t, entered)

	second := h.send(t, "audit.verify", `{}`)

	require.Equal(t, "audit_busy", h.code(t, second, http.StatusConflict))
	close(release)
	require.Equal(t, http.StatusOK, (waitFor(t, first)).StatusCode)
	h.chain.mu.Lock()
	h.chain.entered, h.chain.release = nil, nil
	h.chain.mu.Unlock()
	require.Equal(t, http.StatusOK, h.send(t, "audit.verify", `{}`).StatusCode, "a finished check frees the next one")
}

func TestAudit_AStoreFailureIsAnInternalErrorThatLeaksNothingAndTheNextCallWorks(t *testing.T) {
	h := start(t)
	h.login(t)
	h.chain.failWith(errors.New("database disk image is malformed at /Users/u/secret/scv.db"))

	resp := h.send(t, "audit.verify", `{}`)

	require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	got := decode[failure](t, resp)
	require.Equal(t, "internal", got.Error.Code)
	require.NotContains(t, got.Error.Message, "malformed")
	require.NotContains(t, got.Error.Message, "/Users")

	h.chain.failWith(nil)
	require.Equal(t, http.StatusOK, h.send(t, "audit.verify", `{}`).StatusCode)
}

func TestAudit_ARepeatedKeyReplaysTheStoredAnswerAndDoesNotScanAgain(t *testing.T) {
	h := start(t)
	h.login(t)
	body := `{"type":"audit.verify","payload":{}}`
	h.chain.answerWith(audit.Scan{Events: 3})

	first := h.command(t, "same-key", body)
	h.chain.answerWith(audit.Scan{Events: 4})
	second := h.command(t, "same-key", body)

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
	require.EqualValues(t, 3, decode[commandResult[auditShape]](t, second).Result.Events)
}

func TestAudit_TheCommandIsAdvertisedAsACapability(t *testing.T) {
	h := start(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, got["capabilities"], "audit.verify")
}

func TestAudit_AClientThatLeavesEndsTheScanAndFreesTheNextCheck(t *testing.T) {
	h := start(t)
	h.login(t)
	entered, _ := h.chain.hold()
	ctx, leave := context.WithCancel(t.Context())
	body := `{"type":"audit.verify","payload":{}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+"/api/v1/commands", strings.NewReader(body))
	require.NoError(t, err)
	for k, v := range map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "leaves", "Content-Type": "application/json"} {
		req.Header.Set(k, v)
	}
	gone := make(chan error, 1)
	go func() {
		resp, err := h.client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		gone <- err
	}()
	waitFor(t, entered)

	leave()

	require.Error(t, waitFor(t, gone))
	h.chain.mu.Lock()
	h.chain.entered, h.chain.release = nil, nil
	h.chain.mu.Unlock()
	eventually.Until(t, func() bool { return h.send(t, "audit.verify", `{}`).StatusCode == http.StatusOK }, 3*time.Second, 20*time.Millisecond)
}

func TestAudit_AScanThatRunsPastItsLimitIsStoppedAndSaysSoWithoutALeak(t *testing.T) {
	h := start(t)
	h.login(t)
	entered, _ := h.chain.hold()
	stopped := make(chan *http.Response, 1)
	go func() { stopped <- h.send(t, "audit.verify", `{}`) }()
	waitFor(t, entered)

	close(h.chain.expire)

	resp := waitFor(t, stopped)
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	got := decode[failure](t, resp)
	require.Equal(t, "audit_stopped", got.Error.Code)
	require.NotContains(t, got.Error.Message, "context")
}
