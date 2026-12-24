//go:build !windows

package report

import (
	"os"
	"os/exec"
)

func background(*exec.Cmd) {}

func tie(*os.Process) {}
