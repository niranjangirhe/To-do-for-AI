package store

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

type listening struct {
	db        *DB
	admin     *sql.DB // its queries don't count as using the list
	connected chan struct{}
	got       chan string
}

func startListening(t *testing.T, recent, check time.Duration) *listening {
	t.Helper()
	set(t, &listenRecent, recent)
	set(t, &listenCheck, check)
	return listenAt(t, pgtest.NewDatabase(t), func(a string) string { return a })
}

// listenAt listens at via(address), such as a proxy.
func listenAt(t *testing.T, address string, via func(string) string) *listening {
	t.Helper()
	db, err := Open(context.Background(), via(address))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	l := &listening{db: db, admin: admin, connected: make(chan struct{}, 10), got: make(chan string, 100)}
	stop := db.Listen(slog.New(slog.DiscardHandler), func() { l.connected <- struct{}{} }, func(s string) { l.got <- s })
	t.Cleanup(func() {
		stop()
		admin.Close()
		db.Close()
	})
	wait(t, l.connected, "connected")
	return l
}

// set changes a duration until the test ends. Call it before listening, so
// that it is put back after the listener stopped.
func set(t *testing.T, v *time.Duration, d time.Duration) {
	old := *v
	*v = d
	t.Cleanup(func() { *v = old })
}

func (l *listening) query(t *testing.T) {
	t.Helper()
	if _, err := l.db.Reader().ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatal(err)
	}
}

func wait[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("not %s within 10s", what)
		panic("unreachable")
	}
}

// send notifies without using l.db, like another device.
func (l *listening) send(t *testing.T, text string) {
	t.Helper()
	if _, err := l.admin.Exec(`SELECT pg_notify($1, $2)`, channel, text); err != nil {
		t.Fatal(err)
	}
}

