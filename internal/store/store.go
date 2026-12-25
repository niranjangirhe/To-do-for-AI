// Package store opens the Postgres database and applies migrations. The
// database is either the private one `todo` runs on this computer
// (internal/localpg) or an online one; the code is the same for both.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrationLock is the advisory lock that lets one server migrate at a time.
const migrationLock = 7306_0823

// Querier runs SQL. Queries use ? for parameters.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB is a pool of connections. Several servers may share one database, so
// writes that depend on a row's current value must lock it first.
type DB struct {
	pool    *sql.DB
	address string
	lost    lost
	use     use
	// Backup is the file with the list as it was before Open upgraded it to
	// a newer schema. Empty if it didn't, or wasn't told where to put one.
	Backup string

	open   func(ctx context.Context) error // connects and migrates; see Ready
	opened atomic.Bool
	turn   chan struct{} // held while open runs
}

// Open connects to the database at address (postgres://…) and migrates it
// to the latest schema, without a backup. For lists of the user there is
// OpenWithBackup.
func Open(ctx context.Context, address string) (*DB, error) {
	return OpenWithBackup(ctx, address, "")
}

// OpenWithBackup is Open, but a list made by an older version is saved to a
// file in the folder dir before it is upgraded. If that fails, it isn't.
func OpenWithBackup(ctx context.Context, address, dir string) (*DB, error) {
	db, err := OpenLater(address, dir, nil)
	if err != nil {
		return nil, err
	}
	if err := db.Ready(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// OpenLater is OpenWithBackup for a database that may be out of reach now:
// it connects when it is first needed. opened, if not nil, runs right after
// that worked.
func OpenLater(address, dir string, opened func(*DB)) (*DB, error) {
	cfg, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	pool := stdlib.OpenDB(*cfg)
	pool.SetMaxOpenConns(8)
	// Idle connections are closed, so an online database that sleeps when
	// unused (Neon) can do so.
	pool.SetMaxIdleConns(4)
	pool.SetConnMaxIdleTime(time.Minute)
	db := &DB{pool: pool, address: address, use: use{wake: make(chan struct{}, 1)}, turn: make(chan struct{}, 1)}
	db.open = func(ctx context.Context) (err error) {
		if db.Backup, err = migrate(ctx, pool, dir, cfg.Host); err == nil && opened != nil {
			opened(db)
		}
		return err
	}
	return db, nil
}

// Ready connects and migrates if that wasn't done yet (see OpenLater).
// Write and Snapshot call it by themselves, Reader can't.
func (db *DB) Ready(ctx context.Context) error {
	if db.open == nil || db.opened.Load() {
		return nil
	}
	select {
	case db.turn <- struct{}{}:
		defer func() { <-db.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if db.opened.Load() {
		return nil
	}
	err := db.open(ctx)
	db.note(ctx, err)
	if err == nil {
		db.opened.Store(true)
	}
	return err
}

// ParseAddress checks a database address. Errors never contain the password.
func ParseAddress(address string) (*pgx.ConnConfig, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" {
		// url.Parse errors quote the address, so they are left out.
		return nil, errors.New("the database address must look like postgres://user:password@host:5432/database (special characters in the password must be percent-encoded)")
	}
	if !isLoopback(u.Hostname()) {
		q := u.Query()
		switch q.Get("sslmode") {
		case "":
			q.Set("sslmode", "require")
			u.RawQuery = q.Encode()
		case "require", "verify-ca", "verify-full":
		default:
			return nil, fmt.Errorf("sslmode=%s would send your list unencrypted; use sslmode=require or verify-full", q.Get("sslmode"))
		}
	}
	cfg, err := pgx.ParseConfig(u.String())
	if err != nil {
		return nil, errors.New("the database address has a setting that isn't valid; check it against the one your provider shows")
	}
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = 10 * time.Second
	}
	// No named prepared statements: connection poolers in transaction mode
	// (Supabase port 6543) don't support them.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	if cfg.RuntimeParams["application_name"] == "" {
		cfg.RuntimeParams["application_name"] = "todo-for-ai"
	}
	return cfg, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

// Close closes all connections.
func (db *DB) Close() error { return db.pool.Close() }

// Reader runs single queries outside a transaction.
func (db *DB) Reader() Querier { return rebinder{db.pool, db} }

// Write runs fn in a transaction.
func (db *DB) Write(ctx context.Context, fn func(tx Querier) error) error {
	if err := db.Ready(ctx); err != nil {
		return err
	}
	tx, err := db.pool.BeginTx(ctx, nil)
	db.note(ctx, err)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after Commit
	if err := fn(rebinder{tx, db}); err != nil {
		return err
	}
	return tx.Commit()
}

// rebinder turns ? parameters into Postgres's $1, $2, … and cleans text.
// It also notes whether the database still answers (see DB.Lost).
type rebinder struct {
	q  Querier
	db *DB
}

func (r rebinder) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := r.q.ExecContext(ctx, rebind(query), clean(args)...)
	r.db.note(ctx, err)
	return res, err
}

func (r rebinder) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := r.q.QueryContext(ctx, rebind(query), clean(args)...)
	r.db.note(ctx, err)
	return rows, err
}

