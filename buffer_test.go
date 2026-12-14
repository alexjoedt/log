package log

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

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
