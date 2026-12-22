package localpg_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

func start(t *testing.T, home string) *localpg.Server {
	t.Helper()
	s, err := localpg.Start(context.Background(), home, localpg.Options{Binaries: pgtest.Binaries(t), NoSync: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func query(s *localpg.Server, q string) (string, error) {
	db, err := sql.Open("pgx", s.Address())
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out string
	err = db.QueryRowContext(ctx, q).Scan(&out)
	return out, err
}

func must(t *testing.T, s *localpg.Server, q, want string) {
	t.Helper()
	if got, err := query(s, q); err != nil || got != want {
		t.Fatalf("%s = %q, %v; want %q", q, got, err, want)
	}
}

func pid(t *testing.T, home string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(localpg.Dir(home), "data", "postmaster.pid"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func kill(t *testing.T, pid int) {
	t.Helper()
	p, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
}

// A path with a space and an accent, like a real user's folder.
func newHome(t *testing.T) string { return filepath.Join(t.TempDir(), "Données App") }

func TestKeepsDataAndRecovers(t *testing.T) {
	home := newHome(t)
	s := start(t, home)
	must(t, s, "WITH x AS (SELECT 1) SELECT current_setting('server_encoding')", "UTF8")
	if _, err := query(s, "CREATE TABLE kept (v text)"); err != nil && !strings.Contains(err.Error(), "no rows") {
		t.Fatal(err)
	}
	must(t, s, "INSERT INTO kept VALUES ('héllo') RETURNING v", "héllo")

	// Postgres dies while we run: it is started again.
	old := pid(t, home)
	kill(t, old)
	deadline := time.Now().Add(20 * time.Second)
	for {
		if got, err := query(s, "SELECT v FROM kept"); err == nil && got == "héllo" {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("not back after being killed: %q %v", got, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if pid(t, home) == old {
		t.Fatal("same process after being killed")
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(localpg.Dir(home), "data", "postmaster.pid")); err == nil {
		t.Fatal("Postgres still runs after Close")
	}
	must(t, start(t, home), "SELECT v FROM kept", "héllo")
}

func TestOneServerPerDataFolder(t *testing.T) {
	home := newHome(t)
	start(t, home)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := localpg.Start(ctx, home, localpg.Options{Binaries: pgtest.Binaries(t)}); err == nil {
		t.Fatal("started twice in one folder")
	}
}

func TestRefusesOtherMajorVersion(t *testing.T) {
	home := newHome(t)
	data := filepath.Join(localpg.Dir(home), "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(data, "PG_VERSION"), []byte("17\n"), 0o600)
	_, err := localpg.Start(context.Background(), home, localpg.Options{Binaries: pgtest.Binaries(t)})
	if err == nil || !strings.Contains(err.Error(), "Postgres 17") {
		t.Fatalf("err = %v", err)
	}
}

// After a crash and a reboot, the pid file may name some other program.
// That program must be left alone.
func TestStalePidFile(t *testing.T) {
	home := newHome(t)
	s := start(t, home)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(localpg.Dir(home), "data", "postmaster.pid")
	if err := os.WriteFile(f, []byte(strconv.Itoa(os.Getppid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	must(t, start(t, home), "SELECT 'up'", "up")
}
