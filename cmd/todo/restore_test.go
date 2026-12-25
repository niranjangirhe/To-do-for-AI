package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// A list of the version before is saved when the new server opens it, and
// can be put back.
func TestBackupAndRestore(t *testing.T) {
	p := newProgram(t)
	_, ok := p.run("", "add", "From before")
	p.must(ok, "add", nil)
	if files, _ := os.ReadDir(store.BackupDir(p.home)); len(files) != 0 {
		t.Fatalf("a backup of a new list: %v", files)
	}
	_, ok = p.run("", "server", "stop")
	p.must(ok, "stop", nil)
	backToSchema3(t, p.home)

	_, ok = p.run("", "add", "From after")
	p.must(ok, "add after the upgrade", nil)
	files, _ := filepath.Glob(filepath.Join(store.BackupDir(p.home), "list-this-computer-v3-*.jsonl.gz"))
	p.must(len(files) == 1, "backups", files)

	if _, ok := p.run("", "restore", files[0], "--to", "local"); ok {
		t.Error("restored over a list with to-dos")
	}
	if a := p.json("", "config", "test", "database", "local"); a.Items != 2 {
		t.Errorf("after refusing: %+v", a)
	}

	kept := filepath.Join(t.TempDir(), "kept.jsonl.gz")
	if err := os.Rename(files[0], kept); err != nil {
		t.Fatal(err)
	}
	_, ok = p.run("", "reset", "--yes")
	p.must(ok, "reset", nil)
	out, ok := p.run("", "restore", "--to", "local", kept)
	p.must(ok, "restore", out)
	if a := p.json("", "config", "test", "database", "local"); a.Items != 1 {
		t.Errorf("after restoring: %+v", a)
	}
	_, ok = p.run("", "add", "And on")
	p.must(ok, "add after restoring", nil)
}

func backToSchema3(t *testing.T, home string) {
	t.Helper()
	ctx := context.Background()
	address, done, err := localpg.Connect(ctx, home, localpg.Options{Binaries: pgtest.Binaries(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
		DROP FUNCTION todo_for_ai.note_item, todo_for_ai.note_part_of_item, todo_for_ai.note_link, todo_for_ai.note_project CASCADE;
		DROP FUNCTION todo_for_ai.item_did_change, todo_for_ai.this_change;
		DROP TABLE todo_for_ai.list_state, todo_for_ai.changes, todo_for_ai.applied_ops;
		UPDATE todo_for_ai.schema_version SET version = 3;`); err != nil {
		t.Fatal(err)
	}
}
