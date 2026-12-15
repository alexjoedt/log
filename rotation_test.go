package log

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// chunk is one 100KB write; MaxSize is in MB, so 11 chunks cross a 1MB limit.
var chunk = bytes.Repeat([]byte("x"), 100*1024)

func rotatingFile(t *testing.T, name string, perm os.FileMode) (string, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, perm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return path, f
}

func writeChunks(t *testing.T, w io.Writer, n int) {
	t.Helper()
	for range n {
		if _, err := w.Write(chunk); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
}

// closeWriter waits for background compression and cleanup to finish.
func closeWriter(t *testing.T, w io.Writer) {
	t.Helper()
	if err := w.(io.Closer).Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestRotationKeepsUnrelatedFiles(t *testing.T) {
	path, f := rotatingFile(t, "server", 0o644)
	unrelated := []string{"server.go", "server.yaml", "server.2026-notes"}
	for _, name := range unrelated {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, MaxBackups: 1})
	writeChunks(t, w, 25)
	closeWriter(t, w)

	for _, name := range unrelated {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Errorf("rotation removed unrelated file %s: %v", name, err)
		}
	}
}

func dirSize(t *testing.T, dir string) (files int, bytes int64) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		bytes += info.Size()
	}
	return len(entries), bytes
}

func TestRotationKeepsEveryBackupWithinOneSecond(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1})
	writeChunks(t, w, 45)
	closeWriter(t, w)

	files, size := dirSize(t, filepath.Dir(path))
	if want := int64(45 * len(chunk)); size != want {
		t.Errorf("wrote %d bytes, %d on disk in %d files", want, size, files)
	}
}

func TestRotationRemovesBackupsOlderThanMaxAge(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)
	old := []string{
		path + ".2020-01-01T00-00-00",              // name written by earlier versions
		path + ".2020-01-01T00-00-00.000000001.gz", // current name, compressed
	}
	for _, name := range old {
		if err := os.WriteFile(name, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, MaxAge: 7})
	writeChunks(t, w, 12)
	closeWriter(t, w)

	for _, name := range old {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed, stat err = %v", filepath.Base(name), err)
		}
	}
	if files, _ := dirSize(t, filepath.Dir(path)); files != 2 {
		t.Errorf("expected the log and one fresh backup, got %d files", files)
	}
}

// captureStderr redirects os.Stderr for the test and returns what was written.
func captureStderr(t *testing.T) func() string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = f
	t.Cleanup(func() {
		os.Stderr = orig
		_ = f.Close()
	})
	return func() string {
		out, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}

func TestRotationLeavesNonRegularFilesAlone(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	if got := newRotatingWriter(w, &RotationConfig{MaxSize: 1}); got != w {
		t.Errorf("expected a pipe to be returned unwrapped, got %T", got)
	}
}

func TestRotationKeepsLoggingWhenRenameFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	path, f := rotatingFile(t, "app.log", 0o644)
	dir := filepath.Dir(path)
	stderr := captureStderr(t)

	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Error(err)
		}
	})

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1})
	writeChunks(t, w, 25)
	closeWriter(t, w)

	if files, size := dirSize(t, dir); files != 1 || size != int64(25*len(chunk)) {
		t.Errorf("expected all %d bytes in the one log file, got %d bytes in %d files", 25*len(chunk), size, files)
	}
	if !strings.Contains(stderr(), "app.log") {
		t.Errorf("expected the failed rotation to be reported on stderr, got %q", stderr())
	}
}

func TestRotationCountsBytesAlreadyInTheFile(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)
	if _, err := f.Write(bytes.Repeat(chunk, 11)); err != nil {
		t.Fatal(err)
	}

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1})
	writeChunks(t, w, 1)
	closeWriter(t, w)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != int64(len(chunk)) {
		t.Errorf("expected the oversized file to be rotated before the first write, log is %d bytes", info.Size())
	}
}

func TestRotationKeepsFilePermissions(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o600)

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, Compress: true})
	writeChunks(t, w, 12)
	closeWriter(t, w)

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected the log and one backup, got %d files", len(entries))
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v, want -rw-------", e.Name(), info.Mode().Perm())
		}
	}
}

func TestRotationCompressesBackups(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, Compress: true})
	writeChunks(t, w, 12)
	closeWriter(t, w)

	matches, err := filepath.Glob(path + ".*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || !strings.HasSuffix(matches[0], ".gz") {
		t.Fatalf("expected exactly one .gz backup, got %v", matches)
	}
	gz, err := os.Open(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	zr, err := gzip.NewReader(gz)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.Repeat(chunk, 10)) {
		t.Errorf("backup decompressed to %d bytes, want the 10 chunks written before rotation", len(got))
	}
}

