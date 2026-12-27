//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func complain(string) {} // the console already shows the error

// A question cannot be put to somebody who may not look at the console.
const asks = false

func ask(string) bool           { return false }
func dismiss(string, int) error { return errors.ErrUnsupported }

// locked tells whether a browser is running with a profile. On a Mac it would
// say little, because a browser there outlives its windows.
func locked(profile string) bool {
	to, err := os.Readlink(filepath.Join(profile, "SingletonLock")) // computer-process
	if err != nil || runtime.GOOS == "darwin" {
		return false
	}
	pid, err := strconv.Atoi(to[strings.LastIndex(to, "-")+1:])
	return err == nil && syscall.Kill(pid, 0) == nil
}
