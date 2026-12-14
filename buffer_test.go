package log

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func bufferedLogger(format Format, opts ...Option) (*Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	opts = append([]Option{WithFormat(format), WithWriter(buf), WithBuffer(8192, 0)}, opts...)
	return New(opts...), buf
}

func replaceExitHandler(t *testing.T, h func(int)) {
	t.Helper()
	prev := getExitHandler()
	SetExitHandler(h)
	t.Cleanup(func() { SetExitHandler(prev) })
}

func TestBufferFlushesErrorInCLIFormat(t *testing.T) {
	logger, buf := bufferedLogger(FormatCLI)

	logger.Error("boom")

	if !strings.Contains(buf.String(), "boom") {
		t.Errorf("Error not flushed, writer holds %q", buf.String())
	}
}

func TestBufferFlushesBeforeFatalExit(t *testing.T) {
	logger, buf := bufferedLogger(FormatCLI)

	var atExit string
	replaceExitHandler(t, func(int) { atExit = buf.String() })

	logger.Fatal("cannot start")

	if !strings.Contains(atExit, "cannot start") {
		t.Errorf("writer held %q when the exit handler ran", atExit)
	}
}

func TestBufferKeepsInfoWithErrorWord(t *testing.T) {
	logger, buf := bufferedLogger(FormatConsole)

	logger.Info("no ERROR here")

	if buf.Len() != 0 {
		t.Fatalf("Info was flushed early: %q", buf.String())
	}
	if err := logger.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if !strings.Contains(buf.String(), "no ERROR here") {
		t.Errorf("Flush did not write the message, writer holds %q", buf.String())
	}
}

func TestBufferFlushesErrorThroughSlogHandler(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(NewHandler(WithFormat(FormatCLI), WithWriter(buf), WithBuffer(8192, 0)))

	logger.Info("early")
	logger.Error("boom")

	for _, want := range []string{"early", "boom"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("writer lacks %q, holds %q", want, buf.String())
		}
	}
}

func TestFlush(t *testing.T) {
	logger, buf := bufferedLogger(FormatCLI)

	logger.Info("hello")
	if buf.Len() != 0 {
		t.Fatalf("Info was flushed early: %q", buf.String())
	}
	if err := logger.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if !strings.Contains(buf.String(), "hello") {
		t.Errorf("writer lacks message, holds %q", buf.String())
	}

	unbuffered := New(WithWriter(&bytes.Buffer{}))
	if err := unbuffered.Flush(); err != nil {
		t.Errorf("Flush without buffer = %v, want nil", err)
	}
}

func TestFatalFlushesWhenHookFails(t *testing.T) {
	hook := func(e *Entry) error {
		if e.Level == FATAL {
			return errors.New("hook failed")
		}
		return nil
	}
	logger, buf := bufferedLogger(FormatCLI, WithHook(hook))

	var atExit string
	replaceExitHandler(t, func(int) { atExit = buf.String() })

	logger.Info("before")
	logger.Fatal("dropped")

	if !strings.Contains(atExit, "before") {
		t.Errorf("writer held %q when the exit handler ran", atExit)
	}
	if strings.Contains(atExit, "dropped") {
		t.Errorf("fatal record was written despite the hook error: %q", atExit)
	}
}

func TestBufferFlushesErrorAfterSuccessfulHook(t *testing.T) {
	hook := func(*Entry) error { return nil }
	for _, format := range []Format{FormatConsole, FormatCLI, FormatJSON, FormatText} {
		t.Run(string(format), func(t *testing.T) {
			logger, buf := bufferedLogger(format, WithHook(hook))

			logger.Error("boom")

			if !strings.Contains(buf.String(), "boom") {
				t.Errorf("Error not flushed, writer holds %q", buf.String())
			}
		})
	}
}

func TestCloseWritesBufferedOutput(t *testing.T) {
	logger, buf := bufferedLogger(FormatCLI)

	logger.Info("pending")
	if buf.Len() != 0 {
		t.Fatalf("Info was flushed early: %q", buf.String())
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !strings.Contains(buf.String(), "pending") {
		t.Errorf("Close did not write the message, writer holds %q", buf.String())
	}
}

func TestCloseTwice(t *testing.T) {
	logger, _ := bufferedLogger(FormatCLI)

	for i := range 2 {
		if err := logger.Close(); err != nil {
			t.Errorf("Close #%d = %v, want nil", i+1, err)
		}
	}
	if err := logger.WithFields("a", "b").Close(); err != nil {
		t.Errorf("Close on derived logger = %v, want nil", err)
	}
}

func TestCloseStopsFlushGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()

	logger := New(WithWriter(&bytes.Buffer{}), WithBuffer(8192, time.Hour))
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if after := runtime.NumGoroutine(); after != before {
		t.Errorf("goroutines: %d before New, %d after Close", before, after)
	}
}

func TestLoggerWritesThroughAfterClose(t *testing.T) {
	logger, buf := bufferedLogger(FormatCLI)

	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	logger.Info("late")

	if !strings.Contains(buf.String(), "late") {
		t.Errorf("line after Close not written, writer holds %q", buf.String())
	}
}

func TestCloseLeavesCallerFileOpen(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })

	logger := New(WithWriter(f), WithBuffer(8192, 0))
	logger.Info("hello")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, err := f.Write([]byte("still open\n")); err != nil {
		t.Errorf("caller's file was closed: %v", err)
	}
}

func TestCloseWritesBufferedOutputToRotatedFile(t *testing.T) {
	path, f := rotatingFile(t, "app.log", 0o644)

	logger := New(WithWriter(f), WithBuffer(8192, 0), WithRotation(1, 1, 0, false))
	logger.Info("pending")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "pending") {
		t.Errorf("file holds %q, want the buffered line", data)
	}
}

func TestCloseThroughSlogHandler(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewHandler(WithWriter(buf), WithBuffer(8192, 0))

	slog.New(handler).Info("pending")
	closer, ok := slog.New(handler).Handler().(io.Closer)
	if !ok {
		t.Fatalf("%T does not implement io.Closer", handler)
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !strings.Contains(buf.String(), "pending") {
		t.Errorf("Close did not write the message, writer holds %q", buf.String())
	}

	derived := handler.WithAttrs([]slog.Attr{slog.String("k", "v")}).WithGroup("g")
	if err := derived.(io.Closer).Close(); err != nil {
		t.Errorf("Close on derived handler = %v, want nil", err)
	}
}

func TestBufferFlushesOnInterval(t *testing.T) {
	buf := &syncBuffer{}
	logger := New(WithWriter(buf), WithBuffer(8192, 10*time.Millisecond))
	t.Cleanup(func() { logger.Close() })

	logger.Info("tick")

	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(buf.String(), "tick") {
		if time.Now().After(deadline) {
			t.Fatal("Info was not flushed by the interval")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
