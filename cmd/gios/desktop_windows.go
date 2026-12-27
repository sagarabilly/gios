package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// box shows a message: a program started by double-click has no console in
// which it could be read.
func box(title, msg string, style uintptr) (button uintptr) {
	text, err := syscall.UTF16PtrFromString(msg)
	if err != nil {
		return 0
	}
	head, _ := syscall.UTF16PtrFromString(title)
	button, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(head)), style)
	return button
}

func complain(msg string) {
	const iconError = 0x10
	box("GIOS could not start", msg, iconError)
}

const asks = true

func ask(msg string) bool {
	const yesNo, iconQuestion, toFront, yes = 0x4, 0x20, 0x10000, 6
	return box("GIOS", msg, yesNo|iconQuestion|toFront) == yes
}

// locked tells whether a browser is running with a profile.
func locked(profile string) bool {
	_, err := os.Stat(filepath.Join(profile, "lockfile"))
	return err == nil
}

// dismiss ends the GIOS that listens on a port. Those from before the end of
// 2026 cannot be asked to, and their record survives a sudden end.
func dismiss(url string, port int) error {
	pid := owner(port)
	if pid == 0 {
		return errors.New("its process was not found")
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	gone := make(chan struct{})
	go func() { _, _ = p.Wait(); close(gone) }()
	if quit(url) == nil {
		select {
		case <-gone:
			return nil
		case <-time.After(20 * time.Second):
		}
	}
	if err := p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-gone:
		return nil
	case <-time.After(10 * time.Second):
		return errors.New("it does not end")
	}
}

// owner finds the process that listens on a port of this computer.
func owner(port int) (pid int) {
	table := syscall.NewLazyDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	const listeners, tooSmall = 3, 122
	for size := uint32(32 << 10); ; {
		b := make([]uint32, size/4+1)
		r, _, _ := table.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, syscall.AF_INET, listeners, 0)
		if r == tooSmall && size < 16<<20 {
			continue // and size now says what it takes
		}
		if r != 0 {
			return 0
		}
		// How many there are, then six numbers for each: state, address and port,
		// address and port of the other end, process.
		for i := 1; i+5 < len(b) && i <= 6*int(b[0]); i += 6 {
			if p := b[i+2]; b[i+1] == 0x0100007F && int(p>>8&0xFF|p&0xFF<<8) == port {
				return int(b[i+5])
			}
		}
		return 0
	}
}
