//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach puts the child in its own session so it outlives the parent.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// startDetached starts cmd; Setsid already keeps it alive after the parent.
func startDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	return cmd, cmd.Start()
}
