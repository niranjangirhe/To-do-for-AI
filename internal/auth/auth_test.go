package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCodesAreOneTimeAndExpire(t *testing.T) {
	m := New("secret-token-123456")
	now := time.Now()
	m.now = func() time.Time { return now }

	c := m.NewCode()
	if !m.Redeem(c) {
		t.Fatal("fresh code rejected")
	}
	if m.Redeem(c) {
		t.Fatal("code worked twice")
	}
	c2 := m.NewCode()
	now = now.Add(61 * time.Second)
	if m.Redeem(c2) {
		t.Fatal("expired code accepted")
	}
	if m.Redeem("nope") {
		t.Fatal("unknown code accepted")
	}
}

func TestIdentify(t *testing.T) {
	m := New("secret-token-123456")
	req := func(auth string, cookie *http.Cookie) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		return r
	}
	good := m.SessionCookie()
	if !good.HttpOnly || good.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie flags: %+v", good)
	}
	cases := []struct {
		name string
		r    *http.Request
		want Via
	}{
		{"token", req("Bearer secret-token-123456", nil), ViaToken},
		{"wrong token", req("Bearer nope", nil), ViaNone},
		{"wrong token with good cookie", req("Bearer nope", good), ViaNone},
		{"session", req("", good), ViaSession},
		{"tampered cookie", req("", &http.Cookie{Name: CookieName, Value: "9999999999." + "00"}), ViaNone},
		{"nothing", req("", nil), ViaNone},
	}
	for _, c := range cases {
		if got := m.Identify(c.r); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}

	// A cookie from a server with another token is rejected.
	other := New("other-token-1234567").SessionCookie()
	if m.Identify(req("", other)) != ViaNone {
		t.Error("cookie signed with another token accepted")
	}
	// Expired session.
	m.now = func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	if m.Identify(req("", good)) != ViaNone {
		t.Error("expired session accepted")
	}
}
