package localpg_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/niranjangirhe/To-do-for-AI/internal/filelock"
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

// connect runs Connect beside the test and sends what came of it.
func connect(ctx context.Context, t *testing.T, home string) <-chan error {
	bins := pgtest.Binaries(t)
	result := make(chan error, 1)
	go func() {
		address, done, err := localpg.Connect(ctx, home, localpg.Options{Binaries: bins, NoSync: true})
		if err != nil {
			result <- err
			return
		}
		db, err := sql.Open("pgx", address)
		if err == nil {
			err = errors.Join(db.PingContext(ctx), db.Close())
		}
		result <- errors.Join(err, done())
	}()
	return result
}

// A server that is starting has the lock at once, but its Postgres takes a
// moment. Connect waits for that Postgres, not for the lock, which the
// server keeps for as long as it runs.
func TestConnectWhileAServerStarts(t *testing.T) {
	home := newHome(t)
	if err := start(t, home).Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	bins := pgtest.Binaries(t)
	type started struct {
		s   *localpg.Server
		err error
	}
	server := make(chan started, 1)
	go func() {
		s, err := localpg.Start(ctx, home, localpg.Options{Binaries: bins, NoSync: true})
		server <- started{s, err}
	}()
	for !locked(t, home) {
		if ctx.Err() != nil {
			t.Fatal("the server never took the lock")
		}
		time.Sleep(time.Millisecond)
	}
	err := <-connect(ctx, t, home)
	s := <-server
	if s.err != nil {
		t.Fatal(s.err)
	}
	defer s.s.Close()
	if err != nil {
		t.Errorf("connect: %v", err)
	}
}

func locked(t *testing.T, home string) bool {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(localpg.Dir(home), "lock"), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := filelock.Try(f)
	if err != nil {
		t.Fatal(err)
	}
	return !got
}

// Postgres writes its pid file before it takes connections, and keeps it
// while it stops. The file says which of these it is.
func TestConnectWaitsUntilPostgresIsReady(t *testing.T) {
	home := newHome(t)
	start(t, home)
	for _, status := range []string{"starting", "stopping"} {
		setStatus(t, home, status)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		result := connect(ctx, t, home)
		select {
		case err := <-result:
			t.Errorf("%s: didn't wait (%v)", status, err)
			setStatus(t, home, "ready   ")
		case <-time.After(500 * time.Millisecond):
			setStatus(t, home, "ready   ")
			if err := <-result; err != nil {
				t.Errorf("%s, then ready: %v", status, err)
			}
		}
		cancel()
	}
}

// setStatus changes the last line of the pid file in place: Postgres stops
// if it finds the file without its pid.
func setStatus(t *testing.T, home, status string) {
	t.Helper()
	name := filepath.Join(localpg.Dir(home), "data", "postmaster.pid")
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.LastIndex(strings.TrimRight(string(b), "\n"), "\n") + 1
	if len(status) != 8 || len(b) != at+len(status)+1 {
		t.Fatalf("unexpected pid file: %q", b)
	}
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte(status), int64(at)); err != nil {
		t.Error(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// A server that is killed while it creates the database leaves an initdb
// that goes on for a while. The next start works anyway, and what the old
// one made is gone after a later start.
func TestKilledWhileCreating(t *testing.T) {
	home := newHome(t)
	dir := localpg.Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "data.new")
	initdb := exec.Command(filepath.Join(pgtest.Binaries(t), "bin", "initdb"), "-D", old, "-U", "postgres", "--auth=trust", "--locale=C", "--no-sync")
	initdb.Dir = dir
	if err := initdb.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = initdb.Wait(); close(ended) }() // it may fail: its files are removed
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, err := os.Stat(filepath.Join(old, "global", "pg_control")); err == nil {
			break // its postgres runs now
		} else if time.Now().After(deadline) {
			t.Fatal("initdb doesn't begin")
		}
	}

	s := start(t, home)
	must(t, s, "SELECT 'up'", "up")
	<-ended
	must(t, s, "SELECT 'still up'", "still up")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	must(t, start(t, home), "SELECT 'again'", "again")
	if left, _ := filepath.Glob(filepath.Join(dir, "data.new*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.out")); len(left) > 1 { // one is in use on Windows
		t.Errorf("left behind: %v", left)
	}
}

// A server that is killed while it starts Postgres leaves a Postgres that
// goes on starting. At first nothing shows that it is there, and the two get
// in each other's way.
func TestKilledWhileStarting(t *testing.T) {
	home := newHome(t)
	if err := start(t, home).Close(); err != nil {
		t.Fatal(err)
	}
	dir := localpg.Dir(home)
	for wait := time.Duration(0); wait <= 160*time.Millisecond; wait += 40 * time.Millisecond {
		old := exec.Command(filepath.Join(pgtest.Binaries(t), "bin", "pg_ctl"), "start", "-D", filepath.Join(dir, "data"), "-l", filepath.Join(dir, "postgres.log"), "-W", "-s")
		old.Dir = dir
		if err := old.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(wait)
		s, err := localpg.Start(context.Background(), home, localpg.Options{Binaries: pgtest.Binaries(t), NoSync: true})
		_ = old.Wait() // it may fail: its Postgres is stopped
		if err != nil {
			t.Errorf("%v later: %v", wait, err)
			continue
		}
		if got, err := query(s, "SELECT 'up'"); err != nil || got != "up" {
			t.Errorf("%v later: %q, %v", wait, got, err)
		}
		if err := s.Close(); err != nil {
			t.Errorf("%v later: close: %v", wait, err)
		}
	}
	// Whatever is left when it failed.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	t.Setenv(localpg.EnvBinaries, pgtest.Binaries(t))
	if err := localpg.Stop(ctx, home); err != nil {
		t.Error(err)
	}
}
