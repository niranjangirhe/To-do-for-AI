// Package config reads and writes config.toml: the connection mode
// (local server or a server URL), the port, and access tokens.
//
// The desktop app writes this file; `todo serve`, `todo mcp` and the CLI
// read it on every start, so switching modes never means editing agent
// configs (docs/DESIGN.md §9, "Apps and connection modes").
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Modes.
const (
	ModeLocal  = "local"  // the app runs its own server on this computer
	ModeRemote = "remote" // use the server at ServerURL
)

// DefaultPort is fixed so agent configs that use the URL directly keep working.
const DefaultPort = 47821

// Config is the content of config.toml.
type Config struct {
	Mode string `toml:"mode"`

	// Local mode.
	Port  int    `toml:"port"`
	Token string `toml:"token"` // generated on first run; required on every request

	// DatabaseURL is an online Postgres (postgres://user:password@host/name)
	// to keep the list in. Empty: the private database on this computer.
	// It holds a password, so never print or log it.
	DatabaseURL string `toml:"database_url,omitempty"`

	// SavedDatabaseURL is the online database used before switching to the
	// one on this computer, so switching back needs no retyping. It holds a
	// password too.
	SavedDatabaseURL string `toml:"saved_database_url,omitempty"`

	// UserName is recorded as the author of changes made by a person (the
	// viewer, the CLI). Defaults to the computer's user name.
	UserName string `toml:"user_name"`

	// Remote mode.
	ServerURL   string `toml:"server_url,omitempty"`
	RemoteToken string `toml:"remote_token,omitempty"`
}

// Home is the folder holding config.toml, postgres/ (the list) and logs/.
// TODO_FOR_AI_HOME overrides it (used by tests and for side-by-side installs).
func Home() (string, error) {
	if h := os.Getenv("TODO_FOR_AI_HOME"); h != "" {
		return h, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find config folder: %w", err)
	}
	home := filepath.Join(dir, "todo-for-ai")
	if runtime.GOOS == "windows" {
		// %APPDATA% roams between machines in some networks, which is wrong
		// for a database that is open all day and a per-machine token
		// (docs/WINDOWS-APP-PLAN.md W5).
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return moveHome(home, filepath.Join(local, "todo-for-ai")), nil
		}
	}
	return home, nil
}

// moveHome moves the data folder from old to new once, and returns the one
// to use. If the move fails (a running server of an older version has the
// database open), old is used until a later start can move it.
//
// A Postgres that may still be running from old (its postmaster.pid exists)
// keeps the folder where it is: Windows lets Postgres's files be renamed
// while open, and moving them under a running database would break it. The
// pid file goes away when that server stops, and the next start moves it.
func moveHome(old, new string) string {
	if _, err := os.Stat(new); err == nil {
		return new
	}
	if _, err := os.Stat(old); err != nil {
		return new
	}
	if _, err := os.Stat(filepath.Join(old, "postgres", "data", "postmaster.pid")); err == nil {
		return old
	}
	if err := os.Rename(old, new); err != nil {
		if _, err := os.Stat(new); err == nil {
			return new // another todo process moved it first
		}
		return old
	}
	return new
}

// OnlineDatabase is the address of the online database in use, or else of
// the one used before. Empty if there never was one.
func (c *Config) OnlineDatabase() string {
	if c.DatabaseURL != "" {
		return c.DatabaseURL
	}
	return c.SavedDatabaseURL
}

// UseLocalDatabase keeps the list on this computer, run by its own server.
func (c *Config) UseLocalDatabase() {
	c.Mode = ModeLocal
	if c.DatabaseURL != "" {
		c.SavedDatabaseURL, c.DatabaseURL = c.DatabaseURL, ""
	}
}

// UseOnlineDatabase keeps the list at address, reached by this computer's
// own server.
func (c *Config) UseOnlineDatabase(address string) {
	c.Mode, c.DatabaseURL, c.SavedDatabaseURL = ModeLocal, address, ""
}

// Path is config.toml inside home.
func Path(home string) string { return filepath.Join(home, "config.toml") }

// LogDir is where the server writes logs.
func LogDir(home string) string { return filepath.Join(home, "logs") }

// Load reads config.toml from home. If it doesn't exist, it is created with
// local mode, the default port and a new random token. Missing fields in an
// existing file get defaults (a missing token is generated and saved).
func Load(home string) (*Config, error) {
	p := Path(home)
	c := &Config{}
	_, err := toml.DecodeFile(p, c)
	created := false
	switch {
	case errors.Is(err, os.ErrNotExist):
		created = true
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", p, err)
	}

	changed := created
	if c.Mode == "" {
		c.Mode = ModeLocal
		changed = true
	}
	if c.Port == 0 {
		c.Port = DefaultPort
		changed = true
	}
	if c.Token == "" {
		c.Token = NewToken()
		changed = true
	}
	if c.UserName == "" {
		c.UserName = defaultUserName()
		changed = true
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if changed {
		if err := c.Save(home); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Validate checks the values make sense.
func (c *Config) Validate() error {
	switch c.Mode {
	case ModeLocal:
	case ModeRemote:
		u, err := url.Parse(c.ServerURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("mode is %q but server_url %q is not an http(s) URL", ModeRemote, c.ServerURL)
		}
	default:
		return fmt.Errorf("mode must be %q or %q, not %q", ModeLocal, ModeRemote, c.Mode)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port %d is out of range", c.Port)
	}
	return nil
}

// Save writes config.toml readable only by the current user (it holds tokens).
func (c *Config) Save(home string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# To-do for AI settings. The app manages this file; edits are kept.\n\n")
	if err := toml.NewEncoder(&b).Encode(c); err != nil {
		return err
	}
	tmp := Path(home) + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, Path(home))
}

// LocalURL is the base URL of the local server.
func (c *Config) LocalURL() string { return "http://127.0.0.1:" + strconv.Itoa(c.Port) }

// Endpoint is the server base URL and token that clients should use now.
func (c *Config) Endpoint() (baseURL, token string) {
	if c.Mode == ModeRemote {
		return strings.TrimRight(c.ServerURL, "/"), c.RemoteToken
	}
	return c.LocalURL(), c.Token
}

func defaultUserName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		// Windows gives DOMAIN\name.
		if i := strings.LastIndex(u.Username, `\`); i >= 0 {
			return u.Username[i+1:]
		}
		return u.Username
	}
	return "me"
}

// NewToken returns a random 256-bit token as hex.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "tfa_" + hex.EncodeToString(b)
}
