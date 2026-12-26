package main

// Where the list is kept: `todo config test database`, `todo config set
// database` and `todo copy` (docs/DATABASE-SETTINGS-PLAN.md). The desktop
// apps call these with --json. An address holds a password, so it only ever
// comes in on standard input and is never printed.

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
	"slices"
	"strings"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

const (
	dbLocal  = "local"
	dbOnline = "online"
)

const databaseUsage = `Usage:
  todo config test database online [--stdin] [--json]   check an online Postgres; changes nothing
  todo config test database local [--json]              look at the list on this computer
  todo config set database online [--stdin] [--json] [--leave-unsent] [--upgrade]
                                                        keep the list there (checked first)
  todo config set database local [--json] [--leave-unsent]
                                                        keep the list on this computer

Changes that aren't online yet are sent before the list is switched. If that
isn't possible, --leave-unsent switches anyway: they stay on this computer and
are sent when that list is used again.
A list made by an older version is only used with --upgrade: it is changed for
this version (a backup is saved first), and older versions on other computers
can't open it after that.
--stdin reads the address from standard input (it holds a password):
postgresql://user:password@host/name, or JSON with address, or host, port,
database and user, and password. Without it, the last online address is used.
Each database is a list of its own; "todo copy" copies between them.
`

const copyUsage = `Usage:
  todo copy --from local|online [--stdin] [--dry-run] [--json]
  todo copy --to local|online [--stdin] [--dry-run] [--json]

Copies to-dos into the list in use, or with --to out of it. The other list is
the one on this computer, the online one used before, or with --stdin any
other online one. To-dos that are already there, or say exactly the same,
aren't copied again. The list copied from is only read. One time only: the
lists aren't kept in step.
`

// silentError ends the program with an error that was already printed.
type silentError struct{ error }

// fail reports a problem as JSON on standard output, or as an ordinary error.
func fail(asJSON bool, err error, address string) error {
	if !asJSON {
		if p := store.AsProblem(err); p != nil && p.Detail != "" {
			return fmt.Errorf("%s\n  (%s)", p.Message, p.Detail)
		}
		return err
	}
	p := store.AsProblem(err)
	var unsent *unsentError
	if errors.As(err, &unsent) {
		_ = printJSON(struct {
			OK      bool   `json:"ok"`
			Code    string `json:"code"`
			Unsent  int    `json:"unsent"`
			Message string `json:"message"`
		}{false, "unsent", unsent.n, unsent.message})
		return silentError{err}
	}
	if p == nil {
		p = &store.Problem{Code: "other", Message: err.Error()}
		if address != "" {
			p = store.Explain(err, address)
		}
	}
	_ = printJSON(struct {
		OK bool `json:"ok"`
		*store.Problem
	}{false, p})
	return silentError{err}
}

// readTarget reads an address from r: JSON, or one line of text.
func readTarget(r io.Reader) (store.Target, error) {
	var t store.Target
	b, err := io.ReadAll(io.LimitReader(r, 64<<10))
	if err != nil {
		return t, err
	}
	text := strings.TrimSpace(string(b))
	if strings.HasPrefix(text, "{") {
		if err := json.Unmarshal([]byte(text), &t); err != nil {
			return t, errors.New("standard input isn't valid JSON") // the error itself may quote the password
		}
		return t, nil
	}
	t.Address, _, _ = strings.Cut(text, "\n")
	return t, nil
}

// onlineAddress is the address to use: from standard input, or saved.
func onlineAddress(cfg *config.Config, fromStdin bool) (string, error) {
	saved := cfg.OnlineDatabase()
	if !fromStdin {
		if saved == "" {
			return "", &store.Problem{Code: "bad_address", Message: "There is no online database yet. Enter the address your provider shows."}
		}
		return saved, nil
	}
	t, err := readTarget(os.Stdin)
	if err != nil {
		return "", err
	}
	return t.URL(saved)
}

// databaseFlags parses `online|local [--stdin] [--json]`.
func databaseFlags(name string, args []string) (which string, stdin, asJSON bool) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, databaseUsage) }
	in := fs.Bool("stdin", false, "read the address from standard input")
	js := fs.Bool("json", false, "print JSON")
	fs.Parse(reorderFlags(args, nil))
	which = fs.Arg(0)
	if fs.NArg() != 1 || (which != dbLocal && which != dbOnline) || (which == dbLocal && *in) {
		fs.Usage()
		os.Exit(2)
	}
	return which, *in, *js
}