func (r rebinder) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	row := r.q.QueryRowContext(ctx, rebind(query), clean(args)...)
	r.db.note(ctx, row.Err())
	return row
}

// rebind replaces every ?; our SQL has none inside literals or operators.
func rebind(query string) string {
	var b strings.Builder
	n := 0
	for {
		i := strings.IndexByte(query, '?')
		if i < 0 {
			b.WriteString(query)
			return b.String()
		}
		n++
		b.WriteString(query[:i])
		b.WriteString("$" + strconv.Itoa(n))
		query = query[i+1:]
	}
}

// clean removes what Postgres text can't hold: NUL characters and invalid
// UTF-8. Named string types become plain strings.
func clean(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		if v := reflect.ValueOf(a); v.IsValid() && v.Kind() == reflect.String {
			a = strings.ToValidUTF8(strings.ReplaceAll(v.String(), "\x00", ""), "\uFFFD")
		}
		out[i] = a
	}
	return out
}

// ErrNewerSchema means the database was written by a newer version of the app.
var ErrNewerSchema = errors.New("database was created by a newer version of To-do for AI; please upgrade")

// IsUnavailable reports whether err means the database couldn't be reached,
// as opposed to a query that failed.
func IsUnavailable(err error) bool {
	var ce *pgconn.ConnectError
	var ne net.Error
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		// 08: connection errors; 57P0x: the server is stopping or starting.
		return strings.HasPrefix(pe.Code, "08") || strings.HasPrefix(pe.Code, "57P0") || errors.As(err, &ce)
	}
	// The last ones: a connection that broke while or before it was used.
	return errors.As(err, &ce) || errors.As(err, &ne) || pgconn.SafeToRetry(err) ||
		errors.Is(err, pgconn.ErrConnClosed) || errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.ErrUnexpectedEOF)
}

// IsFull reports whether err means that there is no room left where the
// database is: on the disk of this computer, or in what an online one allows.
func IsFull(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "53100"
}

// IsCollision reports whether a change failed only because of another one at
// the same moment, so that it is worth trying again.
func IsCollision(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (strings.HasPrefix(pe.Code, "40") || pe.Code == "23503")
}

// FullMessage is what to do about IsFull, for a list in use.
const FullMessage = "The disk that holds your list is full, so this wasn’t saved. Make some room, then try again."

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		name := e.Name()
		num, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("bad migration file name %q", name)
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("bad migration file name %q", name)
		}
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// LatestVersion is the schema version this build migrates to.
func LatestVersion() int {
	ms, err := loadMigrations()
	if err != nil || len(ms) == 0 {
		return 0
	}
	return ms[len(ms)-1].version
}

// migrate runs in one transaction: a migration that fails changes nothing.
// It returns the backup it made in dir, if any.
func migrate(ctx context.Context, db *sql.DB, dir, host string) (backup string, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	current, err := lockSchema(ctx, tx)
	if err != nil {
		return "", err
	}
	latest := LatestVersion()
	if current > latest {
		return "", ErrNewerSchema
	}
	if current > 0 && current < latest && dir != "" {
		if backup, err = writeBackup(ctx, db, dir, host, current); err != nil {
			var file *fs.PathError
			if errors.As(err, &file) {
				return "", &Problem{Code: "no_backup", Detail: err.Error(), err: err,
					Message: "Your list has to be upgraded for this version, but it couldn’t be backed up first. Check the free space on this computer."}
			}
			return "", fmt.Errorf("back up the list before upgrading it: %w", err)
		}
	}
	if err := upgrade(ctx, tx, current, latest); err != nil {
		if backup != "" {
			os.Remove(backup) // the list is as it was; the next attempt saves it again
		}
		return "", err
	}
	return backup, tx.Commit()
}

// lockSchema makes other servers wait with their upgrade until tx ends, and
// returns the schema version, 0 for a new list.
func lockSchema(ctx context.Context, tx *sql.Tx) (current int, err error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
		return 0, fmt.Errorf("wait for other servers to finish upgrading the database: %w", err)
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('todo_for_ai.schema_version') IS NOT NULL`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	if exists {
		if err := tx.QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&current); err != nil {
			return 0, fmt.Errorf("read schema version: %w", err)
		}
	} else if _, err := tx.ExecContext(ctx, `
		CREATE SCHEMA IF NOT EXISTS todo_for_ai;
		CREATE TABLE todo_for_ai.schema_version (version integer NOT NULL);
		INSERT INTO todo_for_ai.schema_version VALUES (0);`); err != nil {
		return 0, fmt.Errorf("create tables (the database user needs permission to create a schema): %w", err)
	}
	return current, nil
}

// upgrade applies the migrations after version from, up to version to.
func upgrade(ctx context.Context, tx *sql.Tx, from, to int) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.version <= from || m.version > to {
			continue
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE todo_for_ai.schema_version SET version = $1`, m.version); err != nil {
			return err
		}
	}
	return nil
}
