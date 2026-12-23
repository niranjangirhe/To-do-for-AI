// Package localpg runs the private Postgres that keeps the list on this
// computer. Nobody needs to know it is there: `todo serve` creates it on
// first run, starts it, restarts it if it dies, and stops it on exit.
//
// Everything is in one folder, <data folder>/postgres:
//
//	data/          the database itself
//	password       random password of its only user
//	postgres.log   what Postgres logs
//	lock           held by the `todo` that runs this Postgres
//
// It only listens on 127.0.0.1, on a free port picked at every start.
package localpg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/filelock"
)

// Major is the bundled Postgres's major version. Another major version
// can't open its data folder, so changing it needs a conversion step.
const Major = 18

// EnvBinaries overrides where Postgres's bin/, lib/ and share/ are.
const EnvBinaries = "TODO_FOR_AI_POSTGRES"

const (
	user     = "todo"
	database = "postgres"
	lockWait = 30 * time.Second // the previous server may still be stopping
)

// Dir is the local database's folder inside the data folder.
func Dir(home string) string { return filepath.Join(home, "postgres") }

// Options for Start.
type Options struct {
	Binaries string // default: Binaries()
	Logger   *slog.Logger
	NoSync   bool // tests only: faster, but a power cut can lose data
}

// Server is a running local Postgres.
type Server struct {
	dir  string
	bins string
	port int
	pass string
	opt  Options
	log  *slog.Logger
	lock *os.File

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// LocationFile, next to a copy of todo, names the folder of the Postgres it
// should use. `todo cli install` on Windows copies todo.exe out of the app
// folder (Postgres stays in the app) and writes this file beside the copy.
const LocationFile = "postgres-location.txt"

// Binaries finds the bundled Postgres: in the Mac app, next to the binary
// (Windows app), where LocationFile points, in ../lib (`make install`), or
// in a repository checkout.
func Binaries() (string, error) {
	if d := os.Getenv(EnvBinaries); d != "" {
		if hasPostgres(d) {
			return d, nil
		}
		return "", fmt.Errorf("%s is set to %s, but there is no Postgres there", EnvBinaries, d)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	candidates := []string{
		filepath.Join(dir, "..", "Resources", "postgres"),
		filepath.Join(dir, "postgres"),
	}
	if b, err := os.ReadFile(filepath.Join(dir, LocationFile)); err == nil {
		if d := strings.TrimSpace(string(b)); d != "" {
			candidates = append(candidates, d)
		}
	}
	candidates = append(candidates,
		filepath.Join(dir, "..", "lib", "todo-for-ai", "postgres"),
		filepath.Join(dir, BuildDir()),
	)
	for _, d := range candidates {
		if hasPostgres(d) {
			return filepath.Clean(d), nil
		}
	}
	return "", fmt.Errorf("the local database program (Postgres) is missing next to %s; reinstall To-do for AI, or in a source checkout run `make postgres`", exe)
}

// BuildDir is where `make postgres` puts Postgres, relative to the repository.
func BuildDir() string {
	arch := runtime.GOARCH
	if runtime.GOOS == "darwin" {
		arch = "universal"
	}
	return filepath.Join("build", "postgres", runtime.GOOS+"-"+arch)
}

func hasPostgres(dir string) bool {
	_, err := os.Stat(program(dir, "postgres"))
	return err == nil
}

func program(bins, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(bins, "bin", name)
}

// Start creates the database if there is none, and starts it. Only one
// process at a time can run the database of a data folder; Start waits a
// while for another one to finish.
func Start(ctx context.Context, home string, opt Options) (*Server, error) {
	s := &Server{dir: Dir(home), bins: opt.Binaries, opt: opt, log: opt.Logger,
		stop: make(chan struct{}), done: make(chan struct{})}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.bins == "" {
		var err error
		if s.bins, err = Binaries(); err != nil {
			return nil, err
		}
	}
	// Postgres runs with its data folder as current folder.
	var err error
	if s.dir, err = filepath.Abs(s.dir); err != nil {
		return nil, err
	}
	if s.bins, err = filepath.Abs(s.bins); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	if s.lock, err = acquire(ctx, s.dir); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			s.lock.Close()
		}
	}()
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	// Left behind by a `todo` that was killed: stop it, so the settings and
	// the program version are always the current ones.
	if err := stopLeftover(s.bins, s.dir); err != nil {
		return nil, err
	}
	if s.port, err = freePort(); err != nil {
		return nil, err
	}
	if err := s.start(ctx); err != nil {
		return nil, err
	}
	ok = true
	go s.watch()
	return s, nil
}

