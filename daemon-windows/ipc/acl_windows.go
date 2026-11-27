//go:build windows

package ipc

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// DefaultPipeSDDL grants Full Control to LocalSystem (SY) and Built-in
	// Administrators (BA), and Read/Write access to INTERACTIVE (S-1-5-4 / IU)
	// and Built-in Users (BU) per TDD v3.5 ADR-005.
	DefaultPipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)(A;;GRGW;;;BU)"

	anonymousSID = "S-1-5-7"
)

var (
	kernel32DLL                  = syscall.NewLazyDLL("kernel32.dll")
	procGetNamedPipeClientProcID = kernel32DLL.NewProc("GetNamedPipeClientProcessId")
	procProcessIDToSessionID     = kernel32DLL.NewProc("ProcessIdToSessionId")
)

// PeerIdentity describes the verified Windows identity of a connected Named Pipe client.
type PeerIdentity struct {
	PID       uint32
	SessionID uint32
	OwnerSID  string
}

// PeerPolicy configures owner SID and Windows session checks applied after
// accepting a Named Pipe connection and before reading any RPC frames.
type PeerPolicy struct {
	// AllowedSIDs optionally restricts connections to specific owner SID strings.
	AllowedSIDs []string
	// AllowedSessions optionally restricts connections to specific Windows session IDs.
	AllowedSessions []uint32
	// RequireInteractiveSession rejects session 0 clients unless AllowSameOwnerSessionZero
	// is true and the client's owner SID matches the daemon process owner SID.
	RequireInteractiveSession bool
	// AllowSameOwnerSessionZero permits same-owner session 0 connections (e.g. CI/service tests).
	AllowSameOwnerSessionZero bool
}

// PeerVerifier validates the connected client on a server-side Named Pipe handle.
type PeerVerifier func(pipeHandle windows.Handle) (PeerIdentity, error)

// BuildPipeSecurityAttributes converts an SDDL string into Windows SecurityAttributes
// suitable for windows.CreateNamedPipe.
func BuildPipeSecurityAttributes(sddl string) (*windows.SecurityAttributes, error) {
	trimmed := strings.TrimSpace(sddl)
	if trimmed == "" {
		return nil, errors.New("ipc: empty pipe SDDL")
	}
	sd, err := windows.SecurityDescriptorFromString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("ipc: parse pipe SDDL %q: %w", trimmed, err)
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
		InheritHandle:      0,
	}, nil
}

// VerifyPeer resolves the connected Named Pipe client's PID, Windows session ID,
// and process token owner SID, then validates them against policy.
func VerifyPeer(pipeHandle windows.Handle, policy PeerPolicy) (PeerIdentity, error) {
	if pipeHandle == 0 || pipeHandle == windows.InvalidHandle {
		return PeerIdentity{}, errors.New("ipc: invalid pipe handle")
	}

	pid, err := getNamedPipeClientPID(pipeHandle)
	if err != nil {
		return PeerIdentity{}, fmt.Errorf("ipc: GetNamedPipeClientProcessId: %w", err)
	}
	if pid == 0 {
		return PeerIdentity{}, errors.New("ipc: client PID is zero")
	}

	sessionID, err := processIDToSessionID(pid)
	if err != nil {
		return PeerIdentity{}, fmt.Errorf("ipc: ProcessIdToSessionId(%d): %w", pid, err)
	}

	ownerSID, err := processOwnerSID(pid)
	if err != nil {
		return PeerIdentity{}, fmt.Errorf("ipc: query owner SID for pid %d: %w", pid, err)
	}

	id := PeerIdentity{
		PID:       pid,
		SessionID: sessionID,
		OwnerSID:  ownerSID,
	}
	if err := evaluatePeerPolicy(id, policy); err != nil {
		return PeerIdentity{}, err
	}
	return id, nil
}

func evaluatePeerPolicy(id PeerIdentity, policy PeerPolicy) error {
	if id.OwnerSID == "" || id.OwnerSID == anonymousSID {
		return fmt.Errorf("ipc: rejected anonymous or empty peer SID %q", id.OwnerSID)
	}
	if len(policy.AllowedSIDs) > 0 && !slices.Contains(policy.AllowedSIDs, id.OwnerSID) {
		return fmt.Errorf("ipc: peer SID %s not in allowlist", id.OwnerSID)
	}
	if len(policy.AllowedSessions) > 0 && !slices.Contains(policy.AllowedSessions, id.SessionID) {
		return fmt.Errorf("ipc: peer session %d not in allowlist", id.SessionID)
	}
	if policy.RequireInteractiveSession && id.SessionID == 0 {
		if !policy.AllowSameOwnerSessionZero {
			return fmt.Errorf("ipc: peer session 0 rejected for interactive-only policy")
		}
		selfSID, err := currentProcessOwnerSID()
		if err != nil || selfSID != id.OwnerSID {
			return fmt.Errorf("ipc: peer session 0 owner %s does not match daemon owner", id.OwnerSID)
		}
	}
	return nil
}

func getNamedPipeClientPID(pipeHandle windows.Handle) (uint32, error) {
	var pid uint32
	r1, _, e1 := procGetNamedPipeClientProcID.Call(
		uintptr(pipeHandle),
		uintptr(unsafe.Pointer(&pid)),
	)
	if r1 == 0 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return 0, e1
		}
		return 0, errors.New("GetNamedPipeClientProcessId failed")
	}
	return pid, nil
}

func processIDToSessionID(pid uint32) (uint32, error) {
	var sessionID uint32
	r1, _, e1 := procProcessIDToSessionID.Call(
		uintptr(pid),
		uintptr(unsafe.Pointer(&sessionID)),
	)
	if r1 == 0 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return 0, e1
		}
		return 0, errors.New("ProcessIdToSessionId failed")
	}
	return sessionID, nil
}

func processOwnerSID(pid uint32) (string, error) {
	procHandle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(procHandle) }()

	var token windows.Token
	if err := windows.OpenProcessToken(procHandle, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer func() { _ = token.Close() }()

	tokenUser, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	if tokenUser == nil || tokenUser.User.Sid == nil {
		return "", errors.New("empty token user SID")
	}
	return tokenUser.User.Sid.String(), nil
}

func currentProcessOwnerSID() (string, error) {
	return processOwnerSID(windows.GetCurrentProcessId())
}
