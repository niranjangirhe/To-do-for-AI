package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
)

// launchd and Task Scheduler drop stderr, so what stops the server early
// must be in the log.
func TestServiceLogsEarlyFailure(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(config.Path(home), []byte("port = 99999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := serve(t.Context(), home, []string{"--quiet", "--service"}); err == nil {
		t.Fatal("served with an impossible port")
	}
	b, err := os.ReadFile(filepath.Join(config.LogDir(home), "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "port 99999 is out of range") {
		t.Errorf("server.log = %q", b)
	}
}
