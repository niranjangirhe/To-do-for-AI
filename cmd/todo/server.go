package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
)

const serverUsage = `Usage:
  todo server start     start the local server if it isn't running
  todo server stop      stop it (an agent or ` + "`todo open`" + ` starts it again when needed)
  todo server restart   stop whatever runs on the port and start this version

When the desktop app's service is registered, start and restart go through
it, so the server keeps running at login and after a crash.`

// restarter is a Service that can replace its running server in one step
// (launchd: kickstart -k).
type restarter interface{ Restart() error }

func serverCmd(ctx context.Context, home string, args []string) error {
	if len(args) != 1 {
		return errors.New(serverUsage)
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if cfg.Mode != config.ModeLocal {
		return fmt.Errorf("connection mode is remote (%s); there is no local server to control. Switch with `todo config set mode local`", cfg.ServerURL)
	}
	base, token := cfg.LocalURL(), cfg.Token
	svc := appService()
	managed := svc != nil && svc.Registered()
	opts := localserver.Options{
		BaseURL: base, Token: token, Version: version,
		Start: func() error { return startServerInBackground(home) },
	}
	if managed {
		opts.Service = svc
	}

	switch args[0] {
	case "start":
		if err := localserver.Ensure(ctx, opts); err != nil {
			return err
		}
	case "stop":
		if err := stopAndWait(ctx, base, token); err != nil {
			return err
		}
		fmt.Println("Stopped.")
		return nil
	case "restart":
		if err := stopAndWait(ctx, base, token); err != nil {
			return err
		}
		if r, ok := svc.(restarter); ok && managed {
			// -k also ends a copy that is still shutting down, which a plain
			// kickstart would leave to exit cleanly and not restart.
			if err := r.Restart(); err != nil {
				return fmt.Errorf("restart the app's service: %w", err)
			}
		}
		if err := localserver.Ensure(ctx, opts); err != nil {
			return err
		}
	default:
		return errors.New(serverUsage)
	}
	h, err := localserver.Probe(ctx, base)
	if err != nil {
		return err
	}
	by := ""
	if managed {
		by = ", run by the To-do for AI app"
	}
	fmt.Printf("Running: version %s at %s%s\n", h.Version, base, by)
	return nil
}

// stopAndWait asks the server at base to shut down, if one answers, and
// waits for the port to stop answering.
func stopAndWait(ctx context.Context, base, token string) error {
	h, err := localserver.Probe(ctx, base)
	if err != nil {
		return nil // not running
	}
	if err := localserver.Stop(ctx, base, token); err != nil {
		return fmt.Errorf("the server at %s (version %s) didn't stop when asked: %w", base, h.Version, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := localserver.Probe(ctx, base); err != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("the server at %s didn't stop within 5s", base)
}
