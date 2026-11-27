//go:build windows

package service

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// DefaultServiceSDDL restricts service configuration/stop/delete to LocalSystem (SY)
	// and Built-in Administrators (BA), while allowing INTERACTIVE (IU / S-1-5-4) and
	// Built-in Users (BU) read-only status/config queries.
	DefaultServiceSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;BU)"
)

var (
	advapi32DLL                 = syscall.NewLazyDLL("advapi32.dll")
	procSetServiceObjectSec     = advapi32DLL.NewProc("SetServiceObjectSecurity")
)

// ParseServiceSDDL parses and validates a Windows service DACL SDDL string.
func ParseServiceSDDL(sddl string) (*windows.SECURITY_DESCRIPTOR, error) {
	trimmed := strings.TrimSpace(sddl)
	if trimmed == "" {
		return nil, errors.New("service: empty service SDDL")
	}
	sd, err := windows.SecurityDescriptorFromString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("service: parse service SDDL %q: %w", trimmed, err)
	}
	return sd, nil
}

// ApplyServiceDACL applies an SDDL DACL to an open Windows SCM service handle.
func ApplyServiceDACL(serviceHandle windows.Handle, sddl string) error {
	if serviceHandle == 0 || serviceHandle == windows.InvalidHandle {
		return errors.New("service: invalid service handle")
	}
	sd, err := ParseServiceSDDL(sddl)
	if err != nil {
		return err
	}
	r1, _, e1 := procSetServiceObjectSec.Call(
		uintptr(serviceHandle),
		uintptr(windows.DACL_SECURITY_INFORMATION),
		uintptr(unsafe.Pointer(sd)),
	)
	if r1 == 0 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return fmt.Errorf("service: SetServiceObjectSecurity: %w", e1)
		}
		return errors.New("service: SetServiceObjectSecurity failed")
	}
	return nil
}
