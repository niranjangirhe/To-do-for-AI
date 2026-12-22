package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// openDatabase opens the online database from config.toml or, without one,
// the private one on this computer. close also stops the private one.
func openDatabase(ctx context.Context, home string, cfg *config.Config, log *slog.Logger) (db *store.DB, close func(), err error) {
	if cfg.DatabaseURL != "" {
		host, err := databaseHost(cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("database_url in %s: %w", config.Path(home), err)
		}
		db, err := store.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, fmt.Errorf("can't open the online database at %s: %w", host, err)
		}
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
	if db, err = store.Open(ctx, pg.Address()); err != nil {
		stop()
		return nil, nil, fmt.Errorf("can't open the local database: %w", err)
	}
	return db, func() { db.Close(); stop() }, nil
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
			db, c, err := openDatabase(ctx, home, cfg, log)
			if err == nil {
				closeDB = c
				h, err := server.Handler(core.New(db), opt)
				if err != nil {
					gate.Fail(err.Error())
					return
				}
				gate.Ready(h)
				return
			}
			if errors.Is(err, context.Canceled) {
				return
			}
			log.Error("database", "err", err)
			gate.Fail(err.Error())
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
