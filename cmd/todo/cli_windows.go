package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
)

// installCLIWindows copies this todo.exe (and todow.exe beside it) into
// windowsBinDir and adds that folder to the user PATH. It returns the
// stable todo.exe path.
func installCLIWindows(self string) (string, error) {
	dir := windowsBinDir()
	if dir == "" {
		return "", errors.New("%LOCALAPPDATA% isn't set")
	}
	dst := filepath.Join(dir, "todo.exe")
	removeOldCopies(dir)
	for _, name := range []string{"todo.exe", "todow.exe"} {
		src := filepath.Join(filepath.Dir(self), name)
		if name == "todo.exe" {
			src = self
		}
		if _, err := os.Stat(src); err != nil {
			if name == "todow.exe" {
				fmt.Println("note: todow.exe isn't next to this todo.exe; the scheduled task needs it")
				continue
			}
			return "", err
		}
		if samePathEntry(src, filepath.Join(dir, name)) {
			continue // running the installed copy itself
		}
		changed, err := replaceFile(src, filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if changed {
			fmt.Printf("✓  %s\n", filepath.Join(dir, name))
		}
	}
	if err := writePostgresLocation(dir); err != nil {
		return "", err
	}
	added, err := setUserPath(dir, true)
	if err != nil {
		return "", fmt.Errorf("add %s to your PATH: %w", dir, err)
	}
	if added {
		fmt.Printf("✓  added %s to your PATH (new terminals pick it up)\n", dir)
	}
	return dst, nil
}

// writePostgresLocation tells the copies in dir where the Postgres of the
// todo.exe that installs them is, since it isn't copied with them (it is in
// the app folder, which keeps its path across updates). Without one, the
// copies use whatever server is already running and can't start their own.
func writePostgresLocation(dir string) error {
	p := filepath.Join(dir, localpg.LocationFile)
	bins, err := localpg.Binaries()
	if err != nil || samePathEntry(filepath.Dir(bins), dir) {
		return nil // no Postgres here, or it is already beside the copies
	}
	if b, err := os.ReadFile(p); err == nil && string(b) == bins+"\r\n" {
		return nil
	}
	return os.WriteFile(p, []byte(bins+"\r\n"), 0o644)
}

// removeCLIWindows deletes the copies installCLIWindows made and takes the
// folder off the user PATH.
func removeCLIWindows() (bool, error) {
	old, oldErr := removeCLIDir(oldWindowsBinDir())
	removed, err := removeCLIDir(windowsBinDir())
	return old || removed, errors.Join(oldErr, err)
}

func removeCLIDir(dir string) (bool, error) {
	if dir == "" {
		return false, nil
	}
	removed, err := setUserPath(dir, false)
	if err != nil {
		return removed, err
	}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return removed, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		// A todo.exe still in use by an open agent chat can't be deleted.
		return true, fmt.Errorf("couldn't delete %s (close agent chats that use Fetchup, then delete it): %w", dir, err)
	}
	os.Remove(filepath.Dir(dir)) // Programs\fetchup, if now empty
	return true, nil
}

// setUserPath adds dir to, or removes it from, the PATH in HKCU\Environment,
// then tells running programs (Explorer) so new terminals see it.
func setUserPath(dir string, add bool) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		cur, typ = "", registry.EXPAND_SZ
	} else if err != nil {
		return false, err
	}
	var next string
	var changed bool
	if add {
		next, changed = addPathEntry(cur, dir)
	} else {
		next, changed = removePathEntry(cur, dir)
	}
	if !changed {
		return false, nil
	}
	if typ == registry.SZ {
		err = k.SetStringValue("Path", next)
	} else {
		err = k.SetExpandStringValue("Path", next)
	}
	if err != nil {
		return false, err
	}
	broadcastEnvironmentChange()
	return true, nil
}

func broadcastEnvironmentChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	env, _ := syscall.UTF16PtrFromString("Environment")
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	var result uintptr
	proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}
