//go:build windows

package store

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const cryptProtectUIForbidden = 0x1

var (
	dpapiEntropy       = []byte("gungnir-vpn-dpapi-v1")
	crypt32DLL         = syscall.NewLazyDLL("crypt32.dll")
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtect   = crypt32DLL.NewProc("CryptProtectData")
	procCryptUnprotect = crypt32DLL.NewProc("CryptUnprotectData")
	procLocalFree      = kernel32DLL.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func makeDataBlob(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

// DPAPIProtector encrypts and decrypts secrets using Windows DPAPI
// (CryptProtectData / CryptUnprotectData) scoped to the active Windows user/service.
type DPAPIProtector struct{}

func newPlatformProtector() SecretProtector {
	return &DPAPIProtector{}
}

// Protect encrypts plaintext with Windows DPAPI.
func (p *DPAPIProtector) Protect(plaintext []byte) ([]byte, error) {
	return cryptDPAPI(procCryptProtect, "CryptProtectData", plaintext)
}

// Unprotect decrypts DPAPI ciphertext back into plaintext bytes.
func (p *DPAPIProtector) Unprotect(ciphertext []byte) ([]byte, error) {
	return cryptDPAPI(procCryptUnprotect, "CryptUnprotectData", ciphertext)
}

func cryptDPAPI(proc *syscall.LazyProc, op string, input []byte) ([]byte, error) {
	if len(input) == 0 {
		return nil, ErrEmptySecret
	}

	inBuf := append([]byte(nil), input...)
	entropyBuf := append([]byte(nil), dpapiEntropy...)
	inBlob := makeDataBlob(inBuf)
	entropyBlob := makeDataBlob(entropyBuf)
	var outBlob dataBlob

	r1, _, err := proc.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		uintptr(unsafe.Pointer(&entropyBlob)),
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(inBuf)
	runtime.KeepAlive(entropyBuf)
	if r1 == 0 {
		return nil, fmt.Errorf("dpapi %s: %w", op, err)
	}
	defer func() {
		if outBlob.pbData != nil {
			_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))
		}
	}()

	out := unsafe.Slice(outBlob.pbData, int(outBlob.cbData))
	result := make([]byte, len(out))
	copy(result, out)
	return result, nil
}
