package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

// The test binary plays three parts, chosen by environment variables:
// the test, a "helper" agent that runs in a kill-on-close job object and
// starts a child with startDetached, and a "sleeper" child.
const (
	envHelper  = "TODO_TEST_JOB_HELPER"  // value: "breakaway" or "locked"
	envSleeper = "TODO_TEST_JOB_SLEEPER" // value: file to write the pid to
	envPidFile = "TODO_TEST_JOB_PIDFILE" // helper: passes it on as envSleeper
)

func TestMain(m *testing.M) {
	if f := os.Getenv(envSleeper); f != "" {
		os.WriteFile(f, []byte(strconv.Itoa(os.Getpid())), 0o600)
		time.Sleep(20 * time.Second)
		os.Exit(0)
	}
	if mode := os.Getenv(envHelper); mode != "" {
		os.Exit(runJobHelper(mode))
	}
	pgtest.Main(m)
}

// runJobHelper puts this process in a job that ends its processes when
// the job closes (as an agent might), starts the sleeper and exits.
func runJobHelper(mode string) int {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 2
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if mode == "breakaway" {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return 3
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return 4
	}
	exe, _ := os.Executable()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), envHelper+"=", envSleeper+"="+os.Getenv(envPidFile))
	detach(cmd)
	started, err := startDetached(cmd)
	if err != nil {
		return 5
	}
	started.Process.Release()
	// Wait until the child runs, so the test can find it.
	for i := 0; i < 200; i++ {
		if b, err := os.ReadFile(os.Getenv(envPidFile)); err == nil && len(b) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0 // exiting closes the job handle
}

func runHelper(t *testing.T, mode string) (pid int) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	exe, _ := os.Executable()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), envHelper+"="+mode, envPidFile+"="+pidFile)
	if err := cmd.Run(); err != nil {
		t.Fatalf("helper: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil && len(b) > 0 {
			pid, _ = strconv.Atoi(string(b))
			return pid
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the child never started")
	return 0
}

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

func killPid(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		p.Kill()
	}
}

func TestStartDetachedLeavesTheAgentsJob(t *testing.T) {
	pid := runHelper(t, "breakaway")
	defer killPid(pid)
	time.Sleep(500 * time.Millisecond) // the helper has exited and its job closed
	if !alive(pid) {
		t.Fatal("the server-like child ended with the agent's job")
	}
}

func TestStartDetachedInALockedJob(t *testing.T) {
	// A job that doesn't allow breakaway: the child still starts (inside the
	// job), and ends with it. The app's scheduled task avoids this case.
	pid := runHelper(t, "locked")
	defer killPid(pid)
	time.Sleep(500 * time.Millisecond)
	if alive(pid) {
		t.Fatal("expected the child to end with a job that forbids breakaway")
	}
}
