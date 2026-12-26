//go:build !darwin && !windows

package main

import "github.com/niranjangirhe/fetchup/internal/localserver"

// appService is the desktop app's system service. Only the Mac and Windows
// apps have one.
func appService() localserver.Service { return nil }