func testDatabaseCmd(ctx context.Context, home string, cfg *config.Config, args []string) error {
	which, stdin, asJSON := databaseFlags("config test database", args)
	var address string
	var r *store.Report
	var err error
	if which == dbOnline {
		if address, err = onlineAddress(cfg, stdin); err == nil {
			r, err = store.Check(ctx, address)
		}
	} else {
		r, err = checkLocal(ctx, home)
	}
	if err != nil {
		return fail(asJSON, err, address)
	}
	if asJSON {
		return printReport(r)
	}
	where := r.Host
	if which == dbLocal {
		where = "this computer"
	}
	fmt.Printf("OK: %s works. %s\n", where, itemCount(r))
	return nil
}

func printReport(r *store.Report) error {
	return printJSON(struct {
		OK bool `json:"ok"`
		*store.Report
	}{true, r})
}

func itemCount(r *store.Report) string {
	switch r.Items {
	case 0:
		return "It has no to-dos yet."
	case 1:
		return "It has 1 to-do."
	}
	return fmt.Sprintf("It has %d to-dos.", r.Items)
}

// checkLocal looks at the list on this computer without creating one.
func checkLocal(ctx context.Context, home string) (*store.Report, error) {
	address, done, err := localpg.Connect(ctx, home, localpg.Options{})
	if errors.Is(err, localpg.ErrNoDatabase) {
		return &store.Report{Host: dbLocal}, nil
	}
	if err != nil {
		return nil, err
	}
	defer done()
	r, err := store.Check(ctx, address)
	if r != nil {
		r.Host = dbLocal
	}
	return r, err
}

// upgradeWarning is said before an online list changes for this version. The
// Mac and Windows apps say the same in their question.
const upgradeWarning = "An older version of To-do for AI made this list. Using it here updates it, and older versions can’t open it after that: update the app on your other devices too. A backup is saved on this computer first."

func setDatabaseCmd(ctx context.Context, home string, cfg *config.Config, args []string) error {
	leave, upgrade := slices.Contains(args, "--leave-unsent"), slices.Contains(args, "--upgrade")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--leave-unsent" || a == "--upgrade" })
	which, stdin, asJSON := databaseFlags("config set database", args)
	next := *cfg
	var address string
	r := &store.Report{Host: dbLocal}
	if which == dbOnline {
		var err error
		if address, err = onlineAddress(cfg, stdin); err == nil {
			r, err = store.Check(ctx, address)
		}
		if err == nil && r.Upgrade && !upgrade {
			err = &store.Problem{Code: "upgrade", Message: upgradeWarning}
			if !asJSON {
				err = errors.New(upgradeWarning + " To go on, add --upgrade")
			}
		}
		if err != nil {
			return fail(asJSON, err, address)
		}
		next.UseOnlineDatabase(address)
	} else {
		next.UseLocalDatabase()
	}
	if !leave {
		if err := refuseToLeave(ctx, home, cfg, &next); err != nil {
			if !asJSON {
				err = fmt.Errorf("%w To switch anyway, add --leave-unsent", err)
			}
			return fail(asJSON, err, address)
		}
	}
	if err := switchDatabase(ctx, home, cfg, &next); err != nil {
		return fail(asJSON, err, address)
	}
	if err := dropCopy(ctx, home, cfg, &next); err != nil {
		slog.Warn("the copy of the online list used before couldn't be deleted", "err", err)
	}
	if which == dbLocal {
		// Counted afterwards, with its Postgres running. The switch is done,
		// so a failure here is not one of the switch.
		if l, err := checkLocal(ctx, home); err == nil {
			r = l
		}
	}
	if asJSON {
		return printReport(r)
	}
	if which == dbLocal {
		fmt.Println("Your list is now the one on this computer. Agents follow by themselves.")
	} else {
		fmt.Printf("Your list is now online at %s. %s Agents follow by themselves.\n", r.Host, itemCount(r))
	}
	return nil
}

// switchDatabase saves next and moves the server to it. If the list doesn't
// open there, the old setting comes back, so a working setup is never lost.
func switchDatabase(ctx context.Context, home string, old, next *config.Config) error {
	// Saved first: an agent's bridge may start the server again the moment
	// it stops, and must then find the new setting.
	if err := next.Save(home); err != nil {
		return err
	}
	err := restartServer(ctx, home, next)
	if err == nil {
		err = waitForList(ctx, next)
	}
	if err == nil {
		return nil
	}
	back, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	undo := old.Save(home)
	if undo == nil {
		undo = restartServer(back, home, old)
	}
	if undo != nil {
		return fmt.Errorf("%w (and going back to the previous setting failed: %v)", err, undo)
	}
	return err
}

