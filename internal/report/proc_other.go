//go:build !windows

package report

import "os/exec"

func background(*exec.Cmd) {}
