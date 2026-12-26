package localpg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoDatabase means nothing was ever kept on this computer.
var ErrNoDatabase = errors.New("there is no list on this computer yet")

// Connect gives the address of the local database for a short task, such as
// copying the list: the running one if a server uses it now, else it is
// started until close is called. A server that is starting or stopping right
// now is waited for. It never creates a database.
func Connect(ctx context.Context, home string, opt Options) (address string, close func() error, err error) {
	dir, err := filepath.Abs(Dir(home))
	if err != nil {
		return "", nil, err
	}
	if _, err := os.Stat(filepath.Join(dataDir(dir), "PG_VERSION")); errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrNoDatabase
	}
	// Whoever holds the lock runs the database.
	lock, address, err := acquireOr(ctx, dir, func() string { return runningAddress(dir) })
	if err != nil {
		return "", nil, err
	}
	if lock == nil {
		return address, func() error { return nil }, nil
	}
	s, err := startLocked(ctx, dir, lock, opt)
	if err != nil {
		return "", nil, err
	}
	return s.Address(), s.Close, nil
}

// runningAddress reads the port of the running Postgres from its pid file.
// It returns "" if there is none, or if it doesn't take connections.
func runningAddress(dir string) string {
	pid, port, ready := readPIDFile(dir)
	if !ready || port == 0 || !isPostgres(pid, dataDir(dir)) {
		return ""
	}
	pass, err := os.ReadFile(filepath.Join(dir, "password"))
	if err != nil {
		return ""
	}
	return (&Server{port: port, pass: strings.TrimSpace(string(pass))}).Address()
}
