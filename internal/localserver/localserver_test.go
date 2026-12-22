package localserver_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

const token = "test-token-0123456789abcdef"

func TestNeedsRestart(t *testing.T) {
	cases := []struct {
		running, own string
		want         bool
	}{
		{"0.1.0", "0.2.0", true},
		{"0.2.0", "0.2.0", false},
		{"dev", "0.2.0", false},
		{"0.1.0", "dev", false},
	}
	for _, c := range cases {
		if got := localserver.NeedsRestart(c.running, c.own); got != c.want {
			t.Errorf("NeedsRestart(%q, %q) = %v", c.running, c.own, got)
		}
	}
}

// startOn serves a real server of the given version on addr until stopped
// through the shutdown endpoint.
func startOn(t *testing.T, addr, version string) {
	t.Helper()
	db, err := store.Open(context.Background(), pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewUnstartedServer(nil)
	hs.Listener.Close()
	hs.Listener = ln
	h, err := server.Handler(core.New(db), server.Options{
		Token: token, Version: version, Shutdown: func() { hs.Close(); db.Close() },
	})
	if err != nil {
		t.Fatal(err)
	}
	hs.Config.Handler = h
	hs.Start()
	t.Cleanup(func() { hs.Close(); db.Close() })
}

func TestEnsureReplacesOutdatedServer(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	base := "http://" + addr

	startOn(t, addr, "0.1.0")

	started := 0
	err := localserver.Ensure(context.Background(), localserver.Options{
		BaseURL: base, Token: token, Version: "0.2.0",
		Start: func() error { started++; startOn(t, addr, "0.2.0"); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	h, err := localserver.Probe(context.Background(), base)
	if err != nil || h.Version != "0.2.0" || started != 1 {
		t.Errorf("after ensure: %+v %v started=%d", h, err, started)
	}

	// Same version: left alone.
	err = localserver.Ensure(context.Background(), localserver.Options{
		BaseURL: base, Token: token, Version: "0.2.0",
		Start: func() error { started++; return nil },
	})
	if err != nil || started != 1 {
		t.Errorf("same version restarted: %v started=%d", err, started)
	}
}

func TestProbeRejectsOtherPrograms(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true}`))
	}))
	defer other.Close()
	if _, err := localserver.Probe(context.Background(), other.URL); err == nil {
		t.Error("probe accepted a server that isn't To-do for AI")
	}
}

type fakeService struct {
	registered bool
	kicks      int
	onKick     func()
}

func (s *fakeService) Registered() bool { return s.registered }
func (s *fakeService) Kick() error {
	s.kicks++
	if s.onKick != nil {
		s.onKick()
	}
	return nil
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// A server run by the app's service is never replaced, even when the
// versions differ, and the bridge never starts its own copy.
func TestEnsureLeavesManagedServerAlone(t *testing.T) {
	addr := freeAddr(t)
	base := "http://" + addr
	startOn(t, addr, "0.1.0")
	svc := &fakeService{registered: true}
	err := localserver.Ensure(context.Background(), localserver.Options{
		BaseURL: base, Token: token, Version: "0.2.0", Service: svc,
		Start: func() error { t.Fatal("must not start a server"); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if h, err := localserver.Probe(context.Background(), base); err != nil || h.Version != "0.1.0" || svc.kicks != 0 {
		t.Fatalf("after ensure: %+v %v kicks=%d", h, err, svc.kicks)
	}
}

func TestEnsureKicksManagedService(t *testing.T) {
	addr := freeAddr(t)
	svc := &fakeService{registered: true}
	svc.onKick = func() { startOn(t, addr, "0.2.0") }
	err := localserver.Ensure(context.Background(), localserver.Options{
		BaseURL: "http://" + addr, Token: token, Version: "0.2.0", Service: svc,
		Start: func() error { t.Fatal("must not start a server"); return nil },
	})
	if err != nil || svc.kicks != 1 {
		t.Fatalf("err=%v kicks=%d", err, svc.kicks)
	}
}
