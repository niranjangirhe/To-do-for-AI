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
	"slices"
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

// HomeOverride is the data folder set by FETCHUP_HOME, or "" (tests and
// side-by-side copies set it). TODO_FOR_AI_HOME is its name before 0.6.
func HomeOverride() string {
	if h := os.Getenv("FETCHUP_HOME"); h != "" {
		return h
	}
	return os.Getenv("TODO_FOR_AI_HOME")
}

// Home is the folder holding config.toml, postgres/ (the list) and logs/.
//
// It had other names before. While only a folder with an old name exists,
// that is the one in use, for every process alike: the server moves it when
// it starts (MoveHome), and nothing else does.
func Home() (string, error) {
	if h := HomeOverride(); h != "" {
		return h, nil
	}
	home, old, err := homes()
	if err != nil {
		return "", err
	}
	return pickHome(home, old), nil
}

// homes returns the data folder's place, and where older versions had it.
func homes() (home string, old []string, err error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", nil, fmt.Errorf("find config folder: %w", err)
	}
	if runtime.GOOS == "windows" {
		// %APPDATA% roams between machines in some networks, which is wrong
		// for a database that is open all day and a per-machine token
		// (docs/WINDOWS-APP-PLAN.md W5).
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "fetchup"), []string{filepath.Join(local, oldHomeName), filepath.Join(dir, oldHomeName)}, nil
		}
	}
	return filepath.Join(dir, "fetchup"), []string{filepath.Join(dir, oldHomeName)}, nil
}

// oldHomeName is the data folder's name before the app was called Fetchup.
const oldHomeName = "todo-for-ai"

func pickHome(home string, old []string) string {
	if _, err := os.Stat(home); err == nil {
		return home
	}
	for _, o := range old {
		if _, err := os.Stat(o); err == nil {
			return o
		}
	}
	return home
}

// MoveHome gives a data folder with an old name its present one, and returns
// the folder to use: home itself if there is nothing to move, or if it can't
// be moved now (Windows, while a program has a file in it open).
//
// Only for the server, before it opens anything in the folder: it must hold
// the server's port, and the folder's Postgres must have stopped.
func MoveHome(home string) (string, error) {
	if HomeOverride() != "" {
		return home, nil
	}
	to, old, err := homes()
	if err != nil {
		return home, err
	}
	return moveHome(home, to, old)
}

// NeedsMove reports whether home is a data folder with an old name.
func NeedsMove(home string) bool {
	if HomeOverride() != "" {
		return false
	}
	_, old, err := homes()
	return err == nil && slices.Contains(old, home)
}

// oldLinkAge is how long the link at the old place stays.
const oldLinkAge = 7 * 24 * time.Hour

func moveHome(home, to string, old []string) (string, error) {
	if !slices.Contains(old, home) {
		if home == to {
			removeOldLinks(to, old, oldLinkAge)
		}
		return home, nil
	}
	if _, err := os.Stat(to); err == nil {
		return to, nil // another process moved it
	}
	if err := os.Rename(home, to); err != nil {
		return home, err
	}
	if runtime.GOOS != "windows" {
		// Agents that are still open run an older `todo mcp` that has the old
		// path in memory. Without the folder it would make a new, empty one
		// and could serve that. On Windows they keep the folder from moving.
		if err := os.Symlink(to, home); err != nil {
			return to, fmt.Errorf("link the old data folder to the new one: %w", err)
		}
	}
	return to, nil
}

// RemoveOldLinks deletes what MoveHome left at the old places, with home.
func RemoveOldLinks(home string) {
	if to, old, err := homes(); err == nil && home == to {
		removeOldLinks(to, old, 0)
	}
}

func removeOldLinks(to string, old []string, age time.Duration) {
	for _, o := range old {
		st, err := os.Lstat(o)
		if err != nil || st.Mode()&os.ModeSymlink == 0 || time.Since(st.ModTime()) < age {
			continue
		}
		if target, err := os.Readlink(o); err == nil && target == to {
			os.Remove(o)
		}
	}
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
	b.WriteString("# Fetchup settings. The app manages this file; edits are kept.\n\n")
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
