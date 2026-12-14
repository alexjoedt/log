package log

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
)

func samplingLines(buf interface{ String() string }) []string {
	s := strings.TrimRight(buf.String(), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestSamplingFirstThenEveryNth(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(2, 3))
	for _, m := range []string{"m-01", "m-02", "m-03", "m-04", "m-05", "m-06", "m-07", "m-08", "m-09", "m-10"} {
		logger.Info(m)
	}
	if got, want := samplingLines(buf), []string{"m-01", "m-02", "m-05", "m-08"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestSamplingWithBufferKeepsRecordsWhole(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithBuffer(64, 0), WithSampling(1, 2))
	for _, m := range []string{"message-number-01", "message-number-02", "message-number-03", "message-number-04",
		"message-number-05", "message-number-06", "message-number-07", "message-number-08",
		"message-number-09", "message-number-10", "message-number-11", "message-number-12"} {
		logger.Info(m)
	}
	if err := logger.Flush(); err != nil {
		t.Fatal(err)
	}
	want := []string{"message-number-01", "message-number-03", "message-number-05",
		"message-number-07", "message-number-09", "message-number-11"}
	if got := samplingLines(buf); !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestSamplingNeverDropsErrors(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(1, 0))
	for range 5 {
		logger.Error("boom")
	}
	if got := len(samplingLines(buf)); got != 5 {
		t.Fatalf("got %d lines, want 5", got)
	}
}

func TestSamplingErrorsDoNotConsumeCounter(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(1, 0))
	logger.Error("boom")
	logger.Info("kept")
	logger.Info("dropped")
	out := buf.String()
	if !strings.Contains(out, "kept") || strings.Contains(out, "dropped") {
		t.Fatalf("output = %q, want kept and not dropped", out)
	}
}

func TestSamplingNegativeValuesBehaveAsZero(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(-1, -1))
	for range 3 {
		logger.Info("m")
	}
	if got := samplingLines(buf); len(got) != 0 {
		t.Fatalf("lines = %q, want none", got)
	}
}

func TestSamplingHooksSeeEveryRecord(t *testing.T) {
	buf := &bytes.Buffer{}
	var seen int
	logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(1, 0), WithHook(func(*Entry) error {
		seen++
		return nil
	}))
	for range 5 {
		logger.Info("m")
	}
	if seen != 5 {
		t.Fatalf("hook saw %d records, want 5", seen)
	}
	if got := len(samplingLines(buf)); got != 1 {
		t.Fatalf("got %d lines, want 1", got)
	}
}

func TestSamplingThroughSlogHandler(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(NewHandler(WithWriter(buf), WithFormat(FormatJSON), WithSampling(1, 0)))
	for range 3 {
		logger.Info("m")
	}
	if got := len(samplingLines(buf)); got != 1 {
		t.Fatalf("got %d lines, want 1", got)
	}
}

func TestSamplingConcurrent(t *testing.T) {
	buf := &syncBuffer{}
	logger := New(WithFormat(FormatJSON), WithWriter(buf), WithSampling(10, 10))
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				logger.Info("m")
			}
		}()
	}
	wg.Wait()
	if got := len(samplingLines(buf)); got != 109 {
		t.Fatalf("got %d lines, want 109", got)
	}
}

func TestSamplingCounterSharedByDerivedLoggers(t *testing.T) {
	tests := []struct {
		name string
		run  func(buf *bytes.Buffer)
	}{
		{"logger WithFields", func(buf *bytes.Buffer) {
			logger := New(WithFormat(FormatCLI), WithWriter(buf), WithSampling(1, 0))
			logger.Info("base")
			logger.WithFields("k", "v").Info("derived")
		}},
		{"slog With and WithGroup", func(buf *bytes.Buffer) {
			logger := slog.New(NewHandler(WithWriter(buf), WithFormat(FormatJSON), WithSampling(1, 0)))
			logger.Info("base")
			logger.With("k", "v").WithGroup("g").Info("derived")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			tt.run(buf)
			got := samplingLines(buf)
			if len(got) != 1 || !strings.Contains(got[0], "base") {
				t.Fatalf("lines = %q, want only the base line", got)
			}
		})
	}
}
