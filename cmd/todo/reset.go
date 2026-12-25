package main

// `todo reset`: "Start fresh" on the apps' Welcome back screen.

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

const resetUsage = `Usage:
  todo reset [--yes] [--discard-unsent] [--json]   start over with an empty list on this computer

Deletes the list on this computer with all backups, and forgets the online
database's address.
A list in an online database isn't touched: it stays there, and can be used
again with its address. Agents stay set up.
Refuses if changes made on this computer aren't in the online list yet and
can't be sent now; --discard-unsent deletes them.
`

func resetCmd(ctx context.Context, home string, args []string) error {
	flags := flag.NewFlagSet("reset", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprint(os.Stderr, resetUsage) }
	yes := flags.Bool("yes", false, "don't ask to confirm")
	discard := flags.Bool("discard-unsent", false, "also delete changes that aren't online yet")
	asJSON := flags.Bool("json", false, "print JSON")
	flags.Parse(args)

	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if !*discard {
		if err := refuseToLose(ctx, home, cfg); err != nil {
			if !*asJSON {
				err = fmt.Errorf("%w To delete them, add --discard-unsent", err)
			}
			return fail(*asJSON, err, "")
		}
	}
	if !*yes {
		fmt.Printf("This deletes the list in %s and all backups. It can't be undone.\n%sType \"delete\" to confirm: ", localpg.Dir(home), onlineStays(cfg))
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "delete" {
			return errors.New("cancelled; nothing was changed")
		}
	}
	stays := onlineStays(cfg)
	if err := startFresh(ctx, home, cfg); err != nil {
		return fail(*asJSON, err, "")
	}
	if *asJSON {
		return printJSON(struct {
			OK bool `json:"ok"`
		}{true})
	}
	fmt.Println("✓  started an empty list on this computer")
	fmt.Print(stays)
	return nil
}

// onlineStays says that a list in an online database isn't deleted: that is
// the user's own database, which we only have the address of. Empty without
// one.
func onlineStays(cfg *config.Config) string {
	if cfg.OnlineDatabase() == "" {
		return ""
	}
	c := *cfg
	c.UseOnlineDatabase(cfg.OnlineDatabase())
	return fmt.Sprintf("Your online list at %s is not deleted. It stays in your database.\n", databaseLabel(&c))
}

// startFresh puts an empty list in place of the local one and forgets the
// online address. The port and the token stay, so agents stay connected.
func startFresh(ctx context.Context, home string, cfg *config.Config) error {
	// The setting first: an agent's bridge may start the server again the
	// moment it stops, and must not open the online list then.
	next := *cfg
	next.DatabaseURL, next.SavedDatabaseURL = "", ""
	if err := next.Save(home); err != nil {
		return err
	}
	// Moved aside before it is deleted, so that a failure halfway leaves
	// either the whole old list or none of it, never a broken one.
	old := localpg.Dir(home) + ".deleted"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	err := setAside(ctx, home, &next, old)
	if err != nil {
		err = fmt.Errorf("the list on this computer couldn't be deleted: %w", err)
		if undo := cfg.Save(home); undo != nil {
			err = errors.Join(err, undo)
		}
		return errors.Join(err, restartServer(ctx, home, cfg))
	}
	if err := restartServer(ctx, home, &next); err != nil {
		return err
	}
	if err := waitForList(ctx, &next); err != nil {
		return err
	}
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("the new list is ready, but the old one couldn't be deleted from %s: %w", old, err)
	}
	if err := os.RemoveAll(store.BackupDir(home)); err != nil {
		return fmt.Errorf("the new list is ready, but the backups of the old one couldn't be deleted: %w", err)
	}
	return nil
}

// setAside stops the server and its Postgres and moves the local list to
// `to`. An agent may start the server in between, so it tries again.
func setAside(ctx context.Context, home string, cfg *config.Config, to string) error {
	var err error
	for range 3 {
		if err = stopServerAndDatabase(ctx, home, cfg); err != nil {
			continue
		}
		if err = localpg.Stop(ctx, home); err != nil {
			continue
		}
		if err = os.Rename(localpg.Dir(home), to); err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
	}
	return fmt.Errorf("%s: %w", filepath.Base(to), err)
}