func TestRotationReportsFailedCompression(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	// A write-only log cannot be read back for compression.
	path, f := rotatingFile(t, "app.log", 0o200)
	stderr := captureStderr(t)

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, Compress: true})
	writeChunks(t, w, 12)
	closeWriter(t, w)

	if !strings.Contains(stderr(), "permission denied") {
		t.Errorf("expected the failed compression to be reported on stderr, got %q", stderr())
	}
	matches, _ := filepath.Glob(path + ".*")
	if len(matches) != 1 || strings.HasSuffix(matches[0], ".gz") {
		t.Fatalf("expected the uncompressed backup to be kept, got %v", matches)
	}
	if info, err := os.Stat(matches[0]); err != nil || info.Size() != int64(10*len(chunk)) {
		t.Errorf("backup is incomplete: %v, %v", info, err)
	}
}

func TestRotationDoesNotBlockWritesWhileCompressing(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)
	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, Compress: true}).(*rotatingWriter)

	// Holding the housekeeping lock stands in for a compression still running.
	w.tidyMu.Lock()
	done := make(chan error, 1)
	go func() {
		for range 12 {
			if _, err := w.Write(chunk); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("write: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writes are blocked behind compression")
	}
	w.tidyMu.Unlock()
	closeWriter(t, w)

	if matches, _ := filepath.Glob(path + ".*.gz"); len(matches) != 1 {
		t.Errorf("expected the backup to be compressed once Close returns, got %v", matches)
	}
}

func TestCloseBlocksWritesWhileWaiting(t *testing.T) {
	_, f := rotatingFile(t, "app.log", 0o644)
	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, Compress: true}).(*rotatingWriter)

	w.tidyMu.Lock()
	writeChunks(t, w, 12)

	closed := make(chan error, 1)
	go func() { closed <- w.Close() }()
	for w.mu.TryLock() {
		w.mu.Unlock()
		runtime.Gosched()
	}
	written := make(chan error, 1)
	go func() {
		_, err := w.Write(chunk)
		written <- err
	}()

	select {
	case err := <-written:
		w.tidyMu.Unlock()
		t.Fatalf("Write completed while Close was waiting (err %v)", err)
	case err := <-closed:
		w.tidyMu.Unlock()
		t.Fatalf("Close returned while compression was pending (err %v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	w.tidyMu.Unlock()
	for _, ch := range []chan error{closed, written} {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("after release: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("still blocked after releasing the housekeeping lock")
		}
	}
	closeWriter(t, w)
}

func TestRotationReopensWithoutRotatingAfterClose(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)

	logger := New(WithWriter(f), WithRotation(1, 5, 0, false), WithFormat(FormatCLI))
	logger.Info("first")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	logger.Info("second")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if files, _ := dirSize(t, filepath.Dir(path)); files != 1 {
		t.Errorf("expected one file, got %d", files)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"first", "second"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("file lacks %q, holds %q", want, data)
		}
	}
}

func TestRotationNeverRotatesStdio(t *testing.T) {
	tests := []struct {
		name string
		std  **os.File
		opts func(f *os.File) []Option
	}{
		{"stderr", &os.Stderr, func(*os.File) []Option { return nil }},
		{"stdout", &os.Stdout, func(f *os.File) []Option { return []Option{WithWriter(f)} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, f := rotatingFile(t, "std.log", 0o644)
			orig := *tt.std
			*tt.std = f
			t.Cleanup(func() { *tt.std = orig })

			logger := New(append(tt.opts(f), WithFormat(FormatJSON), WithRotation(1, 1, 1, false))...)
			msg := strings.Repeat("x", 1000)
			const records = 1500
			for range records {
				logger.Info(msg)
			}
			if err := logger.Close(); err != nil {
				t.Fatal(err)
			}

			if files, _ := dirSize(t, filepath.Dir(path)); files != 1 {
				t.Errorf("expected no backup file, found %d files", files)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Count(data, []byte("\n")); got != records {
				t.Errorf("expected %d records in the file, got %d", records, got)
			}
			if _, err := f.WriteString("direct\n"); err != nil {
				t.Errorf("file was closed by the logger: %v", err)
			}
			if len(data) <= 1024*1024 {
				t.Fatalf("test wrote only %d bytes, below the rotation limit", len(data))
			}
		})
	}
}
