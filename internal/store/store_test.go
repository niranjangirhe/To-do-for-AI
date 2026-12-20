package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "todo.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var v int
	if err := db.Reader().QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != LatestVersion() {
		t.Fatalf("user_version = %d, want %d", v, LatestVersion())
	}
	var mode string
	if err := db.Reader().QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	db.Close()

	db, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	db.Close()
}

func TestRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "todo.db")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.writer.ExecContext(ctx, "PRAGMA user_version = 9999"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, err := Open(ctx, path); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("err = %v, want ErrNewerSchema", err)
	}
}

func TestProgressIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.writer.ExecContext(ctx, `
		INSERT INTO items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
		VALUES ('td_1', 'todo', 't', 'open', '{}', '{}', 'x', 'x');
		INSERT INTO progress (item_id, at, author, step) VALUES ('td_1', 'x', '{}', 'created');`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.writer.ExecContext(ctx, `UPDATE progress SET note = 'changed'`); err == nil {
		t.Fatal("updating progress succeeded, want error")
	}
	// Deleting the item still removes its progress.
	if _, err := db.writer.ExecContext(ctx, `DELETE FROM items WHERE id = 'td_1'`); err != nil {
		t.Fatal(err)
	}
	var n int
	db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM progress`).Scan(&n)
	if n != 0 {
		t.Fatalf("progress rows after delete = %d, want 0", n)
	}
}
