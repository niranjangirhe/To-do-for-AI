// Command todo is To-do for AI: the background server, the MCP stdio
// bridge, and (next) the CLI, in one binary. The desktop app bundles it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/niranjangirhe/To-do-for-AI/internal/bridge"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `To-do for AI

Usage:
  todo serve [--addr host:port] [--quiet]   run the server (MCP at /mcp)
  todo mcp [--agent name]                   MCP over stdio for agents; forwards to the server
  todo version

Data folder: %s (override with TODO_FOR_AI_HOME)
`

func main() {
	home, err := config.Home()
	if err != nil {
		fatal(err)
	}
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, usage, home)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "version", "--version", "-v":
		fmt.Printf("todo %s (schema v%d)\n", version, store.LatestVersion())
	case "serve":
		err = serve(ctx, home, args)
	case "mcp":
		err = runBridge(ctx, home, args)
	case "help", "--help", "-h":
		fmt.Printf(usage, home)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n"+usage, cmd, home)
		os.Exit(2)
	}
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "todo:", err)
	os.Exit(1)
}

func serve(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "", "listen address (default 127.0.0.1:<port from config.toml>)")
	quiet := fs.Bool("quiet", false, "log warnings and errors only")
	fs.Parse(args)

	level := slog.LevelInfo
	if *quiet {
		level = slog.LevelWarn
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if *addr == "" {
		*addr = "127.0.0.1:" + strconv.Itoa(cfg.Port)
	}
	db, err := store.Open(ctx, config.DBPath(home))
	if err != nil {
		return err
	}
	defer db.Close()

	h, err := server.Handler(core.New(db), server.Options{Token: cfg.Token, Version: version, Logger: log})
	if err != nil {
		return err
	}
	err = server.Serve(ctx, *addr, h, log)
	if errors.Is(err, server.ErrAlreadyRunning) {
		log.Info("already running", "addr", *addr)
		return nil
	}
	return err
}

func runBridge(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	agent := fs.String("agent", "", "agent name recorded as the author (default: the name the agent reports)")
	fs.Parse(args)

	// stdout carries MCP messages; logs go to a file.
	logOut := io.Discard
	if err := os.MkdirAll(config.LogDir(home), 0o700); err == nil {
		if f, err := os.OpenFile(filepath.Join(config.LogDir(home), "bridge.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			defer f.Close()
			logOut = f
		}
	}
	log := slog.New(slog.NewTextHandler(logOut, nil)).With("pid", os.Getpid())

	return bridge.Run(ctx, bridge.Options{
		Home:        home,
		Version:     version,
		Agent:       *agent,
		StartServer: func() error { return startServerInBackground(home) },
		In:          os.Stdin,
		Out:         os.Stdout,
		Logger:      log,
	})
}

// startServerInBackground runs `todo serve` detached from this process, so
// it keeps running after the agent that started the bridge exits.
func startServerInBackground(home string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.LogDir(home), 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(config.LogDir(home), "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, "serve", "--quiet")
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Env = os.Environ()
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
