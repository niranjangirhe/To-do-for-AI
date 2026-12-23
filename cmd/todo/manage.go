package main

// Commands that set up and manage an install: `todo setup`, `todo status`,
// `todo config`, `todo uninstall`. The desktop apps call these, so the logic
// lives here once (docs/MAC-APP-PLAN.md D1).

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/agents"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// cliLinks are where the app puts the `todo` command (MAC-APP-PLAN D4).
// On Windows it is a copy, not a link (WINDOWS-APP-PLAN B2).
func cliLinks() []string {
	if runtime.GOOS == "windows" {
		if d := windowsBinDir(); d != "" {
			return []string{filepath.Join(d, "todo.exe")}
		}
		return nil
	}
	links := []string{"/usr/local/bin/todo"}
	if h, err := os.UserHomeDir(); err == nil {
		links = append(links, filepath.Join(h, ".local", "bin", "todo"))
	}
	return links
}

// stableTodoPath is the path agent configs should run: a CLI link that
// points at this binary if there is one (so updating or moving the app
// doesn't break agent configs), else this binary itself.
func stableTodoPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	for _, l := range cliLinks() {
		if runtime.GOOS == "windows" {
			// The installed copy; `todo cli install` keeps it current.
			if _, err := os.Stat(l); err == nil {
				return l, nil
			}
			continue
		}
		if t, err := filepath.EvalSymlinks(l); err == nil && t == real {
			return l, nil
		}
	}
	return real, nil
}

// --- todo setup ---

const setupUsage = `Usage:
  todo setup <agent>... [--command path] [--force]   add the To-do for AI MCP bridge to agents
  todo setup --remove <agent>...                     remove it
  todo setup --status [--json]                       show each agent

Agents: %s, or "all" (the installed ones).
`

