package fcm_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/v2"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/fcm"
)

type fakeGoogle struct {
	mu            sync.Mutex
	key           *rsa.PrivateKey
	tokenCalls    int
	sendCalls     int
	expiresIn     int
	tokenStatus   int
	tokenBody     string
	sendStatus    []int
	sendBody      string
	assertions    []string
	grantTypes    []string
	sendAuth      []string
	sendBodies    []map[string]any
	issuedTokens  int
	token         *httptest.Server
	send          *httptest.Server
	privateKeyPEM string
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	g := &fakeGoogle{key: key, expiresIn: 3600, tokenStatus: http.StatusOK, privateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))}
	g.token = httptest.NewServer(http.HandlerFunc(g.serveToken))
	g.send = httptest.NewServer(http.HandlerFunc(g.serveSend))
	t.Cleanup(g.token.Close)
	t.Cleanup(g.send.Close)
	return g
}

func (g *fakeGoogle) serveToken(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokenCalls++
	_ = r.ParseForm()
	g.grantTypes = append(g.grantTypes, r.PostForm.Get("grant_type"))
	g.assertions = append(g.assertions, r.PostForm.Get("assertion"))
	if g.tokenStatus != http.StatusOK {
		w.WriteHeader(g.tokenStatus)
		_, _ = io.WriteString(w, g.tokenBody)
		return
	}
	g.issuedTokens++
	w.Header().Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]any{"access_token": "access-" + string(rune('0'+g.issuedTokens)), "expires_in": g.expiresIn, "token_type": "Bearer"})
	_, _ = w.Write(body)
}

func (g *fakeGoogle) serveSend(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sendCalls++
	g.sendAuth = append(g.sendAuth, r.Header.Get("Authorization"))
	var body map[string]any
	data, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(data, &body)
	g.sendBodies = append(g.sendBodies, body)
	status := http.StatusOK
	if g.sendCalls <= len(g.sendStatus) {
		status = g.sendStatus[g.sendCalls-1]
	}
	w.WriteHeader(status)
	if status == http.StatusOK {
		_, _ = io.WriteString(w, `{"name":"projects/demo-project/messages/1"}`)
		return
	}
	_, _ = io.WriteString(w, g.sendBody)
}

func (g *fakeGoogle) sender() *fcm.Sender {
	account := domain.ServiceAccount{ProjectID: "demo-project", ClientEmail: "pusher@demo-project.iam.example.test", PrivateKey: domain.NewSecret(g.privateKeyPEM)}
	return fcm.New(account, g.send.Client(), fcm.Endpoints{Token: g.token.URL, Send: g.send.URL})
}

var demoMessage = domain.PushMessage{Token: "device-token", Title: "Approval", Body: "A card is waiting", Href: "#/inbox", Remote: "remote-1"}

func TestSender_SendsADataOnlyHighPriorityMessageWithABearerToken(t *testing.T) {
	g := newFakeGoogle(t)

	require.NoError(t, g.sender().Send(context.Background(), demoMessage))

	require.Equal(t, []string{"urn:ietf:params:oauth:grant-type:jwt-bearer"}, g.grantTypes)
	require.Equal(t, []string{"Bearer access-1"}, g.sendAuth)
	message := g.sendBodies[0]["message"].(map[string]any)
	require.Equal(t, "device-token", message["token"])
	require.Equal(t, map[string]any{"title": "Approval", "body": "A card is waiting", "href": "#/inbox", "remote": "remote-1"}, message["data"])
	require.Equal(t, map[string]any{"priority": "HIGH"}, message["android"])
	require.NotContains(t, message, "notification")
	require.NotContains(t, g.sendBodies[0], "notification")
}

