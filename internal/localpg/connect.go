package localpg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/niranjangirhe/To-do-for-AI/internal/filelock"
)

// ErrNoDatabase means nothing was ever kept on this computer.
var ErrNoDatabase = errors.New("there is no list on this computer yet")

// Connect gives the address of the local database for a short task, such as
// copying the list: the running one if a server uses it now, else it is
// started until close is called. It never creates a database.
func Connect(ctx context.Context, home string, opt Options) (address string, close func() error, err error) {
	dir, err := filepath.Abs(Dir(home))
	if err != nil {
		return "", nil, err
	}
	if _, err := os.Stat(filepath.Join(dataDir(dir), "PG_VERSION")); errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrNoDatabase
	}
	// Whoever holds the lock runs the database.
	if held, err := lockHeld(dir); err != nil {
		return "", nil, err
	} else if held {
		if a := runningAddress(dir); a != "" {
			return a, func() error { return nil }, nil
		}
		// Starting or stopping right now: Start waits for the lock.
	}
	s, err := Start(ctx, home, opt)
	if err != nil {
		return "", nil, err
	}
	return s.Address(), s.Close, nil
}

func lockHeld(dir string) (bool, error) {
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, err
	}
	defer f.Close() // also lets go of the lock
	got, err := filelock.Try(f)
	return !got, err
}

// runningAddress reads the port of the running Postgres from its pid file.
func runningAddress(dir string) string {
	pid := readPID(dir)
	if pid == 0 || !isPostgres(pid, dataDir(dir)) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dataDir(dir), "postmaster.pid"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	pass, err := os.ReadFile(filepath.Join(dir, "password"))
	if err != nil || len(lines) < 4 {
		return ""
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[3]))
	if err != nil {
		return ""
	}
	return (&Server{port: port, pass: strings.TrimSpace(string(pass))}).Address()
}