// Address is how to connect (postgres://…). It contains the password.
func (s *Server) Address() string {
	u := url.URL{
		Scheme: "postgres", User: url.UserPassword(user, s.pass),
		Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port)), Path: "/" + database,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

// Close stops Postgres and lets another process use the data folder.
func (s *Server) Close() error {
	var err error
	s.once.Do(func() {
		close(s.stop)
		<-s.done
		err = stopServer(s.bins, s.dir)
		s.lock.Close()
	})
	return err
}

// Stop ends a local Postgres that no `todo` is running any more, and waits
// for one that is shutting down. Used before deleting the data folder.
func Stop(ctx context.Context, home string) error {
	dir, err := filepath.Abs(Dir(home))
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	lock, err := acquire(ctx, dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if pid := readPID(dir); pid == 0 || !isPostgres(pid, dataDir(dir)) {
		return nil
	}
	bins, err := Binaries()
	if err != nil {
		return err
	}
	return stopServer(bins, dir)
}

func acquire(ctx context.Context, dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for {
		locked, err := filelock.Try(f)
		if locked {
			return f, nil
		}
		if err == nil && time.Now().After(deadline) {
			err = errors.New("another To-do for AI server is using the local database; quit it and try again")
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func dataDir(dir string) string { return filepath.Join(dir, "data") }

// init creates the database folder and password if there are none.
func (s *Server) init(ctx context.Context) error {
	passFile := filepath.Join(s.dir, "password")
	v, err := os.ReadFile(filepath.Join(dataDir(s.dir), "PG_VERSION"))
	if err == nil {
		if got := strings.TrimSpace(string(v)); got != strconv.Itoa(Major) {
			return fmt.Errorf("the local database was made by Postgres %s and this version of To-do for AI has Postgres %d", got, Major)
		}
		pass, err := os.ReadFile(passFile)
		if err != nil {
			return fmt.Errorf("read the local database's password: %w", err)
		}
		s.pass = strings.TrimSpace(string(pass))
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(dataDir(s.dir)); err == nil {
		return fmt.Errorf("%s exists but isn't a complete database; move it away to start with an empty list", dataDir(s.dir))
	}

	s.log.Info("creating the local database", "dir", s.dir)
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	s.pass = hex.EncodeToString(b)
	if err := os.WriteFile(passFile, []byte(s.pass+"\n"), 0o600); err != nil {
		return err
	}
	// Made under another name and renamed when complete, so a run that is
	// cut short never leaves half a database behind.
	tmp := filepath.Join(s.dir, "data.new")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	args := []string{"-D", tmp, "-U", user, "--pwfile=" + passFile, "--auth=scram-sha-256",
		"--encoding=UTF8", "--locale=C", "--locale-provider=builtin", "--builtin-locale=C.UTF-8", "--no-instructions"}
	if s.opt.NoSync {
		args = append(args, "--no-sync")
	}
	if err := s.run(ctx, "initdb", args...); err != nil {
		return fmt.Errorf("create the local database: %w", err)
	}
	conf, err := os.OpenFile(filepath.Join(tmp, "postgresql.conf"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = conf.WriteString("\n# To-do for AI writes this file at every start.\ninclude 'todo.conf'\n")
	if err = errors.Join(err, conf.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, dataDir(s.dir))
}

// start writes todo.conf and starts Postgres on s.port.
func (s *Server) start(ctx context.Context) error {
	conf := fmt.Sprintf(`# Written by To-do for AI at every start; changes are lost.
listen_addresses = '127.0.0.1'
port = %d
unix_socket_directories = ''
# One person's to-do list: keep it small.
max_connections = 20
shared_buffers = 16MB
max_wal_size = 128MB
min_wal_size = 32MB
wal_level = minimal
max_wal_senders = 0
max_logical_replication_workers = 0
io_method = sync
jit = off
logging_collector = off
log_checkpoints = off
`, s.port)
	if s.opt.NoSync {
		conf += "fsync = off\n"
	}
	if err := os.WriteFile(filepath.Join(dataDir(s.dir), "todo.conf"), []byte(conf), 0o600); err != nil {
		return err
	}
	logFile := filepath.Join(s.dir, "postgres.log")
	if st, err := os.Stat(logFile); err == nil && st.Size() > 5<<20 {
		_ = os.Remove(logFile + ".old")
		_ = os.Rename(logFile, logFile+".old")
	}
	if err := s.run(ctx, "pg_ctl", "start", "-D", dataDir(s.dir), "-l", logFile, "-w", "-t", "60", "-s"); err != nil {
		return fmt.Errorf("start the local database: %w\n%s", err, tail(logFile, 1000))
	}
	return nil
}

// watch restarts Postgres if it dies while we are running.
func (s *Server) watch() {
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			return
		case <-time.After(2 * time.Second):
		}
		if pid := readPID(s.dir); pid != 0 && isAlive(pid) {
			continue
		}
		s.log.Warn("the local database stopped; starting it again")
		if err := stopLeftover(s.bins, s.dir); err != nil {
			s.log.Error("local database", "err", err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		if err := s.start(ctx); err != nil {
			s.log.Error("local database", "err", err)
		}
		cancel()
	}
}

// stopLeftover ends a Postgres still running in dir, and removes the pid
// file of one that is gone. Without the check, a pid file from before a
// reboot could name an unrelated program that got the same number.
func stopLeftover(bins, dir string) error {
	pid := readPID(dir)
	if pid == 0 {
		return nil
	}
	if isPostgres(pid, dataDir(dir)) {
		return stopServer(bins, dir)
	}
	err := os.Remove(filepath.Join(dataDir(dir), "postmaster.pid"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func stopServer(bins, dir string) error {
	if pid := readPID(dir); pid == 0 || !isPostgres(pid, dataDir(dir)) {
		return nil
	}
	s := &Server{bins: bins, dir: dir}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.run(ctx, "pg_ctl", "stop", "-D", dataDir(dir), "-m", "fast", "-w", "-t", "10", "-s"); err == nil {
		return nil
	}
	// Safe too: the next start replays the write-ahead log.
	if err := s.run(ctx, "pg_ctl", "stop", "-D", dataDir(dir), "-m", "immediate", "-w", "-t", "5", "-s"); err != nil {
		return fmt.Errorf("stop the local database: %w", err)
	}
	return nil
}

// run runs a Postgres program. Its output goes through a file, not a pipe:
// the server that pg_ctl leaves running would keep a pipe open.
func (s *Server) run(ctx context.Context, name string, args ...string) error {
	out, err := os.CreateTemp(s.dir, name+"-*.out")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	cmd := exec.CommandContext(ctx, program(s.bins, name), args...)
	cmd.Dir = s.dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = environ()
	hideWindow(cmd)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, tail(out.Name(), 1000))
	}
	return nil
}

// environ is our environment without what would change how Postgres's
// programs behave. LC_ALL=C: on a Mac, Postgres refuses to start when the
// language settings are missing or unknown, as they are under launchd.
func environ() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		if strings.HasPrefix(k, "PG") || strings.HasPrefix(k, "LC_") || k == "LANG" {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "LC_ALL=C")
}

func readPID(dir string) int {
	b, err := os.ReadFile(filepath.Join(dataDir(dir), "postmaster.pid"))
	if err != nil {
		return 0
	}
	line, _, _ := strings.Cut(string(b), "\n")
	pid, _ := strconv.Atoi(strings.TrimSpace(line))
	return max(pid, 0)
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func tail(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > n {
		_, _ = f.Seek(-n, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return strings.TrimSpace(string(b))
}
