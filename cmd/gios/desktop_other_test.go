//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// hold locks a profile the way a browser does.
func hold(t *testing.T, profile string) (release func()) {
	if runtime.GOOS == "darwin" {
		t.Skip("a browser there outlives its windows")
	}
	name := filepath.Join(profile, "SingletonLock")
	if err := os.Symlink(fmt.Sprintf("this-computer-%d", os.Getpid()), name); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.Remove(name) }
}
