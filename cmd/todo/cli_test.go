package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLinkTo(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "app", "todo")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("#!/bin/sh\necho 'todo test'\n"), 0o755)
	link := filepath.Join(dir, "bin", "todo")

	if changed, err := linkTo(link, target); err != nil || !changed {
		t.Fatalf("first link: changed=%v err=%v", changed, err)
	}
	if !pointsTo(link, target) {
		t.Fatal("link doesn't point at target")
	}
	if changed, err := linkTo(link, target); err != nil || changed {
		t.Fatalf("second link: changed=%v err=%v, want no change", changed, err)
	}

	// A `make install` copy (a todo binary) is replaced...
	os.Remove(link)
	os.WriteFile(link, []byte("#!/bin/sh\necho 'todo dev'\n"), 0o755)
	if changed, err := linkTo(link, target); err != nil || !changed || !pointsTo(link, target) {
		t.Fatalf("replace copy: changed=%v err=%v", changed, err)
	}
	// ...some other program isn't.
	os.Remove(link)
	os.WriteFile(link, []byte("#!/bin/sh\necho other\n"), 0o755)
	if _, err := linkTo(link, target); err == nil {
		t.Fatal("replaced a program that isn't todo")
	}
}

func TestAddToZprofile(t *testing.T) {
	unixOnly(t)
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	p := filepath.Join(home, ".zprofile")
	os.WriteFile(p, []byte("export FOO=1"), 0o644)

	if added, err := addToZprofile(home, dir); err != nil || !added {
		t.Fatalf("added=%v err=%v", added, err)
	}
	if added, _ := addToZprofile(home, dir); added {
		t.Fatal("added the PATH line twice")
	}
	data, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(data), "export FOO=1\n") || !strings.Contains(string(data), `export PATH="$HOME/.local/bin:$PATH"`) {
		t.Fatalf("unexpected .zprofile:\n%s", data)
	}

	// Already on the PATH some other way: left alone.
	home2 := t.TempDir()
	os.WriteFile(filepath.Join(home2, ".zprofile"), []byte("path+=(~/.local/bin)\n"), 0o644)
	if added, _ := addToZprofile(home2, filepath.Join(home2, ".local", "bin")); added {
		t.Fatal("added a line although ~/.local/bin is already there")
	}
}

func TestRemoveFromZprofile(t *testing.T) {
	unixOnly(t)
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	p := filepath.Join(home, ".zprofile")
	before := "export FOO=1\n"
	os.WriteFile(p, []byte(before), 0o644)
	addToZprofile(home, dir)
	os.WriteFile(p, append(must(os.ReadFile(p)), []byte("export BAR=2\n")...), 0o644)

	// Something else lives in ~/.local/bin: the PATH line stays.
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "other"), nil, 0o755)
	if removed, err := removeFromZprofile(home, dir); err != nil || removed {
		t.Fatalf("removed=%v err=%v, want kept while ~/.local/bin isn't empty", removed, err)
	}

	os.Remove(filepath.Join(dir, "other"))
	if removed, err := removeFromZprofile(home, dir); err != nil || !removed {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
	if got := string(must(os.ReadFile(p))); got != before+"export BAR=2\n" {
		t.Fatalf("unexpected .zprofile:\n%q", got)
	}
	if removed, _ := removeFromZprofile(home, dir); removed {
		t.Fatal("removed twice")
	}

	// No .zprofile at all: nothing to do.
	if removed, err := removeFromZprofile(t.TempDir(), dir); err != nil || removed {
		t.Fatalf("missing file: removed=%v err=%v", removed, err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// unixOnly skips tests of `todo cli install`, which links todo into a Unix
// bin folder and edits ~/.zprofile; the tests also fake todo with a shell
// script. The Windows app will put todo on the PATH its own way.
func unixOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix only")
	}
}
