package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
)

const serverUsage = `Usage:
  todo server start     start the local server if it isn't running
  todo server stop      stop it (an agent or ` + "`todo open`" + ` starts it again when needed)
  todo server restart   stop whatever runs on the port and start this version

Windows only:
  todo server enable [--exe path]   run the server at log on, as a scheduled
                                    task (default: todow.exe next to todo.exe)
  todo server disable               remove that task and stop the server

When the desktop app's service is registered, start and restart go through
it, so the server keeps running at login and after a crash.`

// restarter is a Service that can replace its running server in one step
// (launchd: kickstart -k).
type restarter interface{ Restart() error }

func serverCmd(ctx context.Context, home string, args []string) error {
	if len(args) >= 1 && (args[0] == "enable" || args[0] == "disable") {
		return serviceCmd(ctx, home, args)
	}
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
	base := cfg.LocalURL()
	svc := appService()
	managed := svc != nil && svc.Registered()

	switch args[0] {
	case "start":
		if err := localserver.Ensure(ctx, ensureOptions(home, cfg, svc, managed)); err != nil {
			return err
		}
	case "stop":
		if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
			return err
		}
		fmt.Println("Stopped.")
		return nil
	case "restart":
		if err := restartServer(ctx, home, cfg); err != nil {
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

func ensureOptions(home string, cfg *config.Config, svc localserver.Service, managed bool) localserver.Options {
	o := localserver.Options{
		BaseURL: cfg.LocalURL(), Token: cfg.Token, Version: version,
		Start: func() error { return startServerInBackground(home) },
	}
	if managed {
		o.Service = svc
	}
	return o
}

// restartServer stops the local server, and its Postgres if it has one, and
// starts this version, through the app's service if that is registered.
func restartServer(ctx context.Context, home string, cfg *config.Config) error {
	if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
		return err
	}
	svc := appService()
	managed := svc != nil && svc.Registered()
	if r, ok := svc.(restarter); ok && managed {
		// -k also ends a copy that is still shutting down, which a plain
		// kickstart would leave to exit cleanly and not restart.
		if err := r.Restart(); err != nil {
			return fmt.Errorf("restart the app's service: %w", err)
		}
	}
	return localserver.Ensure(ctx, ensureOptions(home, cfg, svc, managed))
}

// serviceCmd is `todo server enable | disable` (Windows app, W2).
func serviceCmd(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("server "+args[0], flag.ExitOnError)
	exe := fs.String("exe", "", "program the task runs (default: todow.exe next to todo.exe)")
	fs.Parse(args[1:])

	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if args[0] == "disable" {
		if cfg.Mode == config.ModeLocal {
			// Cleanly first; ending the task would end Postgres at once.
			if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
				return err
			}
		}
		removed, err := disableService()
		if err != nil {
			return err
		}
		if cfg.Mode == config.ModeLocal {
			if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
				return err
			}
		}
		if removed {
			fmt.Printf("Removed the scheduled task %q.\n", taskName())
		} else {
			fmt.Println("The scheduled task wasn't set up.")
		}
		return nil
	}

	if cfg.Mode != config.ModeLocal {
		return fmt.Errorf("connection mode is remote (%s); there is no local server to run. Switch with `todo config set mode local`", cfg.ServerURL)
	}
	if *exe == "" {
		if *exe, err = serviceExe(); err != nil {
			return err
		}
	}
	if abs, err := filepath.Abs(*exe); err == nil {
		*exe = abs
	}
	// Whatever runs on the port now isn't run by the task; stop it so the
	// task's copy can take the port (Mac plan B2).
	if err := stopAndWait(ctx, cfg.LocalURL(), cfg.Token); err != nil {
		return err
	}
	if err := enableService(*exe); err != nil {
		return err
	}
	if err := localserver.Ensure(ctx, localserver.Options{
		BaseURL: cfg.LocalURL(), Token: cfg.Token, Version: version, Service: appService(),
	}); err != nil {
		return err
	}
	fmt.Printf("Scheduled task %q runs %s at log on. The server is running.\n", taskName(), *exe)
	return nil
}

// stopServerAndDatabase stops the local server and waits until its Postgres
// has exited too, so that the program files can be replaced (updates) or the
// data deleted (uninstall). The server stops answering before Postgres is
// down; localpg.Stop waits for the server to let go of the database, and
// stops a Postgres that a killed server left behind.
func stopServerAndDatabase(ctx context.Context, home string, cfg *config.Config) error {
	if err := stopAndWait(ctx, cfg.LocalURL(), cfg.Token); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := localpg.Stop(ctx, home); err != nil {
		return fmt.Errorf("stop the local database: %w", err)
	}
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
