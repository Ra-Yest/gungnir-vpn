//go:build windows

package watchdog

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// openThresholdsRegularFile opens path without following symlinks or reparse points
// and validates the opened handle directly to avoid TOCTOU races.
func openThresholdsRegularFile(path string) (*os.File, int64, error) {
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, 0, &os.PathError{Op: "open", Path: path, Err: err}
	}

	h, err := windows.CreateFile(
		p16,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return nil, 0, &os.PathError{Op: "open", Path: path, Err: err}
	}

	ft, err := windows.GetFileType(h)
	if err != nil || ft != windows.FILE_TYPE_DISK {
		_ = windows.CloseHandle(h)
		if err != nil {
			return nil, 0, err
		}
		return nil, 0, errors.New("watchdog: thresholds path must be a regular file")
	}

	var byHandle windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &byHandle); err != nil {
		_ = windows.CloseHandle(h)
		return nil, 0, err
	}
	if byHandle.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(h)
		return nil, 0, errors.New("watchdog: thresholds path must not be a symlink or reparse point")
	}
	if byHandle.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		_ = windows.CloseHandle(h)
		return nil, 0, errors.New("watchdog: thresholds path must be a regular file")
	}

	uSize := (uint64(byHandle.FileSizeHigh) << 32) | uint64(byHandle.FileSizeLow)
	if uSize > uint64(MaxThresholdsFileBytes) {
		_ = windows.CloseHandle(h)
		return nil, 0, fmt.Errorf("watchdog: thresholds file exceeds %d bytes", MaxThresholdsFileBytes)
	}
	size := int64(uSize)
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, 0, errors.New("watchdog: failed to wrap thresholds file handle")
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, 0, errors.New("watchdog: thresholds path must be a regular file")
	}
	return f, size, nil
}
