package main

import (
	"os"
	"os/exec"
	"strconv"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
)

// launchdLabel is the Mac app's launchd agent that runs `todo serve`
// (docs/MAC-APP-PLAN.md D2). Keep in sync with the app's plist.
const launchdLabel = "ai.todo-for-ai.server"

type launchdService struct{ target string }

// appService is nil for a copy run with its own data folder
// (FETCHUP_HOME), as in testing: the launchd agent serves the default
// folder, so such a copy must never start or restart it.
func appService() localserver.Service {
	if config.HomeOverride() != "" {
		return nil
	}
	return launchdService{target: "gui/" + strconv.Itoa(os.Getuid()) + "/" + launchdLabel}
}

// Registered reports whether the app's launchd agent is loaded.
func (s launchdService) Registered() bool {
	return exec.Command("launchctl", "print", s.target).Run() == nil
}

// Kick starts the agent now if it isn't running.
func (s launchdService) Kick() error {
	return exec.Command("launchctl", "kickstart", s.target).Run()
}

// Restart ends the agent's server, if running, and starts it again.
func (s launchdService) Restart() error {
	return exec.Command("launchctl", "kickstart", "-k", s.target).Run()
}