func TestSender_SignsTheGrantWithTheServiceAccountKey(t *testing.T) {
	g := newFakeGoogle(t)
	before := time.Now().Unix()

	require.NoError(t, g.sender().Send(context.Background(), demoMessage))

	parts := strings.Split(g.assertions[0], ".")
	require.Len(t, parts, 3)
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	require.JSONEq(t, `{"alg":"RS256","typ":"JWT"}`, string(header))
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Iss, Scope, Aud string
		Iat, Exp        int64
	}
	require.NoError(t, json.Unmarshal(payload, &claims, json.MatchCaseInsensitiveNames(true)))
	require.Equal(t, "pusher@demo-project.iam.example.test", claims.Iss)
	require.Equal(t, "https://www.googleapis.com/auth/firebase.messaging", claims.Scope)
	require.Equal(t, g.token.URL, claims.Aud)
	require.Equal(t, int64(3600), claims.Exp-claims.Iat)
	require.InDelta(t, before-10, claims.Iat, 2, "the grant is dated 10 seconds back so a fast clock cannot make it start in the future")
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	require.NoError(t, rsa.VerifyPKCS1v15(&g.key.PublicKey, crypto.SHA256, digest[:], signature))
}

func TestSender_ReusesTheAccessTokenUntilItExpires(t *testing.T) {
	g := newFakeGoogle(t)
	sender := g.sender()

	require.NoError(t, sender.Send(context.Background(), demoMessage))
	require.NoError(t, sender.Send(context.Background(), demoMessage))
	require.Equal(t, 1, g.tokenCalls)

	g.expiresIn = 30
	short := g.sender()
	require.NoError(t, short.Send(context.Background(), demoMessage))
	require.NoError(t, short.Send(context.Background(), demoMessage))
	require.Equal(t, 3, g.tokenCalls)
}

