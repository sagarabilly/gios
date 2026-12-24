package report

import (
	"os/exec"
	"syscall"
)

// background keeps the model from slowing the interface: no console window,
// below-normal priority.
func background(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00004000}
}
