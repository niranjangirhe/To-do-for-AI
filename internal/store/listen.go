package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// channel is the Postgres notification channel all servers of a list use.
// Notifications stay within one database.
const channel = "todo_for_ai"

// MaxNotice is the longest text Notify can send; Postgres allows just under
// 8000 bytes.
const MaxNotice = 7900

var ( // tests shorten these
	// While queries are this recent, the database can't have gone to sleep:
	// losing the connection then means a network problem, so connect again.
	listenRecent = 30 * time.Second
	// The same when the network broke the connection, not the other side: the
	// database is probably still up, as Neon waits five minutes.
	listenAwake = 5 * time.Minute
	// How long after the last sign of life a query also checks the listening
	// connection. One that broke while the computer slept looks fine
	// otherwise, for minutes.
	listenCheck = 20 * time.Second // less than listenRecent
	listenPing  = 10 * time.Second
	// A connection that lasted this long wasn't a failed attempt.
	listenStable  = time.Minute
	listenMinWait = time.Second
	listenMaxWait = time.Minute
)

// use remembers when the database last answered a query.
type use struct {
	mu   sync.Mutex
	last time.Time
	wake chan struct{} // holds one token if there was a query since the last look
}

func (u *use) note() {
	u.mu.Lock()
	// Without the monotonic clock, which stops while a Mac sleeps: a query
	// from before the night would still be recent in the morning.
	u.last = time.Now().Round(0)
	u.mu.Unlock()
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

func (u *use) within(d time.Duration) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	ago := time.Since(u.last)
	return ago >= 0 && ago < d // negative: the clock was set back
}

// networkBroke reports whether a connection ended because of the network
// here, not because the other side closed it. When in doubt it says no.
func networkBroke(err error) bool {
	var ne net.Error
	var dns *net.DNSError
	if errors.As(err, &dns) || pgconn.Timeout(err) || (errors.As(err, &ne) && ne.Timeout()) {
		return true
	}
	for _, e := range []syscall.Errno{
		syscall.ENETDOWN, syscall.ENETUNREACH, syscall.EHOSTUNREACH, syscall.ECONNABORTED,
		10050, 10051, 10053, 10060, 10065, // the same on Windows, and its timeout
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// Notify sends text to every server that listens on this database, this one
// included, when the transaction q belongs to is committed.
func Notify(ctx context.Context, q Querier, text string) error {
	_, err := q.ExecContext(ctx, `SELECT pg_notify(?, ?)`, channel, text)
	return err
}

// Listen calls got for every Notify, from any server, until stop is called.
// Notifications sent while it isn't connected are lost, so it calls
// connected each time it starts to listen: whatever was read before may be
// out of date by then.
//
// An online database that sleeps when unused (Neon) drops the connection
// when it does, and connecting would wake it. So after losing the connection
// Listen waits until a query has woken the database anyway.
//
// got and connected must not block.
func (db *DB) Listen(log *slog.Logger, connected func(), got func(text string)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait := listenMinWait
		for {
			began := time.Now()
			err := db.listen(ctx, connected, got)
			if ctx.Err() != nil {
				return
			}
			// The technical message: it never holds the password.
			log.Debug("live changes from other devices paused", "err", Explain(err, db.address).Detail)
			if time.Since(began) >= listenStable {
				wait = listenMinWait
			}

			// Is the database still awake? Then connecting doesn't disturb it.
			// If not, only a query from now on counts, also one during the pause.
			awake := db.use.within(listenRecent) || (networkBroke(err) && db.use.within(listenAwake))
			select {
			case <-db.use.wake:
			default:
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, listenMaxWait)
			if awake {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-db.use.wake:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// listen holds one connection and returns when it is lost.
func (db *DB) listen(ctx context.Context, connected func(), got func(string)) error {
	cfg, err := ParseAddress(directAddress(db.address))
	if err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		conn.Close(ctx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	connected()
	for {
		n, err := db.waitForNotice(ctx, conn)
		switch {
		case n != "":
			got(n)
		case ctx.Err() != nil:
			return ctx.Err()
		case conn.IsClosed():
			return err
		case err != nil:
			// A query went through; does this connection still work too?
			pctx, cancel := context.WithTimeout(ctx, listenPing)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return err
			}
		}
	}
}

// waitForNotice returns the next notification. It gives up, with an error
// that leaves conn open, when the database is used after listenCheck.
func (db *DB) waitForNotice(ctx context.Context, conn *pgx.Conn) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	check := time.After(listenCheck)
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-check:
		}
		select {
		case <-ctx.Done():
		case <-db.use.wake:
			cancel()
		}
	}()
	n, err := conn.WaitForNotification(ctx)
	if n != nil {
		return n.Payload, nil
	}
	return "", err
}

// Identity names the database at address, without the password: the same
// for Neon's direct and pooled address. The user counts too, as all of
// Supabase's projects share their pooler's host and database name.
func Identity(address string) (string, error) {
	c, err := ParseAddress(directAddress(address))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s@%s/%s", c.User, net.JoinHostPort(strings.ToLower(c.Host), strconv.Itoa(int(c.Port))), c.Database), nil
}

// directAddress is the address to listen at. Neon's pooler, whose host name
// has "-pooler" after the endpoint, doesn't pass notifications on.
func directAddress(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return address
	}
	host := u.Hostname()
	endpoint, rest, _ := strings.Cut(host, ".")
	if !strings.HasSuffix(strings.ToLower(host), ".neon.tech") || !strings.HasSuffix(endpoint, "-pooler") {
		return address
	}
	u.Host = strings.TrimSuffix(endpoint, "-pooler") + "." + rest + strings.TrimPrefix(u.Host, host)
	return u.String()
}
