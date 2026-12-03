//go:build windows

package vice

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

// On Windows the emulator joins a job object with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE. The IDE holds the only handle to the
// job and never closes it, so when the IDE process ends for any reason the
// system closes the handle and kills VICE.

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
)

// Layouts of JOBOBJECT_BASIC_LIMIT_INFORMATION and
// JOBOBJECT_EXTENDED_LIMIT_INFORMATION (winnt.h).
type jobBasicLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobExtendedLimits struct {
	Basic                 jobBasicLimits
	IoInfo                [6]uint64
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW        = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob      = kernel32.NewProc("AssignProcessToJobObject")

	jobOnce   sync.Once
	jobHandle syscall.Handle
	jobErr    error
)

func prepare(*exec.Cmd) {}

func job() (syscall.Handle, error) {
	jobOnce.Do(func() {
		h, _, err := procCreateJobObjectW.Call(0, 0)
		if h == 0 {
			jobErr = fmt.Errorf("CreateJobObject: %w", err)
			return
		}
		info := jobExtendedLimits{}
		info.Basic.LimitFlags = jobObjectLimitKillOnJobClose
		r, _, err := procSetInformationJobObject.Call(h, jobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
		if r == 0 {
			_ = syscall.CloseHandle(syscall.Handle(h))
			jobErr = fmt.Errorf("SetInformationJobObject: %w", err)
			return
		}
		jobHandle = syscall.Handle(h)
	})
	return jobHandle, jobErr
}

// bind puts the started process into the job. VICE is already running for a
// moment before this; it has no children of its own that would escape.
func bind(cmd *exec.Cmd) error {
	j, err := job()
	if err != nil {
		return err
	}
	p, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		return fmt.Errorf("OpenProcess: %w", err)
	}
	defer syscall.CloseHandle(p)
	if r, _, err := procAssignProcessToJob.Call(uintptr(j), uintptr(p)); r == 0 {
		return fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	return nil
}