func TestSender_MapsUnregisteredToErrTokenUnregistered(t *testing.T) {
	for name, body := range map[string]string{
		"unregistered detail": `{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`,
		"unregistered only":   `{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{"errorCode":"UNREGISTERED"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			g := newFakeGoogle(t)
			g.sendStatus = []int{http.StatusNotFound}
			g.sendBody = body

			err := g.sender().Send(context.Background(), demoMessage)

			require.ErrorIs(t, err, fcm.ErrTokenUnregistered)
			require.NotErrorIs(t, err, fcm.ErrTokenGone)
			require.Equal(t, 1, g.sendCalls)
		})
	}
}

func TestSender_MapsABareNotFoundToTheAmbiguousErrTokenGone(t *testing.T) {
	g := newFakeGoogle(t)
	g.sendStatus = []int{http.StatusNotFound}
	g.sendBody = `{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND"}}`

	err := g.sender().Send(context.Background(), demoMessage)

	require.ErrorIs(t, err, fcm.ErrTokenGone)
	require.NotErrorIs(t, err, fcm.ErrTokenUnregistered)
	require.Equal(t, 1, g.sendCalls)
}

func TestSender_ASenderIdMismatchIsNotAKeyRejection(t *testing.T) {
	for name, body := range map[string]string{
		"error code in a detail": `{"error":{"code":403,"message":"SenderId mismatch","status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"SENDER_ID_MISMATCH"}]}}`,
		"status string":          `{"error":{"code":403,"status":"SENDER_ID_MISMATCH"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			g := newFakeGoogle(t)
			g.sendStatus = []int{http.StatusForbidden}
			g.sendBody = body

			err := g.sender().Send(context.Background(), demoMessage)

			require.ErrorIs(t, err, domain.ErrPushSenderMismatch)
			require.NotErrorIs(t, err, domain.ErrPushKeyRejected)
			require.NotErrorIs(t, err, fcm.ErrTokenGone)
			require.Equal(t, 1, g.sendCalls)
		})
	}
}

func TestSender_ASecondFailureIsAnErrorNotAPanic(t *testing.T) {
	g := newFakeGoogle(t)
	g.sendStatus = []int{http.StatusUnauthorized, http.StatusUnauthorized}
	g.sendBody = `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`

	err := g.sender().Send(context.Background(), demoMessage)

	require.Error(t, err)
	require.NotErrorIs(t, err, fcm.ErrTokenGone)
	require.Equal(t, 2, g.sendCalls)
	require.Equal(t, []string{"Bearer access-1", "Bearer access-2"}, g.sendAuth)
}

func TestSender_AFirstRejectedTokenIsRenewedOnce(t *testing.T) {
	g := newFakeGoogle(t)
	g.sendStatus = []int{http.StatusUnauthorized}

	require.NoError(t, g.sender().Send(context.Background(), demoMessage))

	require.Equal(t, 2, g.tokenCalls)
}

func TestSender_ErrorsNameNeitherTheKeyNorTheTokenNorTheMessage(t *testing.T) {
	t.Run("token request fails", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.tokenStatus = http.StatusBadRequest
		g.tokenBody = `{"error":"invalid_grant","error_description":"Invalid JWT: ` + g.privateKeyPEM + `"}`

		err := g.sender().Send(context.Background(), demoMessage)

		require.Error(t, err)
		require.Zero(t, g.sendCalls)
		requireClean(t, err, g)
	})
	t.Run("send fails", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.sendStatus = []int{http.StatusInternalServerError}
		g.sendBody = `{"error":{"code":500,"status":"INTERNAL","message":"echo A card is waiting device-token access-1"}}`

		err := g.sender().Send(context.Background(), demoMessage)

		require.Error(t, err)
		require.NotErrorIs(t, err, fcm.ErrTokenGone)
		requireClean(t, err, g)
	})
	t.Run("send is refused", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.sendStatus = []int{http.StatusBadRequest}
		g.sendBody = `not json at all, A card is waiting`

		err := g.sender().Send(context.Background(), demoMessage)

		require.Error(t, err)
		requireClean(t, err, g)
	})
	t.Run("the key is not usable", func(t *testing.T) {
		g := newFakeGoogle(t)
		account := domain.ServiceAccount{ProjectID: "demo-project", ClientEmail: "a@b.test", PrivateKey: domain.NewSecret("not a pem")}

		err := fcm.New(account, g.send.Client(), fcm.Endpoints{Token: g.token.URL, Send: g.send.URL}).Send(context.Background(), demoMessage)

		require.Error(t, err)
		require.Zero(t, g.tokenCalls)
	})
}

func requireClean(t *testing.T, err error, g *fakeGoogle) {
	t.Helper()
	text := err.Error()
	for _, secret := range []string{"BEGIN", g.privateKeyPEM, "access-1", "device-token", "A card is waiting", "Approval"} {
		require.NotContains(t, text, secret)
	}
}

func TestSender_NamesTheClassOfAFailureForTheCaller(t *testing.T) {
	t.Run("the grant is refused", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.tokenStatus = http.StatusBadRequest
		g.tokenBody = `{"error":"invalid_grant"}`

		err := g.sender().Send(context.Background(), demoMessage)

		require.ErrorIs(t, err, domain.ErrPushKeyRejected)
		require.NotErrorIs(t, err, domain.ErrPushUnreachable)
	})
	t.Run("the key cannot sign", func(t *testing.T) {
		g := newFakeGoogle(t)
		account := domain.ServiceAccount{ProjectID: "demo-project", ClientEmail: "a@b.test", PrivateKey: domain.NewSecret("not a pem")}

		err := fcm.New(account, g.send.Client(), fcm.Endpoints{Token: g.token.URL, Send: g.send.URL}).Send(context.Background(), demoMessage)

		require.ErrorIs(t, err, domain.ErrPushKeyRejected)
	})
	t.Run("the send is refused as unauthorised twice", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.sendStatus = []int{http.StatusForbidden}
		g.sendBody = `{"error":{"code":403,"status":"PERMISSION_DENIED"}}`

		err := g.sender().Send(context.Background(), demoMessage)

		require.ErrorIs(t, err, domain.ErrPushKeyRejected)
	})
	t.Run("the server cannot be reached", func(t *testing.T) {
		g := newFakeGoogle(t)
		sender := g.sender()
		g.token.Close()

		err := sender.Send(context.Background(), demoMessage)

		require.ErrorIs(t, err, domain.ErrPushUnreachable)
		require.NotErrorIs(t, err, domain.ErrPushKeyRejected)
	})
	t.Run("a server error is neither", func(t *testing.T) {
		g := newFakeGoogle(t)
		g.sendStatus = []int{http.StatusInternalServerError}

		err := g.sender().Send(context.Background(), demoMessage)

		require.Error(t, err)
		require.NotErrorIs(t, err, domain.ErrPushKeyRejected)
		require.NotErrorIs(t, err, domain.ErrPushUnreachable)
	})
}
