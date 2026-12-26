// Package agents adds, checks and removes the `todo mcp` bridge in each
// agent's own MCP config: Claude Code, Codex and Antigravity.
//
// Edits are merge-only: only our one entry ("fetchup") changes, every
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
	"runtime"
	"slices"
	"strings"
)

// ServerName is the name of our entry in every agent's config.
const ServerName = "fetchup"

// oldName is what our entry and guide were called before 0.6. Entries with it
// are read like ours, and renamed by Setup, by Remove and when the server
// starts (Rename).
const oldName = "todo-for-ai"

// BackupSuffix is added to a config file's name for the one-time backup.
const BackupSuffix = ".fetchup.bak"

// Agent IDs.
const (
	ClaudeCode     = "claude-code"
	Codex          = "codex"
	Antigravity    = "antigravity"
	AntigravityIDE = "antigravity-ide"
)

// IDs lists the supported agents in display order.
var IDs = []string{ClaudeCode, Codex, Antigravity, AntigravityIDE}

// DisplayName is the agent's name for people.
func DisplayName(id string) string {
	switch id {
	case ClaudeCode:
		return "Claude Code"
	case Codex:
		return "Codex"
	case Antigravity:
		return "Antigravity"
	case AntigravityIDE:
		return "Antigravity IDE"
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
		e.AppDirs = defaultAppDirs(e.HomeDir)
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

// defaultAppDirs are where desktop apps are installed: .app bundles on
// macOS; per-user (%LOCALAPPDATA%\Programs) and per-machine folders on
// Windows.
func defaultAppDirs(home string) []string {
	if runtime.GOOS == "windows" {
		var dirs []string
		for _, d := range []string{
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"),
			os.Getenv("ProgramFiles"),
		} {
			if filepath.IsAbs(d) {
				dirs = append(dirs, d)
			}
		}
		return dirs
	}
	return []string{"/Applications", filepath.Join(home, "Applications")}
}

// extraBinDirs are install folders that may be missing from PATH: apps
// started from Finder get a minimal PATH without Homebrew or ~/.local/bin.
// On Windows, GUI apps get the user PATH, but an install made after the app
// started isn't on it yet.
func extraBinDirs(home string) []string {
	if runtime.GOOS == "windows" {
		dirs := []string{filepath.Join(home, ".local", "bin")} // Claude Code's native installer
		if a := os.Getenv("APPDATA"); a != "" {
			dirs = append(dirs, filepath.Join(a, "npm")) // npm install -g
		}
		return dirs
	}
	return []string{"/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local")}
}

// lookPath finds a command on PATH, then in extraBinDirs.
func lookPath(home string) func(string) (string, error) {
	return func(name string) (string, error) {
		if p, err := exec.LookPath(name); err == nil && runnable(p) {
			return p, nil
		}
		for _, dir := range extraBinDirs(home) {
			for _, cand := range candidates(filepath.Join(dir, name)) {
				if st, err := os.Stat(cand); err == nil && !st.IsDir() && runnable(cand) && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
					return cand, nil
				}
			}
		}
		return "", exec.ErrNotFound
	}
}

// candidates are the file names a command can have: on Windows a program
// or a batch shim (npm makes name.cmd next to name.ps1).
func candidates(p string) []string {
	if runtime.GOOS != "windows" {
		return []string{p}
	}
	return []string{p + ".exe", p + ".cmd", p + ".bat"}
}

// runnable leaves out what exec.Command can't start on Windows, such as a
// PowerShell script that PATHEXT lists before the .cmd shim.
func runnable(p string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".exe", ".cmd", ".bat", ".com":
		return true
	}
	return false
}

