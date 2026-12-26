// Command todo is Fetchup: the background server, the MCP stdio
// bridge, and (next) the CLI, in one binary. The desktop app bundles it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/niranjangirhe/To-do-for-AI/internal/agents"
	"github.com/niranjangirhe/To-do-for-AI/internal/bridge"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Fetchup

Usage:
  todo serve [--addr host:port] [--quiet]   run the server (MCP at /mcp)
  todo server start | stop | restart        control the local server
  todo server enable | disable              Windows: run it at log on (scheduled task)
  todo mcp [--agent name]                   MCP over stdio for agents; forwards to the server
  todo open [item-id] [--print]             open the web viewer (signs the browser in)
  todo add <title> [--summary …] [--json]   add a to-do
  todo setup <agent|all>                    add the MCP bridge to Claude Code, Codex, Antigravity
  todo status [--json]                      server, database and agents
  todo config show | set | test …           database, user name
  todo copy --from local|online             copy to-dos from another list of yours
  todo cli install [--user]                 put the todo command on the PATH
  todo restore <file> --to local|online     put a backup back into an empty list
  todo sync                                 exchange changes with the online list now
  todo reset [--yes]                        start over with an empty list on this computer
  todo uninstall [--delete-data]            remove agent entries and the CLI link
  todo version

Data folder: %s (override with FETCHUP_HOME)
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
	case "server":
		err = serverCmd(ctx, home, args)
	case "mcp":
		err = runBridge(ctx, home, args)
	case "open":
		err = openViewer(ctx, home, args)
	case "add":
		err = addCmd(ctx, home, args)
	case "cli":
		err = cliCmd(args)
	case "setup":
		err = setupCmd(args)
	case "status":
		err = statusCmd(ctx, home, args)
	case "config":
		err = configCmd(ctx, home, args)
	case "copy":
		err = copyCmd(ctx, home, args)
	case "restore":
		err = restoreCmd(ctx, home, args)
	case "sync":
		err = syncCmd(ctx, home, args)
	case "reset":
		err = resetCmd(ctx, home, args)
	case "uninstall":
		err = uninstallCmd(ctx, home, args)
	case "help", "--help", "-h":
		fmt.Printf(usage, home)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n"+usage, cmd, home)
		os.Exit(2)
	}
	if errors.As(err, new(silentError)) {
		os.Exit(1)
	}
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "todo:", err)
	os.Exit(1)
}

func serve(ctx context.Context, home string, args []string) (err error) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "", "listen address (default 127.0.0.1:<port from config.toml>)")
	quiet := fs.Bool("quiet", false, "log warnings and errors only")
	service := fs.Bool("service", false, "run by the desktop app's system service: log to the logs folder")
	fs.Parse(args)

	home, moveErr := adoptHome(ctx, home, *addr)

	level := slog.LevelInfo
	if *quiet {
		level = slog.LevelWarn
	}
	var logOut io.Writer = os.Stderr
	if *service {
		// launchd discards stderr unless the plist names an absolute path,
		// which a bundled plist can't know.
		if f, err := openServerLog(home); err == nil {
			defer f.Close()
			logOut = f
		}
	}
	log := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level}))
	if moveErr != nil {
		log.Warn("the data folder keeps its old name for now", "folder", home, "err", moveErr)
	}
	if *service {
		// main prints the error to stderr, which nobody sees here.
		defer func() {
			if err != nil {
				log.Error("the server ended", "err", err)
			}
		}()
	}

	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if *service {
		// Windows: restart the server if it crashes (Task Scheduler won't).
		if handled, err := supervise(ctx, log); handled {
			return err
		}
	}
	if *addr == "" {
		*addr = "127.0.0.1:" + strconv.Itoa(cfg.Port)
	}
	// The port first: whoever has it is the one server of this data folder.
	ln, err := server.Listen(ctx, *addr)
	if errors.Is(err, server.ErrAlreadyRunning) {
		log.Info("already running", "addr", *addr)
		return nil
	}
	if err != nil {
		return err
	}
	ctx, shutdown := context.WithCancel(ctx)
	defer shutdown()
	opt := server.Options{
		Token: cfg.Token, Version: version, UserName: cfg.UserName,
		BaseURL: "http://" + *addr, Shutdown: shutdown, Logger: log, Agents: connectedAgents,
	}
	gate := server.NewGate(opt)
	if config.HomeOverride() == "" {
		go renameAgentEntries(log) // `claude mcp` can take seconds
	}
	closeDatabase := serveDatabase(ctx, home, cfg, gate, opt, log)
	err = server.Serve(ctx, ln, gate, log)
	shutdown()
	closeDatabase()
	return err
}

