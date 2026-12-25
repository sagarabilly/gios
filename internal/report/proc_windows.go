package report

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// background keeps the model from slowing the interface: no console window,
// below-normal priority.
func background(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
}

// leash is a Windows job that ends with its last handle and takes its members
// along. The only handle is held by GIOS.
var leash = sync.OnceValue(func() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	limit := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limit.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limit)), uint32(unsafe.Sizeof(limit))); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	return job
})

// tie makes sure that a model never outlives GIOS, not even when GIOS is ended
// in the Task Manager. Left behind, it would hold gigabytes of memory.
func tie(p *os.Process) {
	job := leash()
	if job == 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.AssignProcessToJobObject(job, h)
}

// available is the memory that programs could still use.
func available() uint64 {
	var m struct {
		size, load                                                  uint32
		total, free, totalPage, freePage, totalVirtual, freeVirtual uint64
		extended                                                    uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0
	}
	return m.free
}
