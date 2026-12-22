// Package pgtest gives tests a real Postgres: the same bundled one that
// `todo serve` runs, started once per test package.
//
// A package that uses it needs:
//
//	func TestMain(m *testing.M) { pgtest.Main(m) }
package pgtest

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
)

var (
	mu     sync.Mutex
	home   string
	server *localpg.Server
	count  atomic.Int64
)

// Main runs the tests, then stops the Postgres they used, if any.
func Main(m *testing.M) {
	code := m.Run()
	if server != nil {
		if err := server.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "stop test Postgres:", err)
			code = 1
		}
		os.RemoveAll(home)
	}
	os.Exit(code)
}

// Binaries is the Postgres that `make postgres` put in the repository.
func Binaries(t testing.TB) string {
	t.Helper()
	if d := os.Getenv(localpg.EnvBinaries); d != "" {
		return d
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		if dir == filepath.Dir(dir) {
			t.Fatal("not inside the repository")
		}
	}
	bins := filepath.Join(dir, localpg.BuildDir())
	if _, err := os.Stat(bins); err != nil {
		t.Fatal("these tests need Postgres: run `make postgres` (go run ./internal/tools/fetchpg) once")
	}
	return bins
}

// copyTemplate puts a new database folder in home. Creating one takes
// seconds, so the first is kept next to the programs and copied.
func copyTemplate(ctx context.Context, bins, home string) error {
	template := filepath.Clean(bins) + "-test-template"
	if _, err := os.Stat(template); err != nil {
		made, err := os.MkdirTemp(filepath.Dir(template), ".test-template-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(made)
		s, err := localpg.Start(ctx, made, localpg.Options{Binaries: bins, NoSync: true})
		if err != nil {
			return err
		}
		if err := s.Close(); err != nil {
			return err
		}
		// Another package's tests may have been faster; then theirs is used.
		if err := os.Rename(made, template); err != nil {
			if _, serr := os.Stat(template); serr != nil {
				return err
			}
		}
	}
	if err := os.CopyFS(home, os.DirFS(template)); err != nil {
		return err
	}
	// Postgres insists that only its user can open the data folder.
	return os.Chmod(filepath.Join(localpg.Dir(home), "data"), 0o700)
}

// NewDatabase creates an empty database and returns its address.
func NewDatabase(t testing.TB) string {
	t.Helper()
	bins := Binaries(t)
	mu.Lock()
	defer mu.Unlock()
	ctx := context.Background()
	if server == nil {
		var err error
		if home, err = os.MkdirTemp("", "todo-pgtest-"); err != nil {
			t.Fatal(err)
		}
		if err := copyTemplate(ctx, bins, home); err != nil {
			t.Fatal(err)
		}
		if server, err = localpg.Start(ctx, home, localpg.Options{Binaries: bins, NoSync: true}); err != nil {
			t.Fatal(err)
		}
	}
	admin, err := sql.Open("pgx", server.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("test_%d", count.Add(1))
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(server.Address())
	u.Path = "/" + name
	return u.String()
}
