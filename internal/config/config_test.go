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
	if c.Mode != ModeLocal || c.Port != DefaultPort || !strings.HasPrefix(c.Token, "tfa_") || len(c.Token) != 68 {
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

func TestRemoteMode(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(Path(home), []byte("mode = \"remote\"\nserver_url = \"https://todo.example.com/\"\nremote_token = \"abc\"\n"), 0o600)
	c, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	base, tok := c.Endpoint()
	if base != "https://todo.example.com" || tok != "abc" {
		t.Errorf("endpoint = %s %s", base, tok)
	}
	if c.Token == "" {
		t.Error("local token should still be generated for switching back")
	}

	os.WriteFile(Path(home), []byte("mode = \"remote\"\nserver_url = \"todo.example.com\"\n"), 0o600)
	if _, err := Load(home); err == nil {
		t.Error("expected error for server_url without scheme")
	}
	os.WriteFile(Path(home), []byte("mode = \"cloud\"\n"), 0o600)
	if _, err := Load(home); err == nil {
		t.Error("expected error for unknown mode")
	}
}

func TestMoveHome(t *testing.T) {
	dir := t.TempDir()
	old, new := filepath.Join(dir, "roaming", "todo-for-ai"), filepath.Join(dir, "local", "todo-for-ai")
	os.MkdirAll(filepath.Dir(new), 0o700)

	// Nothing yet: use the new folder.
	if got := moveHome(old, new); got != new {
		t.Fatalf("fresh: %s", got)
	}

	// Data in the old folder only: moved once.
	os.MkdirAll(old, 0o700)
	os.WriteFile(filepath.Join(old, "config.toml"), []byte("mode = \"local\"\n"), 0o600)
	if got := moveHome(old, new); got != new {
		t.Fatalf("move: %s", got)
	}
	if _, err := os.Stat(filepath.Join(new, "config.toml")); err != nil {
		t.Fatal("config.toml wasn't moved")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old folder still there")
	}

	// Both exist: the new one wins and the old one is left alone.
	os.MkdirAll(old, 0o700)
	if got := moveHome(old, new); got != new {
		t.Fatalf("both: %s", got)
	}
}

func TestMoveHomeKeepsRunningPostgres(t *testing.T) {
	dir := t.TempDir()
	old, new := filepath.Join(dir, "roaming", "todo-for-ai"), filepath.Join(dir, "local", "todo-for-ai")
	os.MkdirAll(filepath.Dir(new), 0o700)
	pid := filepath.Join(old, "postgres", "data", "postmaster.pid")
	os.MkdirAll(filepath.Dir(pid), 0o700)
	os.WriteFile(pid, []byte("123\n"), 0o600)

	// Postgres may be running from the old folder: stay there.
	if got := moveHome(old, new); got != old {
		t.Fatalf("in use: %s", got)
	}
	// Stopped: moved on the next start.
	os.Remove(pid)
	if got := moveHome(old, new); got != new {
		t.Fatalf("after stop: %s", got)
	}
}
