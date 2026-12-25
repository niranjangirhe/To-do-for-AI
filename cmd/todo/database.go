package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/api"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// openDatabase opens the online database from config.toml or, without one,
// the private one on this computer. close also stops the private one.
//
// Of an online list it also opens the copy on this computer, unless that
// fails or sync = "off": then the online list is used without one.
func openDatabase(ctx context.Context, home string, cfg *config.Config, log *slog.Logger) (db *store.DB, sync api.Sync, close func(), err error) {
	if cfg.UsesCopy() {
		db, sync.Copy, close, err = openWithCopy(ctx, home, cfg, log)
		if !errors.Is(err, errNoCopy) {
			return db, sync, close, err
		}
		sync.Problem = "The database on this computer doesn’t work, so your online list is used directly. Changes that waited here are safe, but stay here until it works again. Restarting the computer may help."
		sync.Detail = err.Error()
		log.Error("can't keep a copy of the online list on this computer; using the online list directly", "err", err)
	}
	db, close, err = openPlain(ctx, home, cfg, log)
	return db, sync, close, err
}

// errNoCopy means the trouble is on this computer, not with the online list.
var errNoCopy = errors.New("the local database doesn't work")

func openWithCopy(ctx context.Context, home string, cfg *config.Config, log *slog.Logger) (db *store.DB, c *replica.Copy, close func(), err error) {
	if _, err := databaseHost(cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("database_url in %s: %w", config.Path(home), err)
	}
	pg, err := localpg.Start(ctx, home, localpg.Options{Logger: log})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: %w", errNoCopy, err)
	}
	stop := func() {
		if err := pg.Close(); err != nil {
			log.Error("stop the local database", "err", err)
		}
	}
	db, err = store.OpenLater(cfg.DatabaseURL, store.BackupDir(home), func(db *store.DB) { noteBackup(db, log) })
	if err != nil {
		stop()
		return nil, nil, nil, err
	}
	if c, err = replica.Open(ctx, pg.Address(), cfg.DatabaseURL, db, log); err != nil {
		db.Close()
		stop()
		return nil, nil, nil, fmt.Errorf("%w: %w", errNoCopy, err)
	}
	close = func() {
		c.Stop()
		db.Close()
		stop()
	}
	// Without a complete copy the online list has to answer.
	if !c.Status().Complete {
		if err := db.Ready(ctx); err != nil {
			close()
			return nil, nil, nil, store.Explain(err, cfg.DatabaseURL)
		}
	}
	return db, c, close, nil
}

func openPlain(ctx context.Context, home string, cfg *config.Config, log *slog.Logger) (db *store.DB, close func(), err error) {
	if cfg.DatabaseURL != "" {
		if _, err := databaseHost(cfg); err != nil {
			return nil, nil, fmt.Errorf("database_url in %s: %w", config.Path(home), err)
		}
		db, err := store.OpenWithBackup(ctx, cfg.DatabaseURL, store.BackupDir(home))
		if err != nil {
			return nil, nil, store.Explain(err, cfg.DatabaseURL)
		}
		noteBackup(db, log)
		return db, func() { db.Close() }, nil
	}
	pg, err := localpg.Start(ctx, home, localpg.Options{Logger: log})
	if err != nil {
		return nil, nil, err
	}
	stop := func() {
		if err := pg.Close(); err != nil {
			log.Error("stop the local database", "err", err)
		}
	}
	if db, err = store.OpenWithBackup(ctx, pg.Address(), store.BackupDir(home)); err != nil {
		stop()
		return nil, nil, fmt.Errorf("can't open the local database: %w", err)
	}
	noteBackup(db, log)
	return db, func() { db.Close(); stop() }, nil
}

func noteBackup(db *store.DB, log *slog.Logger) {
	if db.Backup != "" {
		log.Info("the list was upgraded for this version; the old one is saved", "backup", db.Backup)
	}
}

// databaseHost is the online database's host name, for messages: the
// address itself holds the password.
func databaseHost(cfg *config.Config) (string, error) {
	c, err := store.ParseAddress(cfg.DatabaseURL)
	if err != nil {
		return "", err
	}
	return c.Host, nil
}

// serveDatabase opens the database and hands it to the gate, retrying until
// it works or ctx ends. There is no falling back from an online database to
// the local one: items would end up in two places. The returned func waits
// for the attempt under way and closes the database.
func serveDatabase(ctx context.Context, home string, cfg *config.Config, gate *server.Gate, opt server.Options, log *slog.Logger) (closeAll func()) {
	done := make(chan struct{})
	var closeDB func()
	go func() {
		defer close(done)
		for wait := 5 * time.Second; ; wait = min(wait*2, time.Minute) {
			db, sync, c, err := openDatabase(ctx, home, cfg, log)
			if err == nil {
				closeDB = c
				copied := sync.Copy
				opt.Sync = sync
				opt.Problem = func() (string, string) {
					// With a copy on this computer the list works without the
					// online one.
					here := cfg.DatabaseURL == ""
					lost := db.Lost
					if copied != nil && copied.Status().Complete {
						here, lost = true, copied.Lost
					}
					p := lost()
					switch {
					case p == nil:
						return "", ""
					case here:
						return "The database on this computer doesn’t answer. Restart the server.", p.Detail
					}
					return p.Message, p.Detail
				}
				svc := core.New(db)
				if copied != nil {
					svc = core.NewWithCopy(db, copied)
					copied.OnStatus(svc.SyncChanged)
					copied.Start()
				}
				if cfg.DatabaseURL != "" {
					// Other devices may use it too; the private one is ours alone.
					stop := svc.Sync(log)
					closeDB = func() { stop(); c() }
				}
				h, err := server.Handler(svc, opt)
				if err != nil {
					gate.Fail(err.Error(), "")
					return
				}
				gate.Ready(h)
				return
			}
			if errors.Is(err, context.Canceled) {
				return
			}
			detail := ""
			if p := store.AsProblem(err); p != nil {
				detail = p.Detail
			}
			log.Error("database", "err", err, "detail", detail)
			gate.Fail(err.Error(), detail)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
	return func() {
		<-done
		if closeDB != nil {
			closeDB()
		}
	}
}
