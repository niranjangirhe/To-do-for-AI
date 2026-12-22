//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

const (
	createNewProcessGroup  = 0x00000200
	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000
)

// detach starts the child without a console, in its own process group.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess, HideWindow: true}
}

// startDetached starts cmd (set up by detach) outside the caller's job
// object when it can. Agents may run their MCP servers in a job that ends
// every process in it when the agent closes, which would take a server
// started by `todo mcp` down with that one chat (WINDOWS-APP-PLAN B4).
// A job that doesn't allow breakaway makes CreateProcess fail with access
// denied; then the server starts inside the job, as before.
// It returns the command that started.
func startDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	attr := *cmd.SysProcAttr
	cmd.SysProcAttr.CreationFlags |= createBreakawayFromJob
	if err := cmd.Start(); err == nil {
		return cmd, nil
	}
	retry := exec.Command(cmd.Path, cmd.Args[1:]...)
	retry.Env, retry.Dir = cmd.Env, cmd.Dir
	retry.Stdin, retry.Stdout, retry.Stderr = cmd.Stdin, cmd.Stdout, cmd.Stderr
	retry.SysProcAttr = &attr
	if err := retry.Start(); err != nil {
		return nil, err
	}
	return retry, nil
}
