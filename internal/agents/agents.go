// Package agents adds, checks and removes the `todo mcp` bridge in each
// agent's own MCP config: Claude Code, Codex and Antigravity.
//
// Edits are merge-only: only our one entry ("todo-for-ai") changes, every
// write is atomic, and the first time a file is changed a backup is kept
// next to it. Formats and paths are in docs/research/agents.md.
//
// The CLI (`todo setup`) and the desktop apps share this code.
package agents

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// ServerName is the name of our entry in every agent's config.
const ServerName = "todo-for-ai"

// BackupSuffix is added to a config file's name for the one-time backup.
const BackupSuffix = ".todo-for-ai.bak"

// Agent IDs.
const (
	ClaudeCode  = "claude-code"
	Codex       = "codex"
	Antigravity = "antigravity"
)

// IDs lists the supported agents in display order.
var IDs = []string{ClaudeCode, Codex, Antigravity}

// DisplayName is the agent's name for people.
func DisplayName(id string) string {
	switch id {
	case ClaudeCode:
		return "Claude Code"
	case Codex:
		return "Codex"
	case Antigravity:
		return "Antigravity"
	}
	return id
}

// Env is where to look. Zero fields get defaults from the real system; tests
// set them to temp folders and fakes.
type Env struct {
	HomeDir  string                                            // user's home folder
	AppDirs  []string                                          // where .app bundles are installed
	Getenv   func(string) string                               // environment
	LookPath func(string) (string, error)                      // find a command
	Run      func(name string, args ...string) ([]byte, error) // run a command, combined output
}

// Default returns an Env for the current user.
func Default() (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	return Env{HomeDir: home}.withDefaults(), nil
}

func (e Env) withDefaults() Env {
	if e.AppDirs == nil {
		e.AppDirs = []string{"/Applications", filepath.Join(e.HomeDir, "Applications")}
	}
	if e.Getenv == nil {
		e.Getenv = os.Getenv
	}
	if e.LookPath == nil {
		e.LookPath = lookPath(e.HomeDir)
	}
	if e.Run == nil {
		home := e.HomeDir
		e.Run = func(name string, args ...string) ([]byte, error) {
			cmd := exec.Command(name, args...)
			cmd.Env = append(os.Environ(), "PATH="+toolPath(home, filepath.Dir(name)))
			return cmd.CombinedOutput()
		}
	}
	return e
}

// lookPath finds a command on PATH, then in the usual install folders. Apps
// started from Finder get a minimal PATH without Homebrew or ~/.local/bin.
func lookPath(home string) func(string) (string, error) {
	return func(name string) (string, error) {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local")} {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return p, nil
			}
		}
		return "", exec.ErrNotFound
	}
}

