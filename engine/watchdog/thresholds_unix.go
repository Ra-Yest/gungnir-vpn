//go:build !windows

package watchdog

import (
	"errors"
	"os"
	"syscall"
)

func openThresholdsRegularFile(path string) (*os.File, int64, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if info.IsDir() || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		_ = f.Close()
		return nil, 0, errors.New("watchdog: thresholds path must be a regular file")
	}
	return f, info.Size(), nil
}