// toolPath is PATH for commands we run, such as `claude` (a Node script
// that needs `node` on PATH): the command's own folder, the extra install
// folders, then PATH (or the minimal macOS one when it's empty).
func toolPath(home, cmdDir string) string {
	dirs := append([]string{cmdDir}, extraBinDirs(home)...)
	if p := os.Getenv("PATH"); p != "" {
		dirs = append(dirs, p)
	} else if runtime.GOOS != "windows" {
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
	// NeedsGuide: our entry works, but the agent guide (see Skill) isn't
	// there: set up before 0.6, or deleted. Setup adds it.
	NeedsGuide bool `json:"needs_guide,omitempty"`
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
	var cur, shared *entry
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
		if cur.isFor(AntigravityIDE) {
			cur = nil // there for the IDE only; see ideSetup
		}
	case AntigravityIDE:
		st.ConfigPath = e.antigravityConfig()
		st.Installed = e.antigravityIDEInstalled()
		cur, shared, err = e.ideEntries()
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
			st.Problem = fmt.Sprintf("connects to a server URL instead of the `todo mcp` bridge, so it won't start the server when needed; `todo setup %s` switches it to the bridge", id)
		} else if _, err := os.Stat(cur.Command); err != nil {
			st.Problem = fmt.Sprintf("%s doesn't exist; run `todo setup %s` again", cur.Command, id)
		} else if id == AntigravityIDE && shared == nil {
			st.Problem = fmt.Sprintf("%s has no entry for Fetchup, and Antigravity IDE reads that file; run `todo setup %s` again", st.ConfigPath, id)
		} else if sk, err := e.skillState(id); err == nil && sk == skillMissing {
			st.NeedsGuide = true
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
// installed. It also installs the agent guide (see Skill). It reports whether
// anything changed.
func (e Env) Setup(id, todoPath string, force bool) (changed bool, err error) {
	e = e.withDefaults()
	if !filepath.IsAbs(todoPath) {
		return false, fmt.Errorf("the todo path must be absolute, got %q", todoPath)
	}
	renamed, err := e.Rename(id)
	if err != nil {
		return false, err
	}
	if renamed {
		defer func() { changed = true }()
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
	skill, err := e.installSkill(id)
	if err != nil {
		return false, fmt.Errorf("install the agent guide in %s: %w", e.skillDir(id), err)
	}
	if id == AntigravityIDE {
		changed, err := e.ideSetup(want)
		return changed || skill, err
	}
	if st.Configured && st.Command == want.Command && slices.Equal(st.Args, want.Args) {
		return skill, nil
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

// Remove deletes our entry from agent id's config, and the agent guide. It
// reports whether anything changed.
func (e Env) Remove(id string) (changed bool, err error) {
	e = e.withDefaults()
	if _, err := e.Rename(id); err != nil {
		return false, err
	}
	if changed, err = e.removeEntry(id); err != nil {
		return changed, err
	}
	skill, err := e.removeSkill(id)
	return changed || skill, err
}

func (e Env) removeEntry(id string) (changed bool, err error) {
	if id == AntigravityIDE {
		return e.ideRemove()
	}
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
		// The IDE reads this file too: hand the entry over while it is set up.
		ide, _, err := e.ideEntries()
		if err != nil {
			return false, err
		}
		return true, writeJSONEntry(st.ConfigPath, ide, false)
	}
	return false, fmt.Errorf("%q: %w", id, ErrUnknown)
}

// --- where each agent lives ---

func (e Env) exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// appInstalled reports whether any of the given app paths (relative to an
// app folder) exists: "Name.app" on macOS, "Folder\Name.exe" on Windows.
func (e Env) appInstalled(names ...string) bool {
	for _, d := range e.AppDirs {
		for _, n := range names {
			if e.exists(filepath.Join(d, n)) {
				return true
			}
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
	return e.appInstalled("Antigravity.app", filepath.Join("antigravity", "Antigravity.exe")) ||
		e.exists(filepath.Join(e.HomeDir, ".gemini", "antigravity"))
}

// Antigravity IDE is a separate app from Antigravity, but it starts the same
// agy.exe with Antigravity's data folder, so it reads antigravityConfig()
// (seen on Windows, 2026-12-25). Its own file, below, was for older versions.
// We write both. Our entry in its own file says that the IDE is set up. The
// shared file has one entry, with Antigravity's name when both are set up.
func (e Env) antigravityIDEConfig() string {
	return filepath.Join(e.HomeDir, ".gemini", "antigravity-ide", "mcp_config.json")
}

// isFor reports whether en runs the bridge under agent id's name.
func (en *entry) isFor(id string) bool {
	return en != nil && slices.Equal(en.Args, []string{"mcp", "--agent", id})
}

// ideEntries returns our entry in the IDE's own file and in the file it
// shares with Antigravity; nil where there is none.
func (e Env) ideEntries() (own, shared *entry, err error) {
	if own, err = readJSONEntry(e.antigravityIDEConfig()); err != nil {
		return nil, nil, err
	}
	shared, err = readJSONEntry(e.antigravityConfig())
	return own, shared, err
}

// ideSetup writes want to the IDE's own file, and to the shared file unless
// Antigravity's entry is there.
func (e Env) ideSetup(want entry) (changed bool, err error) {
	own, shared, err := e.ideEntries()
	if err != nil {
		return false, err
	}
	same := func(en *entry) bool {
		return en != nil && en.Command == want.Command && slices.Equal(en.Args, want.Args)
	}
	if (shared == nil || shared.isFor(AntigravityIDE)) && !same(shared) {
		if err := writeJSONEntry(e.antigravityConfig(), &want, false); err != nil {
			return false, err
		}
		changed = true
	}
	if !same(own) {
		return true, writeJSONEntry(e.antigravityIDEConfig(), &want, false)
	}
	return changed, nil
}

// ideRemove undoes ideSetup. Antigravity's entry stays.
func (e Env) ideRemove() (changed bool, err error) {
	own, shared, err := e.ideEntries()
	if err != nil {
		return false, err
	}
	if shared.isFor(AntigravityIDE) {
		if err := writeJSONEntry(e.antigravityConfig(), nil, false); err != nil {
			return false, err
		}
		changed = true
	}
	if own != nil {
		return true, writeJSONEntry(e.antigravityIDEConfig(), nil, false)
	}
	return changed, nil
}

func (e Env) antigravityIDEInstalled() bool {
	return e.appInstalled("Antigravity IDE.app", filepath.Join("Antigravity IDE", "Antigravity IDE.exe")) ||
		e.exists(filepath.Join(e.HomeDir, ".gemini", "antigravity-ide"))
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
