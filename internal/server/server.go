// Package server is the HTTP server: /health, and /mcp (MCP over Streamable
// HTTP). The REST API (/api) is added here next.
//
// Security, even on localhost (any program or web page on the computer can
// reach 127.0.0.1):
//   - every request except /health needs the access token;
//   - requests whose Host isn't this server are rejected (DNS rebinding);
//   - cross-origin browser requests are rejected.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/mcpserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// AppName identifies this server in /health, so clients can tell it apart
// from some other program that happens to use the port.
const AppName = "todo-for-ai"

// Options configure the handler.
type Options struct {
	Token   string
	Version string
	Logger  *slog.Logger
}

// Health is the /health response.
type Health struct {
	App     string `json:"app"`
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Schema  int    `json:"schema"`
}

// Handler builds the HTTP handler.
func Handler(svc *core.Service, opt Options) (http.Handler, error) {
	if len(opt.Token) < 16 {
		return nil, errors.New("access token is missing or too short")
	}
	log := opt.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	mcpSrv := mcpserver.New(svc, opt.Version)
	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return mcpSrv },
		&mcp.StreamableHTTPOptions{
			// No sessions: a server restart never breaks a connected agent,
			// and the newest protocol (2026-07-28) needs this.
			Stateless:                    true,
			JSONResponse:                 true,
			PropagateRequestCancellation: true,
			MaxRequestBodyBytes:          2 << 20,
		})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Health{App: AppName, OK: true, Version: opt.Version, Schema: store.LatestVersion()})
	})
	mux.Handle("/mcp", requireToken(opt.Token, mcpHandler))

	var h http.Handler = mux
	h = http.NewCrossOriginProtection().Handler(h)
	h = checkHost(h)
	h = logRequests(log, h)
	return h, nil
}

func requireToken(token string, next http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="todo-for-ai"`)
			http.Error(w, "missing or wrong access token. Run `todo setup <agent>` or check the token in config.toml", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// checkHost rejects requests that reached a loopback address but name some
// other host: that is how a web page attacks a local server through DNS
// rebinding.
func checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		if ok && isLoopbackAddr(local.String()) && !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		level := slog.LevelDebug
		if sw.status >= 400 {
			level = slog.LevelWarn
		}
		log.Log(r.Context(), level, "request",
			"method", r.Method, "path", r.URL.Path, "status", sw.status,
			"ms", time.Since(start).Milliseconds(), "agent", r.Header.Get(mcpserver.AgentHeader))
	})
}

// ErrAlreadyRunning means our own server is already listening on the address.
var ErrAlreadyRunning = errors.New("To-do for AI server is already running")

// Serve listens on addr and serves until ctx is cancelled, then shuts down
// gracefully. If the address is taken by another copy of this server it
// returns ErrAlreadyRunning; if taken by something else, a clear error.
func Serve(ctx context.Context, addr string, h http.Handler, log *slog.Logger) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if Probe(ctx, "http://"+addr) == nil {
			return ErrAlreadyRunning
		}
		return fmt.Errorf("can't listen on %s (another program may be using the port; change `port` in config.toml): %w", addr, err)
	}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	if log != nil {
		log.Info("server listening", "addr", ln.Addr().String())
	}
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutCtx)
	}
}

// Probe checks that a To-do for AI server answers at baseURL.
func Probe(ctx context.Context, baseURL string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var h Health
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil || h.App != AppName || !h.OK {
		return fmt.Errorf("%s is not a To-do for AI server", baseURL)
	}
	return nil
}
