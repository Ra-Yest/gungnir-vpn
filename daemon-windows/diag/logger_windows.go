//go:build windows

package diag

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultMaxLogFileBytes int64 = 2 * 1024 * 1024
)

// MaskedLogWriter is a thread-safe io.WriteCloser that masks every log line
// before forwarding it to an optional LogRing, an optional mirror writer (e.g.
// os.Stderr), and a size-bounded rotating log file on disk.
type MaskedLogWriter struct {
	mu       sync.Mutex
	filePath string
	maxBytes int64
	file     *os.File
	size     int64
	ring     *LogRing
	mirror   io.Writer
	closed   bool
}

// NewMaskedLogWriter opens (or creates) filePath for append-only masked logging
// with size-based rotation. If filePath cannot be opened, it returns a writer
// that still writes to ring and mirror without failing daemon startup.
func NewMaskedLogWriter(filePath string, ring *LogRing, mirror io.Writer, maxBytes int64) *MaskedLogWriter {
	if maxBytes <= 0 {
		maxBytes = defaultMaxLogFileBytes
	}
	w := &MaskedLogWriter{
		filePath: strings.TrimSpace(filePath),
		maxBytes: maxBytes,
		ring:     ring,
		mirror:   mirror,
	}
	if w.filePath != "" {
		_ = w.openLocked()
	}
	return w
}

// Path returns the configured log file path.
func (w *MaskedLogWriter) Path() string {
	if w == nil {
		return ""
	}
	return w.filePath
}

// Write masks all secrets in p line-by-line and writes to the file, ring, and mirror.
func (w *MaskedLogWriter) Write(p []byte) (int, error) {
	if w == nil {
		return len(p), nil
	}
	raw := string(p)
	lines := strings.Split(strings.TrimRight(raw, "\r\n"), "\n")

	var formatted strings.Builder
	for _, ln := range lines {
		trimmed := strings.TrimRight(ln, "\r\n")
		if trimmed == "" {
			continue
		}
		masked := MaskSecrets(trimmed)
		if w.ring != nil {
			w.ring.Add(masked)
		}
		formatted.WriteString(masked)
		formatted.WriteByte('\n')
	}

	outBytes := []byte(formatted.String())
	if len(outBytes) == 0 {
		return len(p), nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.mirror != nil {
		_, _ = w.mirror.Write(outBytes)
	}
	if !w.closed && w.filePath != "" {
		if w.file == nil {
			_ = w.openLocked()
		}
		if w.file != nil {
			if w.size+int64(len(outBytes)) > w.maxBytes {
				w.rotateLocked()
			}
			if w.file != nil {
				n, err := w.file.Write(outBytes)
				w.size += int64(n)
				if err != nil {
					return len(p), fmt.Errorf("diag: write log file: %w", err)
				}
			}
		}
	}
	return len(p), nil
}

// Close closes the underlying log file if open.
func (w *MaskedLogWriter) Close() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.file != nil {
		err := w.file.Close()
		w.file = nil
		return err
	}
	return nil
}

func (w *MaskedLogWriter) openLocked() error {
	dir := filepath.Dir(w.filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(w.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var size int64
	if info, sErr := f.Stat(); sErr == nil {
		size = info.Size()
	}
	w.file = f
	w.size = size
	return nil
}

func (w *MaskedLogWriter) rotateLocked() {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	backup := w.filePath + ".1"
	_ = os.Remove(backup)
	_ = os.Rename(w.filePath, backup)
	w.size = 0
	_ = w.openLocked()
}
