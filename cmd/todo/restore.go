package main

// `todo restore`: puts a backup back. The server makes one before it
// upgrades a list to a newer version (internal/store/backup.go).

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

const restoreUsage = `Usage:
  todo restore <backup file> --to local|online [--stdin]

Puts the list saved in a backup into an empty list: the one on this computer,
the online one used before, or with --stdin any other online one. Refuses if
there are to-dos already. Backups are in %s;
one is made each time a new version of To-do for AI has to upgrade a list.
`

func restoreCmd(ctx context.Context, home string, args []string) error {
	flags := flag.NewFlagSet("restore", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintf(os.Stderr, restoreUsage, store.BackupDir(home)) }
	to := flags.String("to", "", "local or online")
	stdin := flags.Bool("stdin", false, "with online: read the address from standard input")
	flags.Parse(reorderFlags(args, map[string]bool{"to": true}))
	if flags.NArg() != 1 || (*to != dbLocal && *to != dbOnline) || (*to == dbLocal && *stdin) {
		flags.Usage()
		os.Exit(2)
	}
	file := flags.Arg(0)
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	var address string
	done := func() error { return nil }
	if *to == dbOnline {
		if address, err = onlineAddress(cfg, *stdin); err != nil {
			return fail(false, err, "")
		}
	} else if address, done, err = localpg.Connect(ctx, home, localpg.Options{Logger: slog.New(slog.DiscardHandler)}); err != nil {
		if errors.Is(err, localpg.ErrNoDatabase) {
			return errors.New("there is no list on this computer yet; open the app once, then try again")
		}
		return err
	}
	items, err := store.Restore(ctx, address, file)
	if err := errors.Join(err, done()); err != nil {
		if errors.Is(err, store.ErrBadBackup) || errors.Is(err, store.ErrListNotEmpty) || errors.As(err, new(*fs.PathError)) {
			return err
		}
		return fail(false, store.Explain(err, address), address)
	}
	fmt.Printf("✓  restored %d to-dos\n", items)
	if (*to == dbOnline) == (cfg.DatabaseURL != "") && !*stdin {
		return restartServer(ctx, home, cfg) // it has the empty list open
	}
	return nil
}
