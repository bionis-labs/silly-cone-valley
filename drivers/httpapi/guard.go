package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"sync"
)

const (
	sessionCookie   = "scv_s"
	clientHeader    = "X-SCV-Client"
	maxSessions     = 64
	maxTokenBody    = 1 << 10
	contentSecurity = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
)

type sessions struct {
	mu    sync.Mutex
	ids   map[string]struct{}
	order []string
}

func newSessions() *sessions { return &sessions{ids: map[string]struct{}{}} }

func (s *sessions) open() (string, bool) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", false
	}
	id := hex.EncodeToString(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.order) >= maxSessions {
		delete(s.ids, s.order[0])
		s.order = s.order[1:]
	}
	s.ids[id] = struct{}{}
	s.order = append(s.order, id)
	return id, true
}

func (s *sessions) valid(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.ids[id]
	return ok
}

func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hosts[r.Host] {
			s.problem(w, http.StatusForbidden, "forbidden", "unexpected host")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurity)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || !s.sessions.valid(cookie.Value) {
			s.problem(w, http.StatusUnauthorized, "unauthenticated", "open the app again to start a session")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.origins[r.Header.Get("Origin")] || r.Header.Get(clientHeader) != "1" {
			s.problem(w, http.StatusForbidden, "forbidden", "commands must come from the app")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type sessionRequest struct {
	Token string `json:"token"`
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var req sessionRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxTokenBody), &req, json.RejectUnknownMembers(true)); err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "expected {\"token\": \"...\"}")
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(s.opts.Token)) != 1 {
		s.problem(w, http.StatusUnauthorized, "unauthenticated", "that launch token is not valid")
		return
	}
	id, ok := s.sessions.open()
	if !ok {
		s.problem(w, http.StatusServiceUnavailable, "internal", "too many sessions")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}
