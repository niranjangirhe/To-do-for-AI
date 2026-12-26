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
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
			return []string{filepath.Join(d, "todo.exe"), filepath.Join(oldWindowsBinDir(), "todo.exe")}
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
  todo setup <agent>... [--command path] [--force]   add the Fetchup MCP bridge to agents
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
			fmt.Printf("✓  %s: set up (restart it to load Fetchup)\n", name)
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
	case st.NeedsGuide:
		return fmt.Sprintf("✓  %-15s set up; add the guide for agents with: todo setup %s", st.Name, st.Agent)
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
	Database      string          `json:"database"`                 // "local", or the online database's host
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

	sync string // how the exchange with the online list is going, in words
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
		Database: databaseLabel(cfg), ServerURL: base,
	}
	r.Provider = store.Provider(r.Database)
	if svc := appService(); svc != nil {
		r.Managed = svc.Registered()
	}
	if p, ok := appService().(interface{ Program() string }); ok {
		r.ServiceExe = p.Program()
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
		} else if h.Problem == "" && cfg.DatabaseURL != "" {
			var state struct {
				On      bool   `json:"on"`
				Line    string `json:"line"`
				Problem string `json:"problem"`
				Needs   []any  `json:"needs_you"`
			}
			if json.Unmarshal(syncState(ctx, cfg), &state) == nil && state.On {
				r.sync = strings.TrimSpace(state.Line + " " + state.Problem)
				if r.sync == "" {
					r.sync = "up to date"
				}
				if n := len(state.Needs); n > 0 {
					r.sync += fmt.Sprintf(" · %d need you: open the app", n)
				}
			}
		}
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
		state += ", run by the Fetchup app"
	}
	fmt.Printf("Server: %s · %s\n", r.ServerURL, state)
	fmt.Printf("Database: %s\n", r.Database)
	if r.sync != "" {
		fmt.Printf("Sync: %s\n", r.sync)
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
  todo config set user-name NAME
  todo config set database local|online …     where the list is kept
  todo config test database local|online …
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
		asJSON := fs.Bool("json", false, "print JSON (the token left out)")
		fs.Parse(args[1:])
		base, _ := cfg.Endpoint()
		out := struct {
			ServerURL string `json:"server_url"`
			Database  string `json:"database"`
			Port      int    `json:"port"`
			UserName  string `json:"user_name"`
			File      string `json:"file"`
		}{base, databaseLabel(cfg), cfg.Port, cfg.UserName, config.Path(home)}
		if *asJSON {
			return printJSON(out)
		}
		fmt.Printf("server     %s\ndatabase   %s\nport       %d\nuser name  %s\nfile       %s\n", out.ServerURL, out.Database, out.Port, out.UserName, out.File)
		return nil
	case "set":
		if len(args) < 3 {
			return usage()
		}
	default:
		return usage()
	}

	switch key, val := args[1], args[2]; key {
	case "user-name", "user_name":
		cfg.UserName = strings.TrimSpace(val)
		if cfg.UserName == "" {
			return errors.New("user name can't be empty")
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
	fmt.Println("Saved.")
	return nil
}

// --- todo uninstall ---

// windowsSideBySide reports a Windows copy run with its own data folder
// (FETCHUP_HOME), as in testing. Agent entries, the todo command on the
// PATH and the scheduled task are one per user and belong to the default
// data folder, so such a copy leaves them alone.
func windowsSideBySide() bool {
	return runtime.GOOS == "windows" && config.HomeOverride() != ""
}

// uninstallSideBySide stops the server of this data folder and, if asked,
// deletes the folder; nothing else.
func uninstallSideBySide(ctx context.Context, home string, deleteData bool) error {
	fmt.Println("FETCHUP_HOME is set: agent entries, the todo command and the background service are left alone.")
	if err := stopForUninstall(ctx, home); err != nil {
		return err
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
	config.RemoveOldLinks(home)
	fmt.Printf("✓  deleted %s\n", home)
	return nil
}

// stopForUninstall stops the server and database of this data folder. It
// only looks at settings that exist: config.Load writes new ones when there
// are none, and Windows runs `todo uninstall` once more after the app has
// deleted everything, which would bring the folder back.
func stopForUninstall(ctx context.Context, home string) error {
	if _, err := os.Stat(config.Path(home)); err != nil {
		return localpg.Stop(ctx, home)
	}
	cfg, err := config.Load(home)
	if err != nil {
		return nil
	}
	return stopServerAndDatabase(ctx, home, cfg)
}

func uninstallCmd(ctx context.Context, home string, args []string) error {
	flags := flag.NewFlagSet("uninstall", flag.ExitOnError)
	deleteData := flags.Bool("delete-data", false, "also delete all items, settings and logs")
	yes := flags.Bool("yes", false, "with --delete-data: don't ask to confirm")
	discard := flags.Bool("discard-unsent", false, "with --delete-data: also delete changes that aren't online yet")
	flags.Parse(args)

	online := "" // read now: the data folder may be gone at the end
	if _, err := os.Stat(config.Path(home)); err == nil {
		if cfg, err := config.Load(home); err == nil {
			online = onlineStays(cfg)
			// Before anything is removed.
			if *deleteData && !*discard {
				if err := refuseToLose(ctx, home, cfg); err != nil {
					return fmt.Errorf("%w Nothing was removed. To delete them, add --discard-unsent", err)
				}
			}
		}
	}
	if *deleteData && !*yes {
		fmt.Printf("This deletes every item, setting and log in %s. It can't be undone.\n%sType \"delete\" to confirm: ", home, online)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "delete" {
			return errors.New("cancelled; nothing was changed")
		}
	}

	// A copy with a data folder of its own, as in testing: the agent entries
	// and the todo command belong to the installed app.
	if config.HomeOverride() != "" {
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
		stopForUninstall(ctx, home)
		// Then the task, so nothing starts the server again or holds todow.exe.
		removed, err := disableService()
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("scheduled task: %v", err))
		case removed:
			fmt.Printf("✓  removed the scheduled task %q\n", taskName())
		}
	}
	// Wait, Postgres too: Windows won't delete files that are open.
	if err := stopForUninstall(ctx, home); err != nil {
		problems = append(problems, err.Error())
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
			config.RemoveOldLinks(home)
			fmt.Printf("✓  deleted %s\n", home)
			fmt.Print(online)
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
	if _, err := os.Stat(abs); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	userHome, _ := os.UserHomeDir()
	_, cfgErr := os.Stat(config.Path(abs))
	_, dbErr := os.Stat(localpg.Dir(abs))
	if abs == "/" || abs == userHome || (cfgErr != nil && dbErr != nil) {
		return fmt.Errorf("%s doesn't look like a Fetchup data folder; not deleting it", abs)
	}
	return os.RemoveAll(abs)
}
