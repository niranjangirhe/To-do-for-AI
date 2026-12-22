//go:build !windows

package main

import "errors"

func installCLIWindows(string) (string, error) { return "", errors.New("Windows only") }
func removeCLIWindows() (bool, error)          { return false, nil }