// toolPath is PATH for commands we run, such as `claude` (a Node script
// that needs `node` on PATH). Apps started from Finder only get
// /usr/bin:/bin:/usr/sbin:/sbin, so add the command's own folder and the
// usual install folders.
func toolPath(home, cmdDir string) string {
	dirs := []string{cmdDir, "/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, ".local", "bin")}
	if p := os.Getenv("PATH"); p != "" {
		dirs = append(dirs, p)
	} else {
		dirs = append(dirs, "/usr/bin:/bin:/usr/sbin:/sbin")
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// Status is what `todo setup --status` reports for one agent.
type Status struct {
	Agent      string   `json:"agent"`
	Name       string   `json:"name"`
	Installed  bool     `json:"installed"`
	Configured bool     `json:"configured"` // our entry is present
	ConfigPath string   `json:"config_path"`
	Command    string   `json:"command,omitempty"` // what our entry runs
	Args       []string `json:"args,omitempty"`
	Problem    string   `json:"problem,omitempty"` // e.g. command missing, file unreadable
}

// entry is our server entry: the command and its arguments.
type entry struct {
	Command string
	Args    []string
}

// Entry returns the entry `Setup` writes for agent id.
func Entry(id, todoPath string) (command string, args []string) {
	return todoPath, []string{"mcp", "--agent", id}
}

// ErrNotInstalled is returned by Setup for an agent that isn't installed.
var ErrNotInstalled = errors.New("not installed")

// ErrUnknown is returned for an agent ID that isn't supported.
var ErrUnknown = fmt.Errorf("unknown agent (supported: %s)", strings.Join(IDs, ", "))

// Status reports whether agent id is installed and has our entry.
func (e Env) Status(id string) (Status, error) {
	e = e.withDefaults()
	st := Status{Agent: id, Name: DisplayName(id)}
	var cur *entry
	var err error
	switch id {
	case ClaudeCode:
		st.ConfigPath = e.claudeConfig()
		st.Installed = e.claudeInstalled()
		cur, err = readJSONEntry(st.ConfigPath)
	case Codex:
		st.ConfigPath = e.codexConfig()
		st.Installed = e.codexInstalled()
		cur, err = readCodexEntry(st.ConfigPath)
	case Antigravity:
		st.ConfigPath = e.antigravityConfig()
		st.Installed = e.antigravityInstalled()
		cur, err = readJSONEntry(st.ConfigPath)
	default:
		return st, fmt.Errorf("%q: %w", id, ErrUnknown)
	}
	if err != nil {
		st.Problem = err.Error()
		return st, nil
	}
	if cur != nil {
		st.Configured = true
		st.Command, st.Args = cur.Command, cur.Args
		if cur.Command == "" {
			// Connected straight to a server URL (e.g. a remote server added
			// by hand), not through the bridge. It works, but switching modes
			// in the app won't move it.
			st.Problem = fmt.Sprintf("connects to a server URL instead of the `todo mcp` bridge, so it won't follow the app's connection mode; `todo setup %s` switches it to the bridge", id)
		} else if _, err := os.Stat(cur.Command); err != nil {
			st.Problem = fmt.Sprintf("%s doesn't exist; run `todo setup %s` again", cur.Command, id)
		}
	}
	return st, nil
}

// StatusAll reports every supported agent.
func (e Env) StatusAll() []Status {
	out := make([]Status, 0, len(IDs))
	for _, id := range IDs {
		st, _ := e.Status(id)
		out = append(out, st)
	}
	return out
}

// Setup adds (or updates) our entry in agent id's config so it runs
// `<todoPath> mcp --agent <id>`. With force, the agent doesn't need to look
// installed. It reports whether anything changed.
func (e Env) Setup(id, todoPath string, force bool) (changed bool, err error) {
	e = e.withDefaults()
	if !filepath.IsAbs(todoPath) {
		return false, fmt.Errorf("the todo path must be absolute, got %q", todoPath)
	}
	st, err := e.Status(id)
	if err != nil {
		return false, err
	}
	if !st.Installed && !force {
		return false, fmt.Errorf("%s: %w (use --force to write its config anyway)", st.Name, ErrNotInstalled)
	}
	cmd, args := Entry(id, todoPath)
	want := entry{Command: cmd, Args: args}
	if st.Configured && st.Command == want.Command && slices.Equal(st.Args, want.Args) {
		return false, nil
	}
	switch id {
	case ClaudeCode:
		if claude, err := e.LookPath("claude"); err == nil {
			return true, e.claudeCLIAdd(claude, st.Configured, want)
		}
		return true, writeJSONEntry(st.ConfigPath, &want, true)
	case Codex:
		return true, writeCodexEntry(st.ConfigPath, &want)
	case Antigravity:
		return true, writeJSONEntry(st.ConfigPath, &want, false)
	}
	return false, fmt.Errorf("%q: %w", id, ErrUnknown)
}

// Remove deletes our entry from agent id's config. It reports whether
// anything changed.
func (e Env) Remove(id string) (changed bool, err error) {
	e = e.withDefaults()
	st, err := e.Status(id)
	if err != nil {
		return false, err
	}
	if !st.Configured {
		return false, nil
	}
	switch id {
	case ClaudeCode:
		if claude, err := e.LookPath("claude"); err == nil {
			if out, err := e.Run(claude, "mcp", "remove", "--scope", "user", ServerName); err != nil {
				return false, fmt.Errorf("claude mcp remove: %v: %s", err, strings.TrimSpace(string(out)))
			}
			return true, nil
		}
		return true, writeJSONEntry(st.ConfigPath, nil, true)
	case Codex:
		return true, writeCodexEntry(st.ConfigPath, nil)
	case Antigravity:
		return true, writeJSONEntry(st.ConfigPath, nil, false)
	}
	return false, fmt.Errorf("%q: %w", id, ErrUnknown)
}

// --- where each agent lives ---

func (e Env) exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (e Env) appInstalled(name string) bool {
	for _, d := range e.AppDirs {
		if e.exists(filepath.Join(d, name)) {
			return true
		}
	}
	return false
}

func (e Env) hasCommand(name string) bool {
	_, err := e.LookPath(name)
	return err == nil
}

// Claude Code keeps user-scope MCP servers in ~/.claude.json, or in
// $CLAUDE_CONFIG_DIR/.claude.json when that is set.
func (e Env) claudeConfig() string {
	if d := e.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json")
	}
	return filepath.Join(e.HomeDir, ".claude.json")
}

func (e Env) claudeInstalled() bool {
	return e.hasCommand("claude") || e.exists(e.claudeConfig()) || e.exists(filepath.Join(e.HomeDir, ".claude"))
}

// claudeCLIAdd uses Claude Code's own command, so we don't race the writes
// Claude Code makes to ~/.claude.json while it runs.
func (e Env) claudeCLIAdd(claude string, replace bool, want entry) error {
	if replace {
		if out, err := e.Run(claude, "mcp", "remove", "--scope", "user", ServerName); err != nil {
			return fmt.Errorf("claude mcp remove: %v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	args := append([]string{"mcp", "add", "--scope", "user", ServerName, "--", want.Command}, want.Args...)
	if out, err := e.Run(claude, args...); err != nil {
		return fmt.Errorf("claude mcp add: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (e Env) codexConfig() string {
	if d := e.Getenv("CODEX_HOME"); d != "" {
		return filepath.Join(d, "config.toml")
	}
	return filepath.Join(e.HomeDir, ".codex", "config.toml")
}

func (e Env) codexInstalled() bool {
	return e.hasCommand("codex") || e.exists(filepath.Dir(e.codexConfig())) || e.appInstalled("Codex.app")
}

// Antigravity moved its MCP config from ~/.gemini/antigravity/ to
// ~/.gemini/config/. Use the new place when that folder exists.
func (e Env) antigravityConfig() string {
	newDir := filepath.Join(e.HomeDir, ".gemini", "config")
	old := filepath.Join(e.HomeDir, ".gemini", "antigravity", "mcp_config.json")
	if e.exists(newDir) || !e.exists(old) {
		return filepath.Join(newDir, "mcp_config.json")
	}
	return old
}

func (e Env) antigravityInstalled() bool {
	return e.appInstalled("Antigravity.app") || e.exists(filepath.Join(e.HomeDir, ".gemini", "antigravity"))
}

// --- file helpers ---

// writeFileAtomic replaces path with data, keeping its permissions (new
// files get 0600: these configs can hold tokens). The first time an
// existing file is changed, a copy is kept as path + BackupSuffix.
func writeFileAtomic(path string, data []byte) error {
	mode := fs.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
		bak := path + BackupSuffix
		if _, err := os.Stat(bak); errors.Is(err, fs.ErrNotExist) {
			old, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.WriteFile(bak, old, mode); err != nil {
				return fmt.Errorf("back up %s: %w", path, err)
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
