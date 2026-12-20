package config

import (
	"os"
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