// waitForList waits until the server has opened its database, or says why
// it can't.
func waitForList(ctx context.Context, cfg *config.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.LocalURL()+"/api/v1/projects", nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			if h, herr := localserver.Probe(ctx, cfg.LocalURL()); herr == nil && h.Problem != "" {
				return &store.Problem{Code: "other", Message: h.Problem, Detail: h.ProblemDetail}
			}
			if resp.StatusCode != http.StatusServiceUnavailable { // still starting
				return fmt.Errorf("the server answered %s", resp.Status)
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("the server didn't open the list in time")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func copyCmd(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("copy", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, copyUsage) }
	from := fs.String("from", "", "local or online")
	to := fs.String("to", "", "local or online")
	stdin := fs.Bool("stdin", false, "with online: read the address from standard input")
	dryRun := fs.Bool("dry-run", false, "only count")
	asJSON := fs.Bool("json", false, "print JSON")
	fs.Parse(args)
	other := *from + *to // exactly one of them
	if fs.NArg() != 0 || (*from != "" && *to != "") || (other != dbLocal && other != dbOnline) || (other == dbLocal && *stdin) {
		fs.Usage()
		os.Exit(2)
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	res, address, err := copyList(ctx, home, cfg, other, *to != "", *stdin, *dryRun)
	if err != nil {
		return fail(*asJSON, err, address)
	}
	if *asJSON {
		return printJSON(struct {
			OK bool `json:"ok"`
			*core.CopyResult
		}{true, res})
	}
	verb := "Copied"
	if *dryRun {
		verb = "Would copy"
	}
	fmt.Printf("%s %d to-dos in %d projects. %d were already there and stay as they are.\n", verb, res.Items, res.Projects, res.Skipped)
	return nil
}

// copyList copies between the list in use and another one, out of the one in
// use if out is set. It also returns the online address involved, to explain
// errors.
func copyList(ctx context.Context, home string, cfg *config.Config, other string, out, stdin, dryRun bool) (res *core.CopyResult, address string, err error) {
	inUse := dbLocal
	if cfg.DatabaseURL != "" {
		inUse = dbOnline
	}
	if other == inUse && !stdin {
		return nil, "", core.ErrSameDatabase
	}
	// Errors are explained here, where it is known which list they are about.
	open := func(which, addr string, open func(context.Context, string) (*store.DB, error)) (*store.DB, func(), error) {
		done := func() error { return nil }
		if which == dbLocal {
			var err error
			if addr, done, err = localpg.Connect(ctx, home, localpg.Options{Logger: slog.New(slog.DiscardHandler)}); err != nil {
				return nil, nil, err
			}
		}
		db, err := open(ctx, addr)
		if err != nil {
			done()
			return nil, nil, store.Explain(err, addr)
		}
		return db, func() {
			if db != nil {
				db.Close()
			}
			done()
		}, nil
	}

	if other == dbOnline {
		if address, err = onlineAddress(cfg, stdin); err != nil {
			return nil, address, err
		}
	}
	from, fromAddr, to, toAddr := other, address, inUse, cfg.DatabaseURL
	if out {
		from, fromAddr, to, toAddr = to, toAddr, from, fromAddr
	}
	if !dryRun && from == dbOnline && inUse == dbOnline && cfg.UsesCopy() {
		// The copied list would lack them.
		sendNow(ctx, cfg)
		left, err := countUnsent(ctx, home)
		if err != nil {
			return nil, address, err
		}
		for _, u := range left {
			if n := u.Waiting + u.Aside; u.Database == replica.CopyOf(cfg.DatabaseURL) {
				return nil, address, &unsentError{n, notOnline(n) + ", so they would be missing. Try again when they are."}
			}
		}
	}
	src, closeSrc, err := open(from, fromAddr, store.OpenSource)
	if errors.Is(err, localpg.ErrNoDatabase) {
		return &core.CopyResult{}, address, nil
	}
	if err != nil {
		return nil, address, err
	}
	defer closeSrc()
	if src == nil {
		return &core.CopyResult{}, address, nil // no list there yet
	}
	openDst := func(ctx context.Context, address string) (*store.DB, error) {
		return store.OpenWithBackup(ctx, address, store.BackupDir(home))
	}
	if dryRun {
		openDst = store.OpenSource // creates nothing; nil without a list
	}
	dst, closeDst, err := open(to, toAddr, openDst)
	if dryRun && errors.Is(err, localpg.ErrNoDatabase) {
		dst, closeDst, err = nil, func() {}, nil
	}
	if err != nil {
		return nil, address, err
	}
	defer closeDst()
	if res, err = core.CopyList(ctx, src, dst, dryRun); err != nil {
		return nil, address, err
	}
	if !dryRun && !out && inUse == dbOnline && cfg.UsesCopy() {
		// The app and the agents read the copy on this computer. The server
		// hears of the new to-dos by itself, but maybe only later.
		sendNow(ctx, cfg)
	}
	return res, address, nil
}
