//go:build !windows

package main

import (
	"context"
	"errors"
	"log/slog"
)

var errServiceWindowsOnly = errors.New("`todo server enable` and `disable` are for Windows; on macOS the To-do for AI app registers the server with launchd")

func enableService(string) error    { return errServiceWindowsOnly }
func disableService() (bool, error) { return false, errServiceWindowsOnly }
func serviceExe() (string, error)   { return "", errServiceWindowsOnly }
func taskName() string              { return "" }

// supervise is Windows-only (launchd restarts a crashed server on macOS).
func supervise(context.Context, *slog.Logger) (bool, error) { return false, nil }
