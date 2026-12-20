// Package localserver makes sure the local To-do for AI server is running
// and is the same version as the binary asking. Used by `todo mcp`,
// `todo open` and (later) the CLI and the Mac app.
package localserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// AppName identifies this server in /health.
const AppName = "todo-for-ai"

// Health is the /health response.
type Health struct {
	App     string `json:"app"`
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Schema  int    `json:"schema"`
}

// Probe returns the health of the To-do for AI server at baseURL, or an
// error if nothing (or something else) answers there.
func Probe(ctx context.Context, baseURL string) (*Health, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/health", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var h Health
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil || h.App != AppName || !h.OK {
		return nil, fmt.Errorf("%s is not a To-do for AI server", baseURL)
	}
	return &h, nil
}

// Options for Ensure.
type Options struct {
	BaseURL string
	Token   string
	Version string       // version of the calling binary
	Start   func() error // starts `todo serve` in the background
	Logger  *slog.Logger
}

// NeedsRestart reports whether a running server of version running should
// be replaced by this binary. Development builds ("dev") never replace or
// get replaced automatically, so `go run` doesn't fight an installed copy.
func NeedsRestart(running, own string) bool {
	return own != "dev" && running != "dev" && running != own
}

// Ensure makes sure a server of this version answers at BaseURL: it starts
// one if nothing answers, and replaces one running a different version.
func Ensure(ctx context.Context, o Options) error {
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	h, err := Probe(ctx, o.BaseURL)
	if err == nil {
		if !NeedsRestart(h.Version, o.Version) {
			return nil
		}
		log.Info("replacing local server running another version", "running", h.Version, "own", o.Version)
		if err := shutdown(ctx, o.BaseURL, o.Token); err != nil {
			return fmt.Errorf("local server is version %s, this is %s, and it didn't stop when asked (%v). Quit the old server and try again; on macOS or Linux: kill $(lsof -ti tcp:%s -sTCP:LISTEN)", h.Version, o.Version, err, port(o.BaseURL))
		}
		if !waitFor(ctx, 5*time.Second, func() bool { _, err := Probe(ctx, o.BaseURL); return err != nil }) {
			return fmt.Errorf("local server (version %s) didn't stop within 5s", h.Version)
		}
	}
	if o.Start == nil {
		return fmt.Errorf("local server is not running at %s", o.BaseURL)
	}
	log.Info("starting local server", "url", o.BaseURL)
	if err := o.Start(); err != nil {
		return fmt.Errorf("start local server: %w", err)
	}
	ok := waitFor(ctx, 8*time.Second, func() bool {
		h, err := Probe(ctx, o.BaseURL)
		return err == nil && !NeedsRestart(h.Version, o.Version)
	})
	if !ok {
		return fmt.Errorf("started the local server but it didn't answer at %s within 8s; see the logs folder in the To-do for AI data folder", o.BaseURL)
	}
	return nil
}

func port(baseURL string) string {
	if i := strings.LastIndex(baseURL, ":"); i >= 0 {
		return strings.TrimRight(baseURL[i+1:], "/")
	}
	return "47821"
}

func shutdown(ctx context.Context, baseURL, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/v1/admin/shutdown", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("shutdown returned %s", resp.Status)
	}
	return nil
}

func waitFor(ctx context.Context, d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return cond()
}
