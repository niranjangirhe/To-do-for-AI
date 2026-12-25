package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// Problem is a database that can't be used, in words for the user. Detail
// is the technical message, without the password.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
	err     error
}

func (p *Problem) Error() string { return p.Message }
func (p *Problem) Unwrap() error { return p.err }

// ErrOlderSchema means a list that an older version of the app made and
// that this version hasn't opened yet. Only reading it is refused.
var ErrOlderSchema = errors.New("this list was made by an older version of To-do for AI; use it once with this version, then try again")

// minPostgres is the oldest server version the schema and queries work on
// and that its makers supported when this was written.
const minPostgres = 14

// Report is what Check found.
type Report struct {
	Host     string `json:"host"`
	Provider string `json:"provider,omitempty"`
	HasList  bool   `json:"has_list"` // our tables exist
	Items    int    `json:"items"`
	// Upgrade: an older version made the list, and using it here changes it
	// so that older versions can't open it any more.
	Upgrade bool `json:"upgrade,omitempty"`
}

// Check connects to a database and says whether it can hold the list. It
// changes nothing there. Errors are a *Problem.
func Check(ctx context.Context, address string) (*Report, error) {
	cfg, err := ParseAddress(address)
	if err != nil {
		return nil, Explain(err, address)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	pool := stdlib.OpenDB(*cfg)
	defer pool.Close()
	r := &Report{Host: cfg.Host, Provider: Provider(cfg.Host)}
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, Explain(err, address)
	}
	defer tx.Rollback()

	var version int
	var standby, mayCreate bool
	if err := tx.QueryRowContext(ctx, `
		SELECT current_setting('server_version_num')::int / 10000, pg_is_in_recovery(),
		       has_database_privilege(current_database(), 'CREATE')`).Scan(&version, &standby, &mayCreate); err != nil {
		return nil, Explain(err, address)
	}
	if version < minPostgres {
		return nil, &Problem{Code: "old_postgres",
			Message: fmt.Sprintf("This database runs Postgres %d. To-do for AI needs version %d or newer.", version, minPostgres)}
	}
	if standby {
		return nil, readOnlyProblem("the server is a read-only copy (pg_is_in_recovery)")
	}
	schema, err := schemaVersion(ctx, tx)
	if err != nil {
		return nil, Explain(err, address)
	}
	if schema < 0 {
		if !mayCreate {
			return nil, permissionProblem("the user has no CREATE privilege on the database")
		}
		return r, nil
	}
	r.HasList = true
	if schema > LatestVersion() {
		return nil, Explain(ErrNewerSchema, address)
	}
	if schema == 0 {
		return r, nil
	}
	r.Upgrade = schema < LatestVersion()
	var mayWrite bool
	if err := tx.QueryRowContext(ctx, `
		SELECT has_table_privilege('todo_for_ai.items', 'SELECT') AND has_table_privilege('todo_for_ai.items', 'INSERT')
		   AND has_table_privilege('todo_for_ai.items', 'UPDATE')`).Scan(&mayWrite); err != nil {
		return nil, Explain(err, address)
	}
	if !mayWrite {
		return nil, permissionProblem("the user can't read and write todo_for_ai.items")
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.items`).Scan(&r.Items); err != nil {
		return nil, Explain(err, address)
	}
	return r, nil
}

// schemaVersion is the version of our tables, or -1 if there are none.
func schemaVersion(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (int, error) {
	var exists bool
	if err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		               WHERE n.nspname = 'todo_for_ai' AND c.relname = 'schema_version')`).Scan(&exists); err != nil || !exists {
		return -1, err
	}
	var v int
	err := q.QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&v)
	return v, err
}

func permissionProblem(detail string) *Problem {
	return &Problem{Code: "no_permission", Detail: detail,
		Message: "This database user isn’t allowed to create or change the list. Use the user that owns the database."}
}

func readOnlyProblem(detail string) *Problem {
	return &Problem{Code: "read_only", Detail: detail,
		Message: "This database can only be read. Use the address of the main (primary) database."}
}

