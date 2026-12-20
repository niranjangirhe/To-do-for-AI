//go:build !darwin

package main

import "github.com/niranjangirhe/To-do-for-AI/internal/localserver"

// appService is the desktop app's system service. Only the Mac app has one
// so far; the Windows app (V2) will add its own.
func appService() localserver.Service { return nil }
