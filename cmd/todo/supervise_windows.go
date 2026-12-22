package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// supervisedEnv marks the server process that supervise starts.
const supervisedEnv = "TODO_FOR_AI_SUPERVISED"

// supervise runs `serve` again as a child process and restarts it when it
// exits with an error, because Task Scheduler only retries a task that
// fails to start, not one whose program crashes. It returns handled=false
// in the child itself, which then serves.
//
// The child is in a job object that ends it when this process ends, so
// ending the task (Restart, uninstall) never leaves an orphan server.
func supervise(ctx context.Context, log *slog.Logger) (bool, error) {
	if os.Getenv(supervisedEnv) != "" {
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return true, err
	}
	job, err := killOnCloseJob()
	if err != nil {
		log.Warn("no job object; the server may outlive its supervisor", "err", err)
	}

	const maxBackoff = 30 * time.Second
	backoff := time.Second
	for {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), supervisedEnv+"=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
		started := time.Now()
		if err := cmd.Start(); err != nil {
			return true, err
		}
		if job != 0 {
			if err := assignToJob(job, cmd.Process.Pid); err != nil {
				log.Warn("couldn't put the server in the job object", "err", err)
			}
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		select {
		case <-ctx.Done():
			cmd.Process.Kill()
			<-done
			return true, nil
		case err := <-done:
			if err == nil {
				// Shut down on request, port taken by another server, or
				// remote mode: nothing to restart.
				return true, nil
			}
			if time.Since(started) > time.Minute {
				backoff = time.Second
			}
			log.Warn("server stopped with an error; restarting", "err", err, "in", backoff)
		}
		select {
		case <-ctx.Done():
			return true, nil
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	// The handle stays open for the life of this process on purpose: when
	// the process ends, Windows closes it and ends the child.
	return job, nil
}

func assignToJob(job windows.Handle, pid int) error {
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	return windows.AssignProcessToJobObject(job, p)
}