// Explain turns a database error into a Problem that says what to do.
// address is only used to name the provider and to keep the password out.
func Explain(err error, address string) *Problem {
	if err == nil {
		return nil
	}
	if p := AsProblem(err); p != nil {
		return p
	}
	host := ""
	if u, _, e := splitAddress(address); e == nil {
		host = u.Hostname()
	}
	provider := Provider(host)
	where := "your provider"
	if provider != "" {
		where = "your " + provider + " dashboard"
	}
	p := &Problem{Code: "other", Message: "The database gave an error.", Detail: hide(err.Error(), passwordOf(address)), err: err}

	var pe *pgconn.PgError
	var dns *net.DNSError
	var ne net.Error
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, ErrNewerSchema):
		p.Code, p.Message, p.Detail = "newer_version", "This list was made by a newer version of To-do for AI. Update the app on this computer first.", ""
	case errors.Is(err, ErrOlderSchema):
		p.Code, p.Message, p.Detail = "older_version", upperFirst(err.Error())+".", ""
	case errors.As(err, &pe):
		switch {
		case pe.Code == "28P01" || pe.Code == "28000" || strings.Contains(text, "tenant or user not found"):
			p.Code, p.Message = "wrong_password", "Wrong user name or password. Copy the address again from "+where+"."
		case pe.Code == "3D000":
			p.Code, p.Message = "no_database", "The server has no database with that name. Copy the address again from "+where+"."
		case pe.Code == "42501":
			d := permissionProblem(p.Detail)
			p.Code, p.Message = d.Code, d.Message
		case pe.Code == "25006":
			d := readOnlyProblem(p.Detail)
			p.Code, p.Message = d.Code, d.Message
		case pe.Code == "53100":
			p.Code, p.Message = "full", "The disk that holds your list is full. Make some room, then try again."
			if provider != "" {
				p.Message = "Your " + provider + " database is full. Make some room there, or raise its limit in " + where + "."
			}
		case pe.Code == "53300":
			p.Code, p.Message = "busy", "The database has too many connections. Try again in a minute."
		case strings.HasPrefix(pe.Code, "57P0"):
			p.Code, p.Message = "no_answer", "The database is starting or stopping. Try again in a minute."
		}
	case strings.Contains(text, "refused tls"):
		p.Code, p.Message = "no_encryption", "This server doesn’t offer an encrypted connection, so your list would be readable on the way. Turn on SSL on the server."
	case strings.Contains(text, "x509") || strings.Contains(text, "tls:"):
		p.Code, p.Message = "certificate", "The server’s security certificate wasn’t accepted. Check the address, or its sslmode setting."
	case errors.As(err, &dns):
		p.Code, p.Message = "host_not_found", "Can’t find "+host+". Check the address and your internet connection."
	case errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH):
		p.Code, p.Message = "no_answer", "Can’t reach "+host+". Check your internet connection."
	case errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, syscall.ECONNREFUSED) || IsUnavailable(err):
		p.Code, p.Message = "no_answer", host+" doesn’t answer. Check the address and your internet connection."
	}
	// Supabase's direct address only exists for IPv6.
	if (p.Code == "host_not_found" || p.Code == "no_answer") && strings.HasPrefix(host, "db.") && provider == "Supabase" {
		p.Message = "Can’t reach Supabase at this address from your network. In Supabase, click Connect and copy the Session pooler address."
	}
	return p
}

func hide(text, password string) string {
	if password == "" {
		return text
	}
	for _, s := range []string{password, url.QueryEscape(password), url.PathEscape(password)} {
		text = strings.ReplaceAll(text, s, "…")
	}
	return text
}

// OpenSource opens a list only to read it: nothing is created or upgraded.
// It returns nil without an error if there is no list at address.
func OpenSource(ctx context.Context, address string) (*DB, error) {
	cfg, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	pool := stdlib.OpenDB(*cfg)
	pool.SetMaxOpenConns(2)
	v, err := schemaVersion(ctx, pool)
	switch {
	case err != nil:
	case v <= 0:
		pool.Close()
		return nil, nil
	case v > LatestVersion():
		err = ErrNewerSchema
	case v < LatestVersion():
		err = ErrOlderSchema
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool, address: address}, nil
}

// Snapshot runs fn in a read-only transaction that sees one moment.
func (db *DB) Snapshot(ctx context.Context, fn func(tx Querier) error) error {
	if err := db.Ready(ctx); err != nil {
		return err
	}
	tx, err := db.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return fn(rebinder{tx, db})
}

// SameDatabase reports whether two open transactions are in one database,
// whatever addresses were used: a lock taken in a shows up in b.
func SameDatabase(ctx context.Context, a, b Querier) (bool, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return false, err
	}
	high, low := binary.BigEndian.Uint32(raw[:4])>>1, binary.BigEndian.Uint32(raw[4:])>>1
	if _, err := a.ExecContext(ctx, `SELECT pg_advisory_xact_lock(?::int, ?::int)`, int64(high), int64(low)); err != nil {
		return false, err
	}
	var same bool
	err := b.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_locks
		               WHERE locktype = 'advisory' AND classid = ?::bigint::oid AND objid = ?::bigint::oid AND objsubid = 2
		                 AND database = (SELECT oid FROM pg_catalog.pg_database WHERE datname = current_database()))`,
		int64(high), int64(low)).Scan(&same)
	return same, err
}
