package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

func TestGate(t *testing.T) {
	stopped := make(chan struct{})
	g := server.NewGate(server.Options{Token: testutil.Token, Version: "1.2.3", Shutdown: func() { close(stopped) }})
	hs := httptest.NewServer(g)
	defer hs.Close()
	get := func(path string) (int, string) {
		resp, err := http.Get(hs.URL + path)
		if err != nil {
			t.Error(err)
			return 0, ""
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// Starting: healthy, and other requests wait.
	h, err := localserver.Probe(context.Background(), hs.URL)
	if err != nil || h.Version != "1.2.3" || h.Problem != "" {
		t.Fatalf("health while starting = %+v, %v", h, err)
	}
	waiting := make(chan int)
	go func() { code, _ := get("/api/v1/items"); waiting <- code }()
	select {
	case code := <-waiting:
		t.Fatalf("answered %d before the database was open", code)
	case <-time.After(200 * time.Millisecond):
	}

	// Failed: everyone is told why.
	g.Fail("no route to db.example.com", "")
	if code := <-waiting; code != http.StatusServiceUnavailable {
		t.Fatalf("waiting request got %d", code)
	}
	if h, err := localserver.Probe(context.Background(), hs.URL); err != nil || h.Problem == "" {
		t.Fatalf("health after a failure = %+v, %v", h, err)
	}
	for _, p := range []string{"/", "/api/v1/items", "/mcp"} {
		if code, body := get(p); code != http.StatusServiceUnavailable || !strings.Contains(body, "db.example.com") {
			t.Errorf("%s = %d %q", p, code, body)
		}
	}

	// It can still be stopped, but only with the token.
	if resp, err := http.Post(hs.URL+"/api/v1/admin/shutdown", "", nil); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("shutdown without a token: %v %v", resp, err)
	}
	if err := localserver.Stop(context.Background(), hs.URL, testutil.Token); err != nil {
		t.Fatal(err)
	}
	<-stopped

	g.Ready(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ready") }))
	if code, body := get("/api/v1/items"); code != http.StatusOK || body != "ready" {
		t.Fatalf("after ready: %d %q", code, body)
	}
}
