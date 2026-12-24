package store

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func open(t *testing.T, address string) *DB {
	t.Helper()
	db, err := Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenMigratesAndReopens(t *testing.T) {
	address := pgtest.NewDatabase(t)
	for range 2 {
		var v int
		if err := open(t, address).Reader().QueryRowContext(context.Background(),
			"SELECT version FROM todo_for_ai.schema_version").Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != LatestVersion() {
			t.Fatalf("version = %d, want %d", v, LatestVersion())
		}
	}
}

// A list made by 0.5 (schema 1) gets the newer tables and keeps what it holds.
func TestUpgradesAnOlderList(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	pool, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	first, err := migrationFiles.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, `
		CREATE SCHEMA todo_for_ai;
		CREATE TABLE todo_for_ai.schema_version (version integer NOT NULL);
		INSERT INTO todo_for_ai.schema_version VALUES (1);`+string(first)+`
		INSERT INTO todo_for_ai.items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
		VALUES ('td_old001', 'todo', 'From 0.5', 'blocked', '{}', '{}', now(), now());`); err != nil {
		t.Fatal(err)
	}
	pool.Close()

	db := open(t, address)
	var v, items, questions, links int
	if err := db.Reader().QueryRowContext(ctx, `
		SELECT (SELECT version FROM todo_for_ai.schema_version), (SELECT count(*) FROM todo_for_ai.items),
		       (SELECT count(*) FROM todo_for_ai.questions), (SELECT count(*) FROM todo_for_ai.links)`).
		Scan(&v, &items, &questions, &links); err != nil {
		t.Fatal(err)
	}
	if v != LatestVersion() || v < 3 || items != 1 || questions != 0 || links != 0 {
		t.Errorf("version %d, %d items, %d questions, %d links", v, items, questions, links)
	}
}

// Two devices may open a new online database at the same moment.
func TestMigrationsDontRace(t *testing.T) {
	address := pgtest.NewDatabase(t)
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Go(func() {
			db, err := Open(context.Background(), address)
			if err == nil {
				db.Close()
			}
			errs[i] = err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	db := open(t, address)
	if _, err := db.pool.ExecContext(ctx, "UPDATE todo_for_ai.schema_version SET version = 9999"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, address); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("err = %v, want ErrNewerSchema", err)
	}
}

func TestProgressIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	db := open(t, pgtest.NewDatabase(t))
	if _, err := db.pool.ExecContext(ctx, `
		INSERT INTO todo_for_ai.items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
		VALUES ('td_1', 'todo', 't', 'open', '{}', '{}', now(), now());
		INSERT INTO todo_for_ai.progress (item_id, at, author, step) VALUES ('td_1', now(), '{}', 'created');`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.ExecContext(ctx, `UPDATE todo_for_ai.progress SET note = 'changed'`); err == nil {
		t.Fatal("updating progress succeeded, want error")
	}
	// Deleting the item still removes its progress.
	if _, err := db.pool.ExecContext(ctx, `DELETE FROM todo_for_ai.items WHERE id = 'td_1'`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.progress`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("progress rows after delete = %d (%v), want 0", n, err)
	}
}

func TestParseAddress(t *testing.T) {
	cases := []struct {
		address string
		ok, tls bool
	}{
		{"postgres://u:p@db.example.com:5432/postgres", true, true},
		{"postgresql://u:p@db.example.com/postgres?sslmode=require", true, true},
		{"postgres://u:p@db.example.com/postgres?sslmode=verify-full", true, true},
		{"postgres://u:p@127.0.0.1:5432/postgres?sslmode=disable", true, false},
		{"postgres://u:secret@db.example.com/postgres?sslmode=disable", false, false},
		{"postgres://u:secret@db.example.com/postgres?sslmode=prefer", false, false},
		{"postgres://u:secret%@db.example.com/postgres", false, false},
		{"https://u:secret@db.example.com", false, false},
		{"u:secret@db.example.com", false, false},
		{"", false, false},
	}
	for _, c := range cases {
		cfg, err := ParseAddress(c.address)
		if (err == nil) != c.ok {
			t.Errorf("%q: err = %v, want ok %v", c.address, err, c.ok)
			continue
		}
		if err != nil {
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("%q: the error shows the password: %v", c.address, err)
			}
			continue
		}
		if (cfg.TLSConfig != nil) != c.tls {
			t.Errorf("%q: TLS = %v, want %v", c.address, cfg.TLSConfig != nil, c.tls)
		}
		for _, f := range cfg.Fallbacks {
			if c.tls && f.TLSConfig == nil {
				t.Errorf("%q: falls back to an unencrypted connection", c.address)
			}
		}
	}
}

func TestLost(t *testing.T) {
	ctx := context.Background()
	db := open(t, pgtest.NewDatabase(t))
	ask := func() error { _, err := db.Reader().ExecContext(ctx, "SELECT 1"); return err }
	if err := ask(); err != nil || db.Lost() != nil {
		t.Fatalf("working: %v, %v", err, db.Lost())
	}
	if _, err := db.Reader().ExecContext(ctx, "SELECT nonsense"); err == nil || db.Lost() != nil {
		t.Fatalf("a bad query isn't a lost database: %v, %v", err, db.Lost())
	}
	db.note(ctx, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED})
	if p := db.Lost(); p == nil || p.Code != "no_answer" {
		t.Fatalf("lost: %+v", p)
	}
	// Asking again finds out that it is back.
	db.lost.checked = time.Now().Add(-time.Minute)
	db.Lost()
	for range 100 {
		if db.Lost() == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("still lost")
}

func TestUnreachableDatabase(t *testing.T) {
	_, err := Open(context.Background(), "postgres://u:secret@127.0.0.1:1/x?sslmode=disable")
	if err == nil || !IsUnavailable(err) {
		t.Fatalf("err = %v, want unavailable", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("the error shows the password: %v", err)
	}
}
