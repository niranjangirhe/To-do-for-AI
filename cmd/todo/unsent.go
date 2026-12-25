package main

// Changes made on this computer that aren't in the online list yet
// (internal/replica) are nowhere else. Whatever could lose or hide them
// asks here first: switching the list, `todo reset` and `todo uninstall`.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
)

const syncUsage = `Usage:
  todo sync [--json]   exchange changes with the online list now

Sends what was changed on this computer and gets what is new. Only for an
online list with a copy on this computer. It also happens by itself.
`

// unsentError refuses something because of changes that aren't online.
type unsentError struct {
	n       int
	message string
}

func (e *unsentError) Error() string { return e.message }

// notOnline is "3 changes made on this computer aren’t online yet".
func notOnline(n int) string {
	if n == 1 {
		return "1 change made on this computer isn’t online yet"
	}
	return fmt.Sprintf("%d changes made on this computer aren’t online yet", n)
}

// findUnsent tries to send what waits, and returns what is left: changes in
// any copy of an online list on this computer.
func findUnsent(ctx context.Context, home string, cfg *config.Config) ([]replica.Unsent, error) {
	if _, err := localserver.Probe(ctx, cfg.LocalURL()); err == nil {
		sendNow(ctx, cfg)
	}
	left, err := countUnsent(ctx, home)
	if err != nil || len(left) == 0 {
		return left, err
	}
	if _, err := localserver.Probe(ctx, cfg.LocalURL()); err == nil || !cfg.UsesCopy() {
		return left, nil // it was tried, or can't be
	}
	svc := appService()
	if err := localserver.Ensure(ctx, ensureOptions(home, cfg, svc, svc != nil && svc.Registered())); err != nil {
		return left, nil
	}
	sendNow(ctx, cfg)
	return countUnsent(ctx, home)
}

// sendNow asks the running server to exchange changes. If that fails, what
// is left tells.
func sendNow(ctx context.Context, cfg *config.Config) (state []byte) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.LocalURL()+"/api/v1/sync?wait=10", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	state, _ = io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return nil
	}
	return state
}

func countUnsent(ctx context.Context, home string) ([]replica.Unsent, error) {
	address, done, err := localpg.Connect(ctx, home, localpg.Options{Logger: slog.New(slog.DiscardHandler)})
	if errors.Is(err, localpg.ErrNoDatabase) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer done()
	return replica.AllUnsent(ctx, address)
}

// refuseToLose is an error if deleting the data folder's database would
// lose changes.
func refuseToLose(ctx context.Context, home string, cfg *config.Config) error {
	left, err := findUnsent(ctx, home, cfg)
	if err != nil {
		if cfg.DatabaseURL == "" && cfg.SavedDatabaseURL == "" {
			return nil // there never was an online list
		}
		return &unsentError{message: "Can’t check whether changes made on this computer are online already: " + err.Error()}
	}
	n := 0
	for _, u := range left {
		n += u.Waiting + u.Aside
	}
	if n == 0 {
		return nil
	}
	return &unsentError{n, notOnline(n) + " and would be lost."}
}

// refuseToLeave is an error if changes to the list in use wait to be sent
// and next is another one.
func refuseToLeave(ctx context.Context, home string, cfg, next *config.Config) error {
	if cfg.DatabaseURL == "" || replica.SameCopy(cfg.DatabaseURL, next.DatabaseURL) {
		return nil
	}
	left, err := findUnsent(ctx, home, cfg)
	if err != nil {
		return nil // nothing is lost by switching
	}
	for _, u := range left {
		if n := u.Waiting + u.Aside; u.Database == replica.CopyOf(cfg.DatabaseURL) {
			stay := "they stay here and go online"
			if n == 1 {
				stay = "it stays here and goes online"
			}
			return &unsentError{n, notOnline(n) + ". Nothing is lost: " + stay + " when you use that list again."}
		}
	}
	return nil
}

// dropCopy deletes the copy of a list that was left, if all of it is online.
func dropCopy(ctx context.Context, home string, old, now *config.Config) error {
	if old.DatabaseURL == "" || replica.SameCopy(old.DatabaseURL, now.DatabaseURL) {
		return nil
	}
	address, done, err := localpg.Connect(ctx, home, localpg.Options{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		if errors.Is(err, localpg.ErrNoDatabase) {
			return nil
		}
		return err
	}
	return errors.Join(replica.Drop(ctx, address, old.DatabaseURL), done())
}

// syncCmd is `todo sync`. The apps also use it to learn, before they
// uninstall, whether changes would be lost.
func syncCmd(ctx context.Context, home string, args []string) error {
	flags := flag.NewFlagSet("sync", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprint(os.Stderr, syncUsage) }
	asJSON := flags.Bool("json", false, "print JSON")
	flags.Parse(args)
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	err = refuseToLose(ctx, home, cfg)
	var left *unsentError
	if err != nil && !errors.As(err, &left) {
		return fail(*asJSON, err, "")
	}
	if *asJSON {
		out := struct {
			OK      bool   `json:"ok"`
			Unsent  int    `json:"unsent"`
			Message string `json:"message,omitempty"`
		}{OK: true}
		if left != nil {
			out.Unsent, out.Message = left.n, left.message
		}
		return printJSON(out)
	}
	var state struct {
		On      bool   `json:"on"`
		Line    string `json:"line"`
		Problem string `json:"problem"`
	}
	_ = json.Unmarshal(syncState(ctx, cfg), &state)
	switch {
	case left != nil && left.n == 0:
		return errors.New(left.message)
	case left != nil:
		if state.Problem != "" {
			return fmt.Errorf("%s. %s", notOnline(left.n), state.Problem)
		}
		return errors.New(notOnline(left.n) + ". The app shows which.")
	case !state.On:
		fmt.Println("There is nothing to sync: no copy of an online list is kept on this computer.")
	case state.Problem != "":
		return errors.New(state.Problem)
	default:
		fmt.Println("Synced.")
	}
	return nil
}

// syncState is GET /api/v1/sync of the running server, or nil.
func syncState(ctx context.Context, cfg *config.Config) []byte {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.LocalURL()+"/api/v1/sync", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return b
}
