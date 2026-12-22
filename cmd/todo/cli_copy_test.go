package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.exe")
	dst := filepath.Join(dir, "bin", "todo.exe")
	os.WriteFile(src, []byte("v1"), 0o755)

	if changed, err := replaceFile(src, dst); err != nil || !changed {
		t.Fatalf("first copy: changed=%v err=%v", changed, err)
	}
	if changed, err := replaceFile(src, dst); err != nil || changed {
		t.Fatalf("same content: changed=%v err=%v, want no change", changed, err)
	}

	os.WriteFile(src, []byte("v2"), 0o755)
	if changed, err := replaceFile(src, dst); err != nil || !changed {
		t.Fatalf("update: changed=%v err=%v", changed, err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "v2" {
		t.Fatalf("dst = %q, want v2", b)
	}
	old, _ := filepath.Glob(dst + ".old-*")
	if len(old) != 1 {
		t.Fatalf("old copies: %v, want 1", old)
	}
	removeOldCopies(filepath.Dir(dst))
	if old, _ := filepath.Glob(dst + ".old-*"); len(old) != 0 {
		t.Fatalf("old copies left: %v", old)
	}
	if _, err := os.Stat(dst + ".new"); !os.IsNotExist(err) {
		t.Fatal(".new file left behind")
	}
}

func TestPathEntries(t *testing.T) {
	dir := `C:\Users\Jane Doe\AppData\Local\Programs\todo-for-ai\bin`
	cases := []struct{ in, want string }{
		{"", dir},
		{`C:\a;C:\b`, `C:\a;C:\b;` + dir},
		{`C:\a;`, `C:\a;` + dir},
	}
	for _, c := range cases {
		got, added := addPathEntry(c.in, dir)
		if !added || got != c.want {
			t.Errorf("add(%q) = %q, %v; want %q", c.in, got, added, c.want)
		}
	}
	// Already there, in another case and with a trailing backslash.
	in := `C:\a;c:\users\jane doe\appdata\local\programs\todo-for-ai\bin\;C:\b`
	if _, added := addPathEntry(in, dir); added {
		t.Error("added a folder that was already on the PATH")
	}
	got, removed := removePathEntry(in, dir)
	if !removed || got != `C:\a;C:\b` {
		t.Errorf("remove = %q, %v", got, removed)
	}
	if _, removed := removePathEntry(`C:\a`, dir); removed {
		t.Error("removed something that wasn't there")
	}
}
