package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hold locks a profile the way a browser does.
func hold(t *testing.T, profile string) (release func()) {
	name, err := syscall.UTF16PtrFromString(filepath.Join(profile, "lockfile"))
	if err != nil {
		t.Fatal(err)
	}
	const deleteOnClose = 0x04000000
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|deleteOnClose, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = syscall.CloseHandle(h) }
}

// TestDismiss: a GIOS that is running makes room for this one, whether it can
// be asked or is from before that was possible.
func TestDismiss(t *testing.T) {
	const standIn = "GIOS_TEST_STANDS_IN"
	if kind := os.Getenv(standIn); kind != "" { // this is the other one
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println("port", ln.Addr().(*net.TCPAddr).Port)
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet:
				_, _ = io.WriteString(w, `{"app":"gios","version":"0.9.0"}`)
			case kind == "polite" && r.URL.Path == "/api/quit" && r.Header.Get("X-GIOS") == "1":
				w.WriteHeader(http.StatusNoContent)
				time.AfterFunc(100*time.Millisecond, func() { os.Exit(7) })
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		return
	}
	for kind, code := range map[string]int{"polite": 7, "old": 1} {
		c := exec.Command(os.Args[0], "-test.run=^TestDismiss$", "-test.v")
		c.Env = append(os.Environ(), standIn+"="+kind)
		out, err := c.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		defer c.Process.Kill()
		port := 0
		for lines := bufio.NewScanner(out); port == 0 && lines.Scan(); {
			if n, ok := strings.CutPrefix(lines.Text(), "port "); ok {
				port, _ = strconv.Atoi(n)
			}
		}
		if port == 0 {
			t.Fatalf("%s: the stand-in did not start", kind)
		}
		if got := owner(port); got != c.Process.Pid {
			t.Fatalf("%s: port %d belongs to %d, not to %d", kind, port, c.Process.Pid, got)
		}
		_, url, there, err := listen(port)
		if err != nil || there == nil || there.Version != "0.9.0" || there.port != port {
			t.Fatalf("%s: found %v, %v", kind, there, err)
		}
		if err := dismiss(url, there.port); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		_ = c.Wait()
		if c.ProcessState.ExitCode() != code {
			t.Errorf("%s: it ended with %d, want %d", kind, c.ProcessState.ExitCode(), code)
		}
		ln, _, there, err := listen(port)
		if err != nil || there != nil || ln.Addr().(*net.TCPAddr).Port != port {
			t.Fatalf("%s: its port is not free: %v, %v", kind, there, err)
		}
		ln.Close()
	}
	if err := dismiss("http://127.0.0.1:1/", 1); err == nil {
		t.Error("nobody was there, and nobody said so")
	}
}
