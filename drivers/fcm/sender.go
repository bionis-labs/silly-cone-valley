package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	TokenURL    = "https://oauth2.googleapis.com/token"
	scope       = "https://www.googleapis.com/auth/firebase.messaging"
	grantType   = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	grantLife   = time.Hour
	grantSkew   = 10 * time.Second
	renewBefore = time.Minute
	maxReply    = 64 << 10
	callTimeout = 20 * time.Second
)

var (
	ErrTokenGone         = domain.ErrPushTokenGone
	ErrTokenUnregistered = domain.ErrPushTokenUnregistered
)

type classed struct {
	message string
	class   error
}

func (c classed) Error() string { return c.message }

func (c classed) Is(target error) bool { return target == c.class }

func classify(class error, format string, args ...any) error {
	return classed{message: fmt.Sprintf(format, args...), class: class}
}

var statusWord = regexp.MustCompile(`^[A-Za-z_]{1,40}$`)

type Endpoints struct {
	Token string
	Send  string
}

type Sender struct {
	account   domain.ServiceAccount
	client    *http.Client
	endpoints Endpoints

	mu      sync.Mutex
	access  string
	expires time.Time
}

func New(account domain.ServiceAccount, doc *http.Client, endpoints Endpoints) *Sender {
	if doc == nil {
		doc = &http.Client{Timeout: callTimeout}
	}
	if endpoints.Token == "" {
		endpoints.Token = TokenURL
	}
	if endpoints.Send == "" {
		endpoints.Send = "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(account.ProjectID) + "/messages:send"
	}
	return &Sender{account: account, client: doc, endpoints: endpoints}
}

type sendBody struct {
	Message sendMessage `json:"message"`
}

type sendMessage struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data"`
	Android androidConfig     `json:"android"`
}

type androidConfig struct {
	Priority string `json:"priority"`
}

type fcmFailure struct {
	Error struct {
		Status  string `json:"status"`
		Details []struct {
			ErrorCode string `json:"errorCode"`
		} `json:"details"`
	} `json:"error"`
}

func (f fcmFailure) names(code string) bool {
	if f.Error.Status == code {
		return true
	}
	for _, detail := range f.Error.Details {
		if detail.ErrorCode == code {
			return true
		}
	}
	return false
}

func (s *Sender) Send(ctx context.Context, m domain.PushMessage) error {
	payload, err := json.Marshal(sendBody{Message: sendMessage{Token: m.Token, Data: m.Data(), Android: androidConfig{Priority: "HIGH"}}})
	if err != nil {
		return fmt.Errorf("fcm: encode message: %w", err)
	}
	status, err := s.post(ctx, payload)
	if status == http.StatusUnauthorized {
		s.forget()
		status, err = s.post(ctx, payload)
	}
	return err
}

func (s *Sender) post(ctx context.Context, payload []byte) (int, error) {
	access, err := s.accessToken(ctx)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoints.Send, bytes.NewReader(payload))
	if err != nil {
		return 0, fmt.Errorf("fcm: build request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+access)
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return 0, classify(domain.ErrPushUnreachable, "fcm: send request: %v", unwrapURL(err))
	}
	defer response.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(response.Body, maxReply))
	if response.StatusCode == http.StatusOK {
		return response.StatusCode, nil
	}
	var failure fcmFailure
	if json.Unmarshal(reply, &failure) == nil {
		switch {
		case failure.names("UNREGISTERED"):
			return response.StatusCode, ErrTokenUnregistered
		case failure.names("SENDER_ID_MISMATCH"):
			return response.StatusCode, classify(domain.ErrPushSenderMismatch, "fcm: send failed with status %d (SENDER_ID_MISMATCH)", response.StatusCode)
		case failure.names("NOT_FOUND"):
			return response.StatusCode, ErrTokenGone
		}
	}
	class := error(nil)
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		class = domain.ErrPushKeyRejected
	}
	return response.StatusCode, classify(class, "fcm: send failed with status %d%s", response.StatusCode, wordAfter(failure.Error.Status))
}

func wordAfter(word string) string {
	if !statusWord.MatchString(word) {
		return ""
	}
	return " (" + word + ")"
}

func unwrapURL(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

func (s *Sender) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access = ""
}

type grantClaims struct {
	Issuer   string `json:"iss"`
	Scope    string `json:"scope"`
	Audience string `json:"aud"`
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

type grantReply struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	Error       string `json:"error"`
}

func (s *Sender) accessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.access != "" && time.Now().Before(s.expires.Add(-renewBefore)) {
		return s.access, nil
	}
	assertion, err := s.assertion(time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {grantType}, "assertion": {assertion}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("fcm: build token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.client.Do(request)
	if err != nil {
		return "", classify(domain.ErrPushUnreachable, "fcm: token request: %v", unwrapURL(err))
	}
	defer response.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(response.Body, maxReply))
	var granted grantReply
	_ = json.Unmarshal(reply, &granted)
	if response.StatusCode != http.StatusOK || granted.AccessToken == "" {
		return "", classify(domain.ErrPushKeyRejected, "fcm: token request failed with status %d%s", response.StatusCode, wordAfter(granted.Error))
	}
	s.access = granted.AccessToken
	s.expires = time.Now().Add(time.Duration(granted.ExpiresIn) * time.Second)
	return s.access, nil
}

func (s *Sender) assertion(now time.Time) (string, error) {
	key, err := s.account.SigningKey()
	if err != nil {
		return "", classify(domain.ErrPushKeyRejected, "fcm: the service account key cannot sign")
	}
	issued := now.Add(-grantSkew)
	claims, err := json.Marshal(grantClaims{
		Issuer: s.account.ClientEmail, Scope: scope, Audience: s.endpoints.Token,
		IssuedAt: issued.Unix(), Expires: issued.Add(grantLife).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("fcm: encode grant: %w", err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", classify(domain.ErrPushKeyRejected, "fcm: the service account key cannot sign")
	}
	return signed + "." + encode(signature), nil
}
