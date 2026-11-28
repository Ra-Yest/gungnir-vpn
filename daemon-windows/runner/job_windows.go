//go:build windows

package runner

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrJobClosed is returned when attempting to assign a process to a closed JobObject.
var ErrJobClosed = errors.New("runner: job object is closed")

// JobObject wraps a Windows Job Object configured with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so that closing the handle (or abnormal
// daemon termination) guarantees child processes (xray.exe, winws.exe) are terminated.
type JobObject struct {
	mu     sync.Mutex
	handle windows.Handle
	closed bool
}

// NewJobObject creates an anonymous Windows Job Object with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE enabled.
func NewJobObject() (*JobObject, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("runner: CreateJobObject: %w", err)
	}

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("runner: SetInformationJobObject(KILL_ON_JOB_CLOSE): %w", err)
	}

	return &JobObject{handle: h}, nil
}

// AssignPID opens the target process by PID and assigns it to this Job Object.
func (j *JobObject) AssignPID(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("runner: invalid pid %d", pid)
	}
	procHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(pid),
	)
	if err != nil {
		return fmt.Errorf("runner: OpenProcess(%d): %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(procHandle) }()

	return j.AssignProcessHandle(procHandle)
}

// AssignCommand assigns a started *exec.Cmd child process (e.g. xray.exe or winws.exe)
// to this Job Object so it is terminated when the Job Object handle closes.
func (j *JobObject) AssignCommand(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return errors.New("runner: command process is not started")
	}
	return j.AssignPID(cmd.Process.Pid)
}

// AssignProcessHandle assigns an open process handle (e.g. xray.exe or winws.exe)
// to this Job Object.
func (j *JobObject) AssignProcessHandle(procHandle windows.Handle) error {
	if procHandle == 0 {
		return errors.New("runner: invalid process handle")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.handle == 0 {
		return ErrJobClosed
	}
	if err := windows.AssignProcessToJobObject(j.handle, procHandle); err != nil {
		return fmt.Errorf("runner: AssignProcessToJobObject: %w", err)
	}
	return nil
}

// IsClosed reports whether the Job Object handle has been closed.
func (j *JobObject) IsClosed() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.closed
}

// Close closes the Job Object handle idempotently, terminating all assigned child processes.
func (j *JobObject) Close() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	if j.closed {
		j.mu.Unlock()
		return nil
	}
	j.closed = true
	h := j.handle
	j.handle = 0
	j.mu.Unlock()

	if h == 0 {
		return nil
	}
	return windows.CloseHandle(h)
}
