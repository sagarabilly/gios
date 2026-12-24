package report

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestModelNeverOutlivesGIOS kills a stand-in for GIOS without warning, as the
// Task Manager does, and expects its helper to be gone too.
func TestModelNeverOutlivesGIOS(t *testing.T) {
	switch os.Getenv("GIOS_TEST_ROLE") {
	case "model":
		time.Sleep(time.Minute)
		return
	case "gios":
		c := exec.Command(os.Args[0], "-test.run=^TestModelNeverOutlivesGIOS$")
		c.Env = append(os.Environ(), "GIOS_TEST_ROLE=model")
		background(c)
		if err := c.Start(); err != nil {
			fmt.Println("error", err)
			return
		}
		tie(c.Process)
		fmt.Println("pid", c.Process.Pid)
		time.Sleep(time.Minute)
		return
	}
	c := exec.Command(os.Args[0], "-test.run=^TestModelNeverOutlivesGIOS$")
	c.Env = append(os.Environ(), "GIOS_TEST_ROLE=gios")
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	word, num, _ := strings.Cut(strings.TrimSpace(line), " ")
	pid, err := strconv.Atoi(num)
	if word != "pid" || err != nil {
		t.Fatalf("the stand-in said %q", line)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		t.Fatalf("the helper is not running: %v", err)
	}
	defer windows.CloseHandle(h)
	if s, _ := windows.WaitForSingleObject(h, 300); s != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("the helper ended too early")
	}
	_ = c.Process.Kill()
	_ = c.Wait()
	if s, _ := windows.WaitForSingleObject(h, 5000); s != windows.WAIT_OBJECT_0 {
		_ = windows.TerminateProcess(h, 1)
		t.Error("the helper was left behind")
	}
}