func setupCmd(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprintf(os.Stderr, setupUsage, strings.Join(agents.IDs, ", ")) }
	remove := fs.Bool("remove", false, "remove our entry instead of adding it")
	status := fs.Bool("status", false, "show each agent's status")
	asJSON := fs.Bool("json", false, "with --status: print JSON")
	command := fs.String("command", "", "todo path the agents should run (default: the `todo` link on the PATH, else this binary)")
	force := fs.Bool("force", false, "write the config even if the agent doesn't look installed")
	fs.Parse(reorderFlags(args, map[string]bool{"command": true}))

	env, err := agents.Default()
	if err != nil {
		return err
	}
	if *status {
		all := env.StatusAll()
		if *asJSON {
			return printJSON(all)
		}
		for _, st := range all {
			fmt.Println(agentLine(st))
		}
		return nil
	}

	ids := fs.Args()
	if len(ids) == 0 {
		fs.Usage()
		os.Exit(2)
	}
	explicit := true
	if len(ids) == 1 && ids[0] == "all" {
		ids, explicit = agents.IDs, false
	}

	todo := *command
	if todo == "" {
		if todo, err = stableTodoPath(); err != nil {
			return err
		}
		if strings.Contains(todo, "go-build") {
			return errors.New("this is a `go run` build in a temp folder; pass --command with the path of an installed todo")
		}
	}

	var failed []string
	for _, id := range ids {
		name := agents.DisplayName(id)
		var changed bool
		if *remove {
			changed, err = env.Remove(id)
		} else {
			changed, err = env.Setup(id, todo, *force)
		}
		switch {
		case errors.Is(err, agents.ErrNotInstalled) && !explicit:
			fmt.Printf("–  %s: not installed, skipped\n", name)
		case err != nil:
			fmt.Printf("✗  %s: %v\n", name, err)
			failed = append(failed, id)
		case *remove && changed:
			fmt.Printf("✓  %s: removed\n", name)
		case *remove:
			fmt.Printf("–  %s: wasn't set up\n", name)
		case changed:
			fmt.Printf("✓  %s: set up (restart it to load To-do for AI)\n", name)
		default:
			fmt.Printf("✓  %s: already set up\n", name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("couldn't change %s", strings.Join(failed, ", "))
	}
	return nil
}

func agentLine(st agents.Status) string {
	switch {
	case st.Problem != "":
		return fmt.Sprintf("!  %-15s %s", st.Name, st.Problem)
	case st.Configured:
		return fmt.Sprintf("✓  %-15s %s %s  (%s)", st.Name, st.Command, strings.Join(st.Args, " "), st.ConfigPath)
	case st.Installed:
		return fmt.Sprintf("○  %-15s not set up: todo setup %s", st.Name, st.Agent)
	default:
		return fmt.Sprintf("–  %-15s not installed", st.Name)
	}
}

// reorderFlags moves flags before positional arguments, so
// `todo setup codex --force` works like `todo setup --force codex`.
// valued lists the flags that take a value.
func reorderFlags(args []string, valued map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if valued[name] && !strings.Contains(name, "=") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

// --- todo status ---

type statusReport struct {
	Version       string          `json:"version"`
	Schema        int             `json:"schema"`
	DataFolder    string          `json:"data_folder"`
	Mode          string          `json:"mode"`
	Database      string          `json:"database,omitempty"`       // "local", or the online database's host
	Provider      string          `json:"provider,omitempty"`       // "Neon", "Supabase", if the database is there
	OnlineAddress string          `json:"online_address,omitempty"` // in use or used before; without the password
	ServerURL     string          `json:"server_url"`
	Running       bool            `json:"running"`
	ServerVersion string          `json:"server_version,omitempty"`
	ServerSchema  int             `json:"server_schema,omitempty"`
	Managed       bool            `json:"managed"`               // the desktop app's service runs the local server
	ServiceExe    string          `json:"service_exe,omitempty"` // Windows: the program the scheduled task runs
	Problem       string          `json:"problem,omitempty"`
	ProblemDetail string          `json:"problem_detail,omitempty"`
	CLI           string          `json:"cli,omitempty"` // the `todo` link agents run, if installed
	Agents        []agents.Status `json:"agents"`
}

func statusCmd(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON (for the desktop app)")
	fs.Parse(args)

	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	base, _ := cfg.Endpoint()
	r := statusReport{
		Version: version, Schema: store.LatestVersion(), DataFolder: home,
		Mode: cfg.Mode, ServerURL: base,
	}
	if svc := appService(); svc != nil && cfg.Mode == config.ModeLocal {
		r.Managed = svc.Registered()
	}
	if p, ok := appService().(interface{ Program() string }); ok {
		r.ServiceExe = p.Program()
	}
	if cfg.Mode == config.ModeLocal {
		r.Database = databaseLabel(cfg)
		r.Provider = store.Provider(r.Database)
	}
	if a := cfg.OnlineDatabase(); a != "" {
		r.OnlineAddress = store.WithoutPassword(a)
	}
	if h, err := localserver.Probe(ctx, base); err == nil {
		r.Running, r.ServerVersion, r.ServerSchema = true, h.Version, h.Schema
		r.Problem, r.ProblemDetail = h.Problem, h.ProblemDetail
		if localserver.NeedsRestart(h.Version, version) {
			r.ProblemDetail = ""
			r.Problem = fmt.Sprintf("the server is version %s, this todo is %s", h.Version, version)
		}
	} else if cfg.Mode == config.ModeRemote {
		r.Problem = fmt.Sprintf("can't reach %s", base)
	}
	if p, err := stableTodoPath(); err == nil && p != "" {
		for _, l := range cliLinks() {
			if p == l {
				r.CLI = l
			}
		}
	}
	if env, err := agents.Default(); err == nil {
		r.Agents = env.StatusAll()
	}

	if *asJSON {
		return printJSON(r)
	}
	fmt.Printf("todo %s (schema v%d)\n", r.Version, r.Schema)
	fmt.Printf("Data folder: %s\n", r.DataFolder)
	state := "not running (starts when an agent or `todo open` needs it)"
	if r.Running {
		state = "running, version " + r.ServerVersion
	}
	if r.Managed {
		state += ", run by the To-do for AI app"
	}
	fmt.Printf("Server: %s · %s · %s\n", r.Mode, r.ServerURL, state)
	if r.Database != "" {
		fmt.Printf("Database: %s\n", r.Database)
	}
	if r.Problem != "" {
		fmt.Printf("Problem: %s\n", r.Problem)
	}
	if r.CLI != "" {
		fmt.Printf("Command: %s\n", r.CLI)
	}
	fmt.Println("Agents:")
	for _, st := range r.Agents {
		fmt.Println("  " + agentLine(st))
	}
	return nil
}

// databaseLabel says where the list is kept, without the password.
func databaseLabel(cfg *config.Config) string {
	if cfg.DatabaseURL == "" {
		return "local"
	}
	if host, err := databaseHost(cfg); err == nil {
		return host
	}
	return "online (the address isn't valid)"
}

// --- todo config ---

const configUsage = `Usage:
  todo config show [--json]
  todo config set mode local
  todo config set mode remote --url https://server --token TOKEN [--no-check]
  todo config set user-name NAME
  todo config test --url https://server --token TOKEN
  todo config set database local|online …     where the list is kept
  todo config test database local|online …

Instead of --token, --token-stdin reads the token from standard input
(keeps it out of the process list).
`

func configCmd(ctx context.Context, home string, args []string) error {
	usage := func() error { fmt.Fprint(os.Stderr, configUsage); os.Exit(2); return nil }
	if len(args) == 0 {
		return usage()
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if len(args) > 1 && args[1] == "database" {
		switch args[0] {
		case "set":
			return setDatabaseCmd(ctx, home, cfg, args[2:])
		case "test":
			return testDatabaseCmd(ctx, home, cfg, args[2:])
		}
	}
	switch args[0] {
	case "show":
		fs := flag.NewFlagSet("config show", flag.ExitOnError)
		asJSON := fs.Bool("json", false, "print JSON (tokens left out)")
		fs.Parse(args[1:])
		base, _ := cfg.Endpoint()
		out := struct {
			Mode      string `json:"mode"`
			ServerURL string `json:"server_url"`
			Database  string `json:"database"`
			Port      int    `json:"port"`
			UserName  string `json:"user_name"`
			File      string `json:"file"`
		}{cfg.Mode, base, databaseLabel(cfg), cfg.Port, cfg.UserName, config.Path(home)}
		if *asJSON {
			return printJSON(out)
		}
		fmt.Printf("mode       %s\nserver     %s\ndatabase   %s\nport       %d\nuser name  %s\nfile       %s\n", out.Mode, out.ServerURL, out.Database, out.Port, out.UserName, out.File)
		return nil
	case "set":
		if len(args) < 3 {
			return usage()
		}
	case "test":
		fs := flag.NewFlagSet("config test", flag.ExitOnError)
		u := fs.String("url", cfg.ServerURL, "server URL")
		tok := fs.String("token", "", "access token (default: the saved one)")
		tokStdin := fs.Bool("token-stdin", false, "read the token from standard input")
		fs.Parse(args[1:])
		token, err := readToken(*tok, *tokStdin, cfg.RemoteToken)
		if err != nil {
			return err
		}
		next := *cfg
		next.Mode, next.ServerURL, next.RemoteToken = config.ModeRemote, strings.TrimRight(strings.TrimSpace(*u), "/"), token
		if err := next.Validate(); err != nil {
			return err
		}
		if token == "" {
			return errors.New("--token or --token-stdin is required")
		}
		if err := checkRemote(ctx, next.ServerURL, token); err != nil {
			return err
		}
		fmt.Printf("OK: %s answers and accepts the token.\n", next.ServerURL)
		return nil
	default:
		return usage()
	}

	switch key, val, rest := args[1], args[2], args[3:]; key {
	case "user-name", "user_name":
		cfg.UserName = strings.TrimSpace(val)
		if cfg.UserName == "" {
			return errors.New("user name can't be empty")
		}
	case "mode":
		switch val {
		case config.ModeLocal:
			cfg.Mode = config.ModeLocal
		case config.ModeRemote:
			fs := flag.NewFlagSet("config set mode remote", flag.ExitOnError)
			u := fs.String("url", cfg.ServerURL, "server URL, e.g. https://todo.example.com")
			tok := fs.String("token", "", "access token for that server (default: the saved one)")
			tokStdin := fs.Bool("token-stdin", false, "read the token from standard input")
			noCheck := fs.Bool("no-check", false, "don't check the server answers first")
			fs.Parse(rest)
			token, err := readToken(*tok, *tokStdin, cfg.RemoteToken)
			if err != nil {
				return err
			}
			next := *cfg
			next.Mode, next.ServerURL, next.RemoteToken = config.ModeRemote, strings.TrimRight(strings.TrimSpace(*u), "/"), token
			if err := next.Validate(); err != nil {
				return err
			}
			if next.RemoteToken == "" {
				return errors.New("--token is required for remote mode")
			}
			if !*noCheck {
				if err := checkRemote(ctx, next.ServerURL, next.RemoteToken); err != nil {
					return fmt.Errorf("%w; pass --no-check to save it anyway", err)
				}
			}
			was := cfg.Mode
			*cfg = next
			if was == config.ModeLocal {
				stopLocalServer(ctx, cfg)
			}
		default:
			return fmt.Errorf("mode must be %q or %q", config.ModeLocal, config.ModeRemote)
		}
	default:
		return fmt.Errorf("unknown setting %q\n\n%s", key, configUsage)
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := cfg.Save(home); err != nil {
		return err
	}
	base, _ := cfg.Endpoint()
	fmt.Printf("Saved. Mode: %s · %s. Agents follow on their next request; no agent config changes needed.\n", cfg.Mode, base)
	return nil
}

// readToken picks the token from standard input, --token, or the saved one.
func readToken(flagVal string, fromStdin bool, saved string) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("--token-stdin: no token on standard input")
		}
		return strings.TrimSpace(line), nil
	}
	if t := strings.TrimSpace(flagVal); t != "" {
		return t, nil
	}
	return saved, nil
}

// checkRemote makes sure a To-do for AI server answers at base and accepts token.
func checkRemote(ctx context.Context, base, token string) error {
	if _, err := localserver.Probe(ctx, base); err != nil {
		return fmt.Errorf("no To-do for AI server answers at %s (%v)", base, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/projects", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach %s: %w", base, err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("the server at %s rejected the token", base)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the server at %s answered %s", base, resp.Status)
	}
	return nil
}

// stopLocalServer stops the local server if one is running, e.g. after
// switching to remote mode. Errors are only reported.
func stopLocalServer(ctx context.Context, cfg *config.Config) {
	if _, err := localserver.Probe(ctx, cfg.LocalURL()); err != nil {
		return
	}
	if err := localserver.Stop(ctx, cfg.LocalURL(), cfg.Token); err != nil {
		fmt.Fprintf(os.Stderr, "note: couldn't stop the local server: %v\n", err)
	}
}

// --- todo uninstall ---

// windowsSideBySide reports a Windows copy run with its own data folder
// (TODO_FOR_AI_HOME), as in testing. Agent entries, the todo command on the
// PATH and the scheduled task are one per user and belong to the default
// data folder, so such a copy leaves them alone.
func windowsSideBySide() bool {
	return runtime.GOOS == "windows" && os.Getenv("TODO_FOR_AI_HOME") != ""
}

// uninstallSideBySide stops the server of this data folder and, if asked,
// deletes the folder; nothing else.
func uninstallSideBySide(ctx context.Context, home string, deleteData bool) error {
	fmt.Println("TODO_FOR_AI_HOME is set: agent entries, the todo command and the scheduled task are left alone.")
	if cfg, err := config.Load(home); err == nil && cfg.Mode == config.ModeLocal {
		if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
			return err
		}
	}
	if !deleteData {
		fmt.Printf("Your items are kept in %s.\n", home)
		return nil
	}
	if err := localpg.Stop(ctx, home); err != nil {
		return err
	}
	if err := removeDataFolder(home); err != nil {
		return err
	}
	fmt.Printf("✓  deleted %s\n", home)
	return nil
}

func uninstallCmd(ctx context.Context, home string, args []string) error {
	flags := flag.NewFlagSet("uninstall", flag.ExitOnError)
	deleteData := flags.Bool("delete-data", false, "also delete all items, settings and logs")
	yes := flags.Bool("yes", false, "with --delete-data: don't ask to confirm")
	flags.Parse(args)

	if *deleteData && !*yes {
		fmt.Printf("This deletes every item, setting and log in %s. It can't be undone.\nType \"delete\" to confirm: ", home)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "delete" {
			return errors.New("cancelled; nothing was changed")
		}
	}

	if windowsSideBySide() {
		return uninstallSideBySide(ctx, home, *deleteData)
	}

	var problems []string
	if env, err := agents.Default(); err == nil {
		for _, id := range agents.IDs {
			changed, err := env.Remove(id)
			switch {
			case err != nil:
				problems = append(problems, fmt.Sprintf("%s: %v", agents.DisplayName(id), err))
			case changed:
				fmt.Printf("✓  removed from %s\n", agents.DisplayName(id))
			}
		}
	}

	if runtime.GOOS == "windows" {
		// Stop the server cleanly first: ending the task ends the server and
		// its Postgres at once (job object), which is safe but skips a clean
		// database shutdown.
		if cfg, err := config.Load(home); err == nil && cfg.Mode == config.ModeLocal {
			stopServerAndDatabase(ctx, home, cfg)
		}
		// Then the task, so nothing starts the server again or holds todow.exe.
		removed, err := disableService()
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("scheduled task: %v", err))
		case removed:
			fmt.Printf("✓  removed the scheduled task %q\n", taskName())
		}
	}
	if cfg, err := config.Load(home); err == nil {
		// Wait, Postgres too: Windows won't delete files that are open.
		if err := stopServerAndDatabase(ctx, home, cfg); err != nil {
			problems = append(problems, err.Error())
		}
	}

	if runtime.GOOS == "windows" {
		removed, err := removeCLIWindows()
		switch {
		case err != nil:
			problems = append(problems, err.Error())
		case removed:
			fmt.Printf("✓  removed %s and its PATH entry\n", windowsBinDir())
		}
	}
	for _, l := range cliLinks() {
		removed, err := removeAppLink(l)
		switch {
		case errors.Is(err, fs.ErrPermission):
			problems = append(problems, fmt.Sprintf("no permission to remove %s; run: sudo rm %s", l, l))
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s: %v", l, err))
		case removed:
			fmt.Printf("✓  removed %s\n", l)
		}
	}
	if userHome, err := os.UserHomeDir(); err == nil {
		removed, err := removeFromZprofile(userHome, filepath.Join(userHome, ".local", "bin"))
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("~/.zprofile: %v", err))
		case removed:
			fmt.Println("✓  removed the PATH line it added to ~/.zprofile")
		}
	}

	if *deleteData {
		// Postgres must be gone before its files are.
		if err := localpg.Stop(ctx, home); err != nil {
			problems = append(problems, fmt.Sprintf("couldn't stop the local database, so nothing in %s was deleted: %v", home, err))
		} else if err := removeDataFolder(home); err != nil {
			problems = append(problems, err.Error())
		} else {
			fmt.Printf("✓  deleted %s\n", home)
		}
	} else {
		fmt.Printf("Your items are kept in %s (use --delete-data to delete them).\n", home)
	}

	if len(problems) > 0 {
		return fmt.Errorf("finished with problems:\n  %s", strings.Join(problems, "\n  "))
	}
	return nil
}

// removeAppLink removes path only if it is a symlink into an app bundle
// (what the desktop app creates). Plain files, such as a `make install`
// copy, are left alone.
func removeAppLink(path string) (bool, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || st.Mode()&fs.ModeSymlink == 0 {
		return false, err
	}
	target, err := os.Readlink(path)
	if err != nil || !strings.Contains(target, ".app/Contents/") {
		return false, err
	}
	return true, os.Remove(path)
}

// removeDataFolder deletes home after checking it really is our data folder.
func removeDataFolder(home string) error {
	abs, err := filepath.Abs(home)
	if err != nil {
		return err
	}
	userHome, _ := os.UserHomeDir()
	_, cfgErr := os.Stat(config.Path(abs))
	_, dbErr := os.Stat(localpg.Dir(abs))
	if abs == "/" || abs == userHome || (cfgErr != nil && dbErr != nil) {
		return fmt.Errorf("%s doesn't look like a To-do for AI data folder; not deleting it", abs)
	}
	return os.RemoveAll(abs)
}
