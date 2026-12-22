//go:build !windows

package localpg

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// tryLock takes the lock, which ends when f closes or this process dies.
func tryLock(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EINTR) {
		return false, nil
	}
	return err == nil, err
}

// isPostgres reports whether pid is a Postgres running in dataDir.
func isPostgres(pid int, dataDir string) bool {
	cmd := exec.Command("ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	out, err := cmd.Output()
	return err == nil && strings.Contains(string(out), "postgres") && strings.Contains(string(out), dataDir)
}

// isAlive is a cheap check for a pid already known to be ours.
func isAlive(pid int) bool { return unix.Kill(pid, 0) == nil }

func hideWindow(*exec.Cmd) {}
