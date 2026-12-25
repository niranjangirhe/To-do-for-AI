// Package config reads and writes config.toml: the port and access token of
// this computer's server, and the database it keeps the list in.
//
// `todo serve`, `todo mcp` and the CLI read it on every start, so switching
// lists never means editing agent configs.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/niranjangirhe/To-do-for-AI/internal/filelock"
)

// DefaultPort is fixed so agent configs that use the URL directly keep working.
const DefaultPort = 47821

// Config is the content of config.toml.
type Config struct {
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

	// Sync = "off" works on the online list directly, without the copy of it
	// on this computer (internal/replica): a way out if that has a problem.
	Sync string `toml:"sync,omitempty"`

	// UserName is recorded as the author of changes made by a person (the
	// viewer, the CLI). Defaults to the computer's user name.
	UserName string `toml:"user_name"`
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

// UseLocalDatabase keeps the list on this computer.
func (c *Config) UseLocalDatabase() {
	if c.DatabaseURL != "" {
		c.SavedDatabaseURL, c.DatabaseURL = c.DatabaseURL, ""
	}
}

// UseOnlineDatabase keeps the list at address.
func (c *Config) UseOnlineDatabase(address string) {
	c.DatabaseURL, c.SavedDatabaseURL = address, ""
}

// Path is config.toml inside home.
func Path(home string) string { return filepath.Join(home, "config.toml") }

// LogDir is where the server writes logs.
func LogDir(home string) string { return filepath.Join(home, "logs") }

// Load reads config.toml from home. If it doesn't exist, it is created with
// the default port and a new random token. Missing fields in an
// existing file get defaults (a missing token is generated and saved).
//
// On a first run several `todo` processes do this at the same moment. One
// creates the file; the others wait for it and use the same token.
func Load(home string) (*Config, error) {
	// Nearly always the file is there and complete: no lock needed. Any
	// error is looked at again under the lock, because on Windows a file
	// that is just being replaced can't be read.
	if c, changed, err := read(home); err == nil && !changed {
		return c, nil
	}
	unlock, err := lock(home)
	if err != nil {
		return nil, err
	}
	defer unlock()
	c, changed, err := read(home)
	if err != nil {
		return nil, err
	}
	if changed {
		if err := c.write(home); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// read reads config.toml and fills in what is missing. changed says that
// the result differs from the file, or that there is no file.
func read(home string) (c *Config, changed bool, err error) {
	p := Path(home)
	c = &Config{}
	if _, err := toml.DecodeFile(p, c); errors.Is(err, os.ErrNotExist) {
		changed = true
	} else if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", p, err)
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
		return nil, false, fmt.Errorf("%s: %w", p, err)
	}
	return c, changed, nil
}

// lockWait is far longer than writing a small file takes.
const lockWait = 10 * time.Second

// lock lets one process at a time write config.toml in home, which it
// creates if needed.
func lock(home string) (unlock func(), err error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(home, "config.lock")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(lockWait); ; time.Sleep(10 * time.Millisecond) {
		locked, err := filelock.Try(f)
		if locked {
			return func() { f.Close() }, nil
		}
		if err == nil && time.Now().After(deadline) {
			err = errors.New("another todo process keeps it locked")
		}
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", p, err)
		}
	}
}

// UsesCopy reports whether the list is online and works from a copy of it on
// this computer.
func (c *Config) UsesCopy() bool { return c.DatabaseURL != "" && c.Sync != "off" }

// Validate checks the values make sense.
func (c *Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port %d is out of range", c.Port)
	}
	switch c.Sync {
	case "", "on", "off":
	default:
		return fmt.Errorf("sync must be \"on\" or \"off\", not %q", c.Sync)
	}
	return nil
}

// Save writes config.toml readable only by the current user (it holds a token).
func (c *Config) Save(home string) error {
	unlock, err := lock(home)
	if err != nil {
		return err
	}
	defer unlock()
	return c.write(home)
}

// write replaces config.toml in one step. The caller holds the lock, so no
// other process uses the same temporary file.
func (c *Config) write(home string) error {
	var b strings.Builder
	b.WriteString("# To-do for AI settings. The app manages this file; edits are kept.\n\n")
	if err := toml.NewEncoder(&b).Encode(c); err != nil {
		return err
	}
	tmp := Path(home) + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return replace(tmp, Path(home))
}

// replace renames tmp to path. Windows refuses that while a program (the
// app, another todo, a virus scanner) has path open, so it tries for a while.
func replace(tmp, path string) error {
	err := os.Rename(tmp, path)
	if runtime.GOOS == "windows" {
		for deadline := time.Now().Add(2 * time.Second); err != nil && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
			err = os.Rename(tmp, path)
		}
	}
	return err
}

// LocalURL is the base URL of the local server.
func (c *Config) LocalURL() string { return "http://127.0.0.1:" + strconv.Itoa(c.Port) }

// Endpoint is the server base URL and token that clients should use.
func (c *Config) Endpoint() (baseURL, token string) {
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
