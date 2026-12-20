// Package auth decides who may call the server: programs with the access
// token (agents, the CLI, the app), and browsers holding a session cookie
// they got from a one-time link (`todo open`).
//
// Session cookies are signed with a key derived from the access token, so
// they survive server restarts and upgrades, and changing the token signs
// everyone out.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	CookieName  = "tfa_session"
	codeTTL     = 60 * time.Second
	sessionTTL  = 30 * 24 * time.Hour
	maxPendings = 100
)

// Via says how a request proved it may call the server.
type Via int

const (
	ViaNone Via = iota
	ViaToken
	ViaSession
)

// Manager checks tokens and sessions and issues one-time codes.
type Manager struct {
	bearer []byte
	key    []byte
	now    func() time.Time

	mu    sync.Mutex
	codes map[string]time.Time // one-time code → expiry
}

// New returns a Manager for the server's access token.
func New(token string) *Manager {
	k := sha256.Sum256([]byte("todo-for-ai session key\x00" + token))
	return &Manager{
		bearer: []byte("Bearer " + token),
		key:    k[:],
		now:    time.Now,
		codes:  map[string]time.Time{},
	}
}

// Identify reports how r is authenticated, if at all.
func (m *Manager) Identify(r *http.Request) Via {
	if h := r.Header.Get("Authorization"); h != "" {
		if subtle.ConstantTimeCompare([]byte(h), m.bearer) == 1 {
			return ViaToken
		}
		return ViaNone // a wrong token never falls back to the cookie
	}
	if c, err := r.Cookie(CookieName); err == nil && m.validSession(c.Value) {
		return ViaSession
	}
	return ViaNone
}

type ctxKey struct{}

// ViaFrom returns how the request in ctx was authenticated.
func ViaFrom(ctx context.Context) Via {
	v, _ := ctx.Value(ctxKey{}).(Via)
	return v
}

// Require lets through requests authenticated by the token, or also by a
// session cookie when allowSession is true.
func (m *Manager) Require(allowSession bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		via := m.Identify(r)
		if via == ViaNone || (via == ViaSession && !allowSession) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="todo-for-ai"`)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"Missing or wrong access token. In a browser, open this page from the To-do for AI app or run ` + "`todo open`" + `."}}`))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, via)))
	})
}

// NewCode returns a one-time code, valid for 60 seconds, that a browser
// exchanges for a session at /auth.
func (m *Manager) NewCode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for c, exp := range m.codes {
		if now.After(exp) {
			delete(m.codes, c)
		}
	}
	if len(m.codes) >= maxPendings {
		for c := range m.codes { // drop one; keeps memory bounded
			delete(m.codes, c)
			break
		}
	}
	code := randomHex(24)
	m.codes[code] = now.Add(codeTTL)
	return code
}

// Redeem uses up a one-time code. It returns false if the code is unknown,
// expired or already used.
func (m *Manager) Redeem(code string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	exp, ok := m.codes[code]
	delete(m.codes, code)
	return ok && !m.now().After(exp)
}

// SessionCookie returns a fresh signed session cookie.
func (m *Manager) SessionCookie() *http.Cookie {
	exp := m.now().Add(sessionTTL)
	ts := strconv.FormatInt(exp.Unix(), 10)
	return &http.Cookie{
		Name:     CookieName,
		Value:    ts + "." + m.sign(ts),
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

func (m *Manager) sign(ts string) string {
	mac := hmac.New(sha256.New, m.key)
	mac.Write([]byte("session|" + ts))
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *Manager) validSession(v string) bool {
	ts, sig, ok := strings.Cut(v, ".")
	if !ok {
		return false
	}
	if !hmac.Equal([]byte(sig), []byte(m.sign(ts))) {
		return false
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	return err == nil && m.now().Before(time.Unix(sec, 0))
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
