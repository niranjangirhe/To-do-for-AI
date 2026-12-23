//go:build !windows

// Windows has a TestMain of its own (detach_windows_test.go).

package main

import (
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }
