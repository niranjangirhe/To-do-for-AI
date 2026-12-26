package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadCreatesDefaults(t *testing.T) {
	home := t.TempDir()
	c, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != DefaultPort || !strings.HasPrefix(c.Token, "tfa_") || len(c.Token) != 68 {
		t.Fatalf("defaults = %+v", c)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(Path(home))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("config perms = %v, want 0600", fi.Mode().Perm())
		}
	}

	// Loading again keeps the same token.
	c2, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Token != c.Token {
		t.Error("token changed on reload")
	}
	base, tok := c2.Endpoint()
	if base != "http://127.0.0.1:47821" || tok != c.Token {
		t.Errorf("endpoint = %s %s", base, tok)
	}
}

// Up to 0.2.0 the file could name a shared server. That is gone: the list is
// the one of this computer's own server.
func TestOldSharedServerSettings(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(Path(home), []byte("mode = \"remote\"\nport = 48000\ntoken = \"tfa_own\"\nserver_url = \"https://todo.example.com/\"\nremote_token = \"abc\"\n"), 0o600)
	c, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if base, tok := c.Endpoint(); base != "http://127.0.0.1:48000" || tok != "tfa_own" {
		t.Errorf("endpoint = %s %s", base, tok)
	}
}

func TestMoveHome(t *testing.T) {
	dir := t.TempDir()
	to, old, older := filepath.Join(dir, "fetchup"), filepath.Join(dir, "todo-for-ai"), filepath.Join(dir, "roaming")
	olds := []string{old, older}
	move := func(want string) {
		t.Helper()
		got, err := moveHome(pickHome(to, olds), to, olds)
		if err != nil || got != want {
			t.Fatalf("moved to %s, %v; want %s", got, err, want)
		}
	}

	// Nothing yet: the new folder, and nothing is made.
	move(to)
	if _, err := os.Lstat(old); err == nil {
		t.Fatal("made something at the old place")
	}

	// Data in an old folder: that one is in use until it is moved.
	for _, o := range olds {
		os.MkdirAll(o, 0o700)
		os.WriteFile(filepath.Join(o, "config.toml"), []byte("port = 47821\n"), 0o600)
		if got := pickHome(to, olds); got != o {
			t.Fatalf("in use before the move: %s", got)
		}
		move(to)
		if _, err := os.Stat(filepath.Join(to, "config.toml")); err != nil {
			t.Fatal("config.toml wasn't moved")
		}
		if got := pickHome(to, olds); got != to {
			t.Fatalf("in use after the move: %s", got)
		}
		if runtime.GOOS != "windows" {
			// A program with the old path in memory finds the same files.
			if _, err := os.Stat(filepath.Join(o, "config.toml")); err != nil {
				t.Fatal("the old path leads nowhere")
			}
			move(to) // the next start: too early to remove the link
			if _, err := os.Lstat(o); err != nil {
				t.Fatal("the link is gone at once")
			}
			removeOldLinks(to, olds, 0)
		}
		if _, err := os.Lstat(o); !os.IsNotExist(err) {
			t.Fatal("something is left at the old place")
		}
		os.RemoveAll(to)
	}

	// Both exist: the new one is used and the old one is left alone.
	os.MkdirAll(old, 0o700)
	os.MkdirAll(to, 0o700)
	move(to)
	removeOldLinks(to, olds, 0)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("a real folder at the old place was removed")
	}
}
