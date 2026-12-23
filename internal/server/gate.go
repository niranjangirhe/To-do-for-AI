package server

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/auth"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// startupWait is how long a request waits for the database to open. The
// very first start creates it, which takes several seconds.
const startupWait = 30 * time.Second

// Gate answers requests while the database is being opened, so the server
// is up at once and can say what is wrong if the database isn't. /health
// and shutdown always work; other requests wait, and get a 503 with the
// problem if there is one.
type Gate struct {
	opt   Options
	early http.Handler // before the database is open

	mu      sync.Mutex
	h       http.Handler
	problem string
	detail  string
	changed chan struct{} // closed on the next Ready or Fail
}

// NewGate returns a Gate that is waiting for the database.
func NewGate(opt Options) *Gate {
	g := &Gate{opt: opt, changed: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		problem, detail := g.problem, g.detail
		g.mu.Unlock()
		writeHealth(w, opt.Version, problem, detail)
	})
	mux.Handle("POST /api/v1/admin/shutdown", auth.New(opt.Token).Require(false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if opt.Shutdown == nil {
			http.Error(w, "this server can't be stopped remotely", http.StatusNotImplemented)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go opt.Shutdown()
	})))
	mux.HandleFunc("/", g.wait)
	g.early = checkHost(http.NewCrossOriginProtection().Handler(mux))
	return g
}

// Ready sends every request to h from now on.
func (g *Gate) Ready(h http.Handler) { g.set(h, "", "") }

// Fail reports why the database can't be opened, with the technical message
// if that says more. It may be called again, and followed by Ready.
func (g *Gate) Fail(problem, detail string) { g.set(nil, problem, detail) }

func (g *Gate) set(h http.Handler, problem, detail string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.h, g.problem, g.detail = h, problem, detail
	close(g.changed)
	g.changed = make(chan struct{})
}

func (g *Gate) state() (http.Handler, string, <-chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.h, g.problem, g.changed
}

func (g *Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h, _, _ := g.state(); h != nil {
		h.ServeHTTP(w, r)
		return
	}
	g.early.ServeHTTP(w, r)
}

func (g *Gate) wait(w http.ResponseWriter, r *http.Request) {
	timeout := time.After(startupWait)
	for {
		h, problem, changed := g.state()
		switch {
		case h != nil:
			h.ServeHTTP(w, r)
			return
		case problem != "":
			unavailable(w, r, problem)
			return
		}
		select {
		case <-changed:
		case <-timeout:
			unavailable(w, r, "the database is still starting; try again in a moment")
			return
		case <-r.Context().Done():
			return
		}
	}
}

// unavailable answers API and MCP clients in the API's error format, and
// people in plain text.
func unavailable(w http.ResponseWriter, r *http.Request, problem string) {
	w.Header().Set("Retry-After", "10")
	if r.Method == http.MethodGet && r.URL.Path != "/mcp" && !isAPI(r.URL.Path) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "To-do for AI can't open your list: "+problem+"\n\nIt keeps trying. Reload this page to check again.\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "database_unavailable", "message": problem}})
}

func isAPI(path string) bool { return len(path) >= 5 && path[:5] == "/api/" }

func writeHealth(w http.ResponseWriter, version, problem, detail string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(localserver.Health{
		App: localserver.AppName, OK: true, Version: version, Schema: store.LatestVersion(), Problem: problem, ProblemDetail: detail})
}
