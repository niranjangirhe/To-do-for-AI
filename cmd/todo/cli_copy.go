package main

// Windows puts the `todo` command on the PATH as a copy, not a link
// (symlinks need admin or Developer Mode): docs/WINDOWS-APP-PLAN.md B1, B2.
// These helpers have no Windows-only calls, so their tests run everywhere.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// windowsBinDir is where the Windows app puts todo.exe and todow.exe: a
// stable path for agent configs and the PATH, outside the app's versioned
// install folder.
func windowsBinDir() string { return windowsProgramsDir("fetchup") }

// oldWindowsBinDir is where versions before 0.6 put them. "todo cli install"
// moves the agents and the PATH over and then deletes it.
func oldWindowsBinDir() string { return windowsProgramsDir("todo-for-ai") }

func windowsProgramsDir(name string) string {
	if l := os.Getenv("LOCALAPPDATA"); l != "" {
		return filepath.Join(l, "Programs", name, "bin")
	}
	return ""
}

// replaceFile makes dst a copy of src. A running program can't be
// overwritten on Windows but can be renamed, so an existing dst is renamed
// to dst.old-<time> first; running copies keep working from there until
// they exit, and removeOldCopies deletes them later.
func replaceFile(src, dst string) (bool, error) {
	if same, err := sameContent(src, dst); err == nil && same {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	tmp := dst + ".new"
	if err := copyFile(src, tmp); err != nil {
		os.Remove(tmp)
		return false, err
	}
	if _, err := os.Stat(dst); err == nil {
		old := fmt.Sprintf("%s.old-%d", dst, time.Now().UnixNano())
		if err := os.Rename(dst, old); err != nil {
			os.Remove(tmp)
			return false, fmt.Errorf("move the old %s aside: %w", filepath.Base(dst), err)
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		return false, err
	}
	return true, nil
}

// removeOldCopies deletes the dst.old-* files replaceFile left. Copies that
// are still running can't be deleted and stay for next time.
func removeOldCopies(dir string) {
	matches, _ := filepath.Glob(filepath.Join(dir, "*.old-*"))
	for _, m := range matches {
		os.Remove(m)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sameContent(a, b string) (bool, error) {
	ha, err := fileHash(a)
	if err != nil {
		return false, err
	}
	hb, err := fileHash(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(ha, hb), nil
}

func fileHash(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// addPathEntry returns the PATH value with dir appended, unless it is
// already there (compared without case or a trailing backslash, as Windows
// does).
func addPathEntry(path, dir string) (string, bool) {
	if hasPathEntry(path, dir) {
		return path, false
	}
	path = strings.TrimRight(path, ";")
	if path == "" {
		return dir, true
	}
	return path + ";" + dir, true
}

// removePathEntry returns the PATH value without dir.
func removePathEntry(path, dir string) (string, bool) {
	parts := strings.Split(path, ";")
	out := parts[:0]
	removed := false
	for _, p := range parts {
		if samePathEntry(p, dir) {
			removed = true
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, ";"), removed
}

func hasPathEntry(path, dir string) bool {
	for _, p := range strings.Split(path, ";") {
		if samePathEntry(p, dir) {
			return true
		}
	}
	return false
}

func samePathEntry(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), `\/`)) }
	return norm(a) != "" && norm(a) == norm(b)
}
