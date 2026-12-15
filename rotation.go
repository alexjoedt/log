package log

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	config      *RotationConfig
	currentFile *os.File
	currentSize int64
	mu          sync.Mutex
	filename    string
	perm        os.FileMode // of the original file, reused for every file created
	lastRotated time.Time

	// Compression and cleanup run in the background, one rotation at a time.
	tidying sync.WaitGroup
	tidyMu  sync.Mutex
}

// newRotatingWriter wraps w in a rotating writer. Only regular files can be
// renamed and reopened by path, so anything else (pipes, devices, non-file
// writers) is returned unchanged. So are os.Stdout and os.Stderr, even when
// redirected to a regular file: rotating would close the process's own
// standard stream.
func newRotatingWriter(w io.Writer, config *RotationConfig) io.Writer {
	file, ok := w.(*os.File)
	if !ok || file == os.Stdout || file == os.Stderr {
		return w
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return w
	}

	return &rotatingWriter{
		config:      config,
		currentFile: file,
		currentSize: info.Size(),
		filename:    file.Name(),
		perm:        info.Mode().Perm(),
	}
}

// Write writes data and rotates if necessary.
func (rw *rotatingWriter) Write(p []byte) (n int, err error) {
	rw.mu.Lock()
	defer rw.mu.Unlock()

	// currentFile is nil after Close or a rotation that could not reopen the log.
	if rw.currentFile == nil {
		if err := rw.reopen(); err != nil {
			return 0, err
		}
	}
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

// rotate moves the log aside and opens a fresh one. It returns an error only
// when no log file could be opened; every other failure is reported on stderr
// and logging continues.
func (rw *rotatingWriter) rotate() error {
	if rw.currentFile != nil {
		if err := rw.currentFile.Close(); err != nil {
			rw.report(err)
		}
		rw.currentFile = nil
	}

	rotatedName := rw.backupName()
	renameErr := os.Rename(rw.filename, rotatedName)

	if err := rw.reopen(); err != nil {
		return err
	}
	// Reset even when the rename failed: logging continues in the old file and
	// rotation is retried after another MaxSize bytes instead of on every write.
	rw.currentSize = 0

	if renameErr != nil {
		// A missing log (removed externally) leaves nothing to rotate.
		if !errors.Is(renameErr, fs.ErrNotExist) {
			rw.report(renameErr)
		}
		return nil
	}

	// ponytail: one goroutine per rotation, queued on tidyMu; use a single
	// worker if rotations ever outpace compression.
	rw.tidying.Go(func() { rw.tidy(rotatedName) })
	return nil
}

// reopen opens the log by path, appending, without rotating it.
func (rw *rotatingWriter) reopen() error {
	f, err := os.OpenFile(rw.filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, rw.perm)
	if err != nil {
		return fmt.Errorf("reopening log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		err = errors.Join(err, f.Close())
		return fmt.Errorf("reopening log file: %w", err)
	}
	rw.currentFile = f
	rw.currentSize = info.Size()
	return nil
}

// tidy compresses a fresh backup and removes surplus ones. It runs outside the
// write lock so that compressing a large backup does not stall logging.
func (rw *rotatingWriter) tidy(rotatedName string) {
	rw.tidyMu.Lock()
	defer rw.tidyMu.Unlock()

	if rw.config.Compress {
		if err := rw.compressFile(rotatedName); err != nil {
			rw.report(err)
		}
	}
	rw.cleanupOldFiles()
}

// Close waits for pending compression and cleanup, then closes the log file.
func (rw *rotatingWriter) Close() error {
	rw.mu.Lock()
	defer rw.mu.Unlock()

	// Holding mu keeps a concurrent Write from starting a rotation, and so a
	// new tidy, while waiting. tidy never takes mu.
	rw.tidying.Wait()
	if rw.currentFile == nil {
		return nil
	}
	err := rw.currentFile.Close()
	rw.currentFile = nil
	return err
}

// report prints a rotation failure to stderr. Returning it from Write instead
// would drop the log line that triggered the rotation.
func (rw *rotatingWriter) report(err error) {
	fmt.Fprintf(os.Stderr, "log: rotating %s: %v\n", rw.filename, err)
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

// compressFile gzips a rotated file and removes the original. The original
// goes only after the compressed copy is completely written and closed; on
// any failure it stays and the partial copy is removed.
func (rw *rotatingWriter) compressFile(filename string) error {
	src, err := os.Open(filename)
	if err != nil {
		return err
	}

	dst, err := os.OpenFile(filename+".gz", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, rw.perm)
	if err != nil {
		return errors.Join(err, src.Close())
	}

	gzw := gzip.NewWriter(dst)
	_, err = io.Copy(gzw, src)
	if err = errors.Join(err, gzw.Close(), dst.Close(), src.Close()); err != nil {
		return errors.Join(err, os.Remove(dst.Name()))
	}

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
		rw.report(err)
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
			if err := os.Remove(b.path); err != nil {
				rw.report(err)
			}
		}
	}
}