func (l *listening) listeners(t *testing.T) (n int) {
	t.Helper()
	if err := l.admin.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND query LIKE 'LISTEN%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (l *listening) drop(t *testing.T) {
	t.Helper()
	if _, err := l.admin.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND query LIKE 'LISTEN%'`); err != nil {
		t.Fatal(err)
	}
}

// A database that went to sleep drops its connections. Connecting again by
// itself would keep it awake for ever.
func TestListenLetsDatabaseSleep(t *testing.T) {
	l := startListening(t, 0, time.Hour)
	if _, err := l.db.Reader().ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	l.drop(t)
	time.Sleep(2500 * time.Millisecond) // more than the first pause of 1s
	if n := l.listeners(t); n != 0 || len(l.connected) != 0 {
		t.Fatalf("connected again without a query (%d listeners)", n)
	}
	// Someone opens the list.
	if _, err := l.db.Reader().ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	wait(t, l.connected, "connected again")
	l.send(t, "after")
	if got := wait(t, l.got, "notified"); got != "after" {
		t.Errorf("got %q", got)
	}
}

// Lost while in use: a network problem, so no query is needed.
func TestListenReconnectsWhileInUse(t *testing.T) {
	l := startListening(t, time.Hour, time.Hour)
	if _, err := l.db.Reader().ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	l.drop(t)
	wait(t, l.connected, "connected again")
}

// Checking the connection must neither break it nor lose notifications.
func TestListenChecksKeepNotifications(t *testing.T) {
	l := startListening(t, time.Hour, time.Millisecond)
	const n = 60
	for range n {
		if _, err := l.db.Reader().ExecContext(context.Background(), "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		l.send(t, "x")
		time.Sleep(2 * time.Millisecond)
	}
	for range n {
		wait(t, l.got, "notified")
	}
	if len(l.connected) != 0 {
		t.Error("a check broke the connection")
	}
}

// Someone opens the list during the pause between two attempts.
func TestListenRemembersQueriesDuringThePause(t *testing.T) {
	set(t, &listenMinWait, 1500*time.Millisecond)
	l := startListening(t, 0, time.Hour)
	l.drop(t)
	time.Sleep(500 * time.Millisecond) // the loss is noticed, the pause isn't over
	l.query(t)
	wait(t, l.connected, "connected again")
}

// The monotonic clock stops while a Mac sleeps, so it can't tell how long
// ago a query was.
func TestLastUseIsWallClock(t *testing.T) {
	u := use{wake: make(chan struct{}, 1)}
	u.note()
	if u.last != u.last.Round(0) {
		t.Error("the time of the last query has a monotonic reading")
	}
	if !u.within(time.Minute) {
		t.Error("a query just now isn't recent")
	}
	for _, ago := range []time.Duration{2 * time.Minute, -time.Hour} {
		u.last = time.Now().Round(0).Add(-ago)
		if u.within(time.Minute) {
			t.Errorf("a query %v ago is recent", ago)
		}
	}
}

// proxy passes connections on to a database. freeze makes the open ones
// go silent without closing, as when the network goes away.
type proxy struct {
	mu     sync.Mutex
	frozen *atomic.Bool // of the connections made from now on
}

func (p *proxy) freeze() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.frozen.Store(true)
	p.frozen = new(atomic.Bool)
}

// start returns the address to use in place of address.
func (p *proxy) start(t *testing.T, address string) string {
	t.Helper()
	p.frozen = new(atomic.Bool)
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	to := u.Host
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	pass := func(dst, src net.Conn, frozen *atomic.Bool) {
		defer dst.Close()
		buf := make([]byte, 32<<10)
		for {
			n, err := src.Read(buf)
			if err != nil {
				return
			}
			if frozen.Load() {
				continue
			}
			if _, err := dst.Write(buf[:n]); err != nil {
				return
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			d, err := net.Dial("tcp", to)
			if err != nil {
				c.Close()
				continue
			}
			p.mu.Lock()
			frozen := p.frozen
			p.mu.Unlock()
			go pass(c, d, frozen)
			go pass(d, c, frozen)
		}
	}()
	u.Host = ln.Addr().String()
	return u.String()
}

// The network goes away while the list is open but quiet: longer ago than
// listenRecent, but the database is still awake.
func TestListenReconnectsAfterNetworkLoss(t *testing.T) {
	set(t, &listenRecent, 0)
	set(t, &listenAwake, time.Hour)
	set(t, &listenCheck, 10*time.Millisecond)
	set(t, &listenPing, 300*time.Millisecond)
	var p proxy
	l := listenAt(t, pgtest.NewDatabase(t), func(a string) string { return p.start(t, a) })
	l.db.pool.SetMaxIdleConns(0) // queries use new connections, which work
	p.freeze()
	l.query(t) // makes the listener check its connection
	wait(t, l.connected, "connected again")
	l.send(t, "after")
	if got := wait(t, l.got, "notified"); got != "after" {
		t.Errorf("got %q", got)
	}
}

func TestNetworkBroke(t *testing.T) {
	op := func(err error) error { return fmt.Errorf("receive: %w", &net.OpError{Op: "read", Err: err}) }
	for _, c := range []struct {
		err  error
		want bool
	}{
		{op(os.NewSyscallError("read", syscall.ENETDOWN)), true},
		{op(os.NewSyscallError("read", syscall.ETIMEDOUT)), true},
		{op(os.NewSyscallError("connect", syscall.EHOSTUNREACH)), true},
		{op(&net.DNSError{Err: "no such host", Name: "x"}), true},
		{context.DeadlineExceeded, true},
		// The other side closed it: perhaps the database went to sleep.
		{&pgconn.PgError{Code: "57P01"}, false},
		{io.ErrUnexpectedEOF, false},
		{op(os.NewSyscallError("read", syscall.ECONNRESET)), false},
	} {
		if got := networkBroke(c.err); got != c.want {
			t.Errorf("networkBroke(%v) = %v", c.err, got)
		}
	}
}

func TestDirectAddress(t *testing.T) {
	for in, want := range map[string]string{
		"postgres://u:p%40@ep-a-b-1-pooler.eu-central-1.aws.neon.tech/db?sslmode=require": "postgres://u:p%40@ep-a-b-1.eu-central-1.aws.neon.tech/db?sslmode=require",
		"postgres://u:p@ep-a-pooler.x.neon.tech:5432/db":                                  "postgres://u:p@ep-a.x.neon.tech:5432/db",
		"postgres://u:p@ep-a.x.neon.tech/db":                                              "postgres://u:p@ep-a.x.neon.tech/db",
		"postgres://u:p@aws-0-eu.pooler.supabase.com:5432/db":                             "postgres://u:p@aws-0-eu.pooler.supabase.com:5432/db",
		"postgres://u:p@my-pooler.example.com/db":                                         "postgres://u:p@my-pooler.example.com/db",
	} {
		if got := directAddress(in); got != want {
			t.Errorf("directAddress(%q) = %q, want %q", in, got, want)
		}
	}
}
