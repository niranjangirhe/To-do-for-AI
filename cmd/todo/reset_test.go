package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

func TestResetStartsWithAnEmptyList(t *testing.T) {
	p := newProgram(t)
	if _, ok := p.run("", "add", "Old to-do"); !ok {
		t.Fatal("add failed")
	}
	before, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	saved := *before
	saved.SavedDatabaseURL = "postgresql://sam:hunter2@db.example.com/list"
	if err := saved.Save(p.home); err != nil {
		t.Fatal(err)
	}

	// Without the word, nothing happens.
	if out, ok := p.run("no\n", "reset"); ok || !strings.Contains(out, "Your online list at db.example.com is not deleted.") {
		t.Fatalf("reset without confirming: %v, %s", ok, out)
	}
	if a := p.json("", "config", "test", "database", "local"); a.Items != 1 {
		t.Fatalf("after a cancelled reset: %+v", a)
	}

	backup := filepath.Join(store.BackupDir(p.home), "list.jsonl.gz")
	if err := errors.Join(os.MkdirAll(filepath.Dir(backup), 0o700), os.WriteFile(backup, nil, 0o600)); err != nil {
		t.Fatal(err)
	}

	out, ok := p.run("", "reset", "--yes")
	if !ok || !strings.Contains(out, "empty list") || !strings.Contains(out, "stays in your database") {
		t.Fatalf("reset: %v, %s", ok, out)
	}
	if a := p.json("", "config", "test", "database", "local"); !a.OK || a.Items != 0 {
		t.Errorf("after the reset: %+v", a)
	}
	after, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	if after.OnlineDatabase() != "" {
		t.Error("the online address is still there")
	}
	if after.Token != before.Token || after.Port != before.Port {
		t.Error("agents would have to be set up again: the port or token changed")
	}
	if _, err := os.Stat(localpg.Dir(p.home) + ".deleted"); err == nil {
		t.Error("the old list is still on disk")
	}
	if _, err := os.Stat(backup); err == nil {
		t.Error("the backup of the old list is still on disk")
	}
	// It is a list like any other.
	if _, ok := p.run("", "add", "New to-do"); !ok {
		t.Error("add failed after the reset")
	}
	if a := p.json("", "config", "test", "database", "local"); a.Items != 1 {
		t.Errorf("after adding: %+v", a)
	}
}
