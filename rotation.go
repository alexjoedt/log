package log

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// backupTimeFormat is the timestamp appended to a rotated file's name.
// Parsing takes the layout without the fraction: time.Parse then accepts names
// with or without one, and earlier versions wrote names without.
const (
	backupTimeFormat = backupTimeLayout + ".000000000"
	backupTimeLayout = "2006-01-02T15-04-05"
)

// rotatingWriter implements log rotation based on size, age, and backup count.
type rotatingWriter struct {
	writer      io.Writer
	config      *RotationConfig
	currentFile *os.File
	currentSize int64
	mu          sync.Mutex
	filename    string
	lastRotated time.Time
}

// newRotatingWriter creates a new rotating writer.
func newRotatingWriter(w io.Writer, config *RotationConfig) io.Writer {
	// If the writer is not a file, we can't rotate
	file, ok := w.(*os.File)
	if !ok {
		return w
	}

	return &rotatingWriter{
		writer:      w,
		config:      config,
		currentFile: file,
		filename:    file.Name(),
	}
}

// Write writes data and rotates if necessary.
func (rw *rotatingWriter) Write(p []byte) (n int, err error) {
	rw.mu.Lock()
	defer rw.mu.Unlock()

	// Check if rotation is needed
	if rw.shouldRotate(len(p)) {
		if err := rw.rotate(); err != nil {
			return 0, err
		}
	}

	n, err = rw.currentFile.Write(p)
	if err == nil {
		rw.currentSize += int64(n)
	}
	return n, err
}

// shouldRotate checks if rotation is needed.
func (rw *rotatingWriter) shouldRotate(writeSize int) bool {
	if rw.config.MaxSize <= 0 {
		return false
	}

	maxBytes := int64(rw.config.MaxSize) * 1024 * 1024
	return rw.currentSize+int64(writeSize) > maxBytes
}

// rotate performs the log rotation.
func (rw *rotatingWriter) rotate() error {
	// Close current file
	if rw.currentFile != nil {
		rw.currentFile.Close()
	}

	// Rename current file
	rotatedName := rw.backupName()

	if err := os.Rename(rw.filename, rotatedName); err != nil && !os.IsNotExist(err) {
		return err
	}

	// Compress if configured
	if rw.config.Compress {
		if err := rw.compressFile(rotatedName); err != nil {
			// Log error but don't fail
			_ = err
		}
	}

	// Clean up old files
	rw.cleanupOldFiles()

	// Open new file
	f, err := os.OpenFile(rw.filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}

	rw.currentFile = f
	rw.currentSize = 0
	return nil
}

// backupName returns a name no earlier rotation of this writer has used.
func (rw *rotatingWriter) backupName() string {
	now := time.Now()
	if !now.After(rw.lastRotated) {
		now = rw.lastRotated.Add(time.Nanosecond)
	}
	rw.lastRotated = now
	return rw.filename + "." + now.Format(backupTimeFormat)
}

// compressFile compresses a log file.
func (rw *rotatingWriter) compressFile(filename string) error {
	src, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(filename + ".gz")
	if err != nil {
		return err
	}
	defer dst.Close()

	gzw := gzip.NewWriter(dst)
	defer gzw.Close()

	if _, err := io.Copy(gzw, src); err != nil {
		return err
	}

	// Remove original file
	return os.Remove(filename)
}

// backup is a file this writer rotated.
type backup struct {
	path string
	time time.Time
}

// backups returns the rotated files, newest first. A file counts only if its
// name is the log name followed by a rotation timestamp.
func (rw *rotatingWriter) backups() []backup {
	dir := filepath.Dir(rw.filename)
	prefix := filepath.Base(rw.filename) + "."

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var found []backup
	// ReadDir sorts by name and the timestamp sorts chronologically, so walking
	// backwards yields newest first.
	for i := len(entries) - 1; i >= 0; i-- {
		stamp, ok := strings.CutPrefix(entries[i].Name(), prefix)
		if !ok {
			continue
		}
		t, err := time.ParseInLocation(backupTimeLayout, strings.TrimSuffix(stamp, ".gz"), time.Local)
		if err != nil {
			continue
		}
		found = append(found, backup{path: filepath.Join(dir, entries[i].Name()), time: t})
	}
	return found
}

// cleanupOldFiles removes rotated files exceeding MaxBackups or MaxAge.
func (rw *rotatingWriter) cleanupOldFiles() {
	cutoff := time.Now().AddDate(0, 0, -rw.config.MaxAge)

	for i, b := range rw.backups() {
		tooMany := rw.config.MaxBackups > 0 && i >= rw.config.MaxBackups
		tooOld := rw.config.MaxAge > 0 && b.time.Before(cutoff)
		if tooMany || tooOld {
			os.Remove(b.path)
		}
	}
}