// adoptHome moves a data folder that still has its old name, and returns the
// folder to use. It does so before the log is opened, because Windows can't
// move a folder with an open file in it. While another server has the port,
// the folder is that one's, and stays.
func adoptHome(ctx context.Context, home, addr string) (string, error) {
	if !config.NeedsMove(home) {
		return config.MoveHome(home)
	}
	cfg, err := config.Load(home)
	if err != nil {
		return home, nil // serve reports it
	}
	if addr == "" {
		addr = "127.0.0.1:" + strconv.Itoa(cfg.Port)
	}
	ln, err := server.Listen(ctx, addr)
	if err != nil {
		return home, nil // so is this
	}
	defer ln.Close()
	if err := localpg.Stop(ctx, home); err != nil {
		return home, err
	}
	return config.MoveHome(home)
}

// renameAgentEntries gives entries and guides that older versions added to
// the agents their present name.
func renameAgentEntries(log *slog.Logger) {
	env, err := agents.Default()
	if err != nil {
		return
	}
	for _, id := range agents.IDs {
		if changed, err := env.Rename(id); err != nil {
			log.Warn("agent entry not renamed", "agent", id, "err", err)
		} else if changed {
			log.Warn("agent entry renamed; restart the agent to use it", "agent", id, "name", agents.ServerName)
		}
	}
}

// connectedAgents names the agents that have the bridge in their config.
func connectedAgents() []string {
	env, err := agents.Default()
	if err != nil {
		return nil
	}
	var names []string
	for _, st := range env.StatusAll() {
		if st.Configured {
			names = append(names, st.Name)
		}
	}
	return names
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

	// The app was updated: so is the guide it installed for this agent. Not
	// from a test copy with its own data folder.
	if *agent != "" && config.HomeOverride() == "" {
		if env, err := agents.Default(); err == nil && slices.Contains(agents.IDs, *agent) {
			if changed, err := env.RefreshSkill(*agent); err != nil {
				log.Warn("agent guide not updated", "err", err)
			} else if changed {
				log.Info("agent guide updated", "agent", *agent)
			}
		}
	}

	return bridge.Run(ctx, bridge.Options{
		Home:        home,
		Version:     version,
		Agent:       *agent,
		StartServer: func() error { return startServerInBackground(home) },
		Service:     appService(),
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
	logf, err := openServerLog(home)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, "serve", "--quiet")
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Env = os.Environ()
	detach(cmd)
	started, err := startDetached(cmd)
	if err != nil {
		return err
	}
	return started.Process.Release()
}

// openServerLog opens logs/server.log in the data folder for appending.
func openServerLog(home string) (*os.File, error) {
	if err := os.MkdirAll(config.LogDir(home), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(config.LogDir(home), "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// openViewer makes sure the server is running, gets a one-time sign-in
// link for the browser, and opens it.
func openViewer(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	printOnly := fs.Bool("print", false, "print the link instead of opening a browser")
	fs.Parse(args)
	next := "/"
	if id := strings.TrimSpace(fs.Arg(0)); id != "" {
		next = "/items/" + url.PathEscape(id)
	}

	base, token, err := endpoint(ctx, home)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/auth/link?next="+url.QueryEscape(next), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach the server at %s: %w", base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server at %s refused to create a sign-in link (%s); check the token in %s", base, resp.Status, config.Path(home))
	}
	var link struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&link); err != nil {
		return err
	}
	if *printOnly {
		fmt.Println(link.URL)
		return nil
	}
	if err := openBrowser(link.URL); err != nil {
		fmt.Println("Open this link within a minute:", link.URL)
	}
	return nil
}

func openBrowser(u string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	default:
		return exec.Command("xdg-open", u).Start()
	}
}
