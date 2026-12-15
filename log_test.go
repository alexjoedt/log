package log

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLevels(t *testing.T) {
	tests := []struct {
		level Level
		want  string
	}{
		{TRACE, "TRACE"},
		{DEBUG, "DEBUG"},
		{INFO, "INFO"},
		{WARN, "WARN"},
		{ERROR, "ERROR"},
		{FATAL, "FATAL"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.level.String(); got != tt.want {
				t.Errorf("Level.String() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDefaultLogger(t *testing.T) {
	// Test that default logger works
	logger := Default()
	if logger == nil {
		t.Fatal("Default logger is nil")
	}

	// Set a custom default logger
	buf := &bytes.Buffer{}
	customLogger := New(WithWriter(buf))
	SetDefault(customLogger)

	Info("test message")

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected log output to contain 'test message', got: %s", output)
	}

	// Reset to original
	SetDefault(New())
}

func TestLoggerBuilder(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithLevel(DEBUG),
		WithWriter(buf),
		WithFormat(FormatJSON),
		WithDefaultFields("app", "test", "version", "1.0"),
	)

	if logger == nil {
		t.Fatal("Logger is nil")
	}

	logger.Info("test message", "key", "value")

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	if !strings.Contains(output, "app") {
		t.Errorf("Expected output to contain 'app', got: %s", output)
	}
}

func TestLogLevels(t *testing.T) {
	logger, hook := NewTestLogger()

	logger.Trace("trace message")
	logger.Debug("debug message")
	logger.Info("info message")
	logger.Warn("warn message")
	logger.Error("error message")

	if hook.Count() != 5 {
		t.Errorf("Expected 5 log entries, got %d", hook.Count())
	}

	if !hook.HasMessage("trace message") {
		t.Error("Expected to find 'trace message'")
	}

	if !hook.HasLevel(ERROR) {
		t.Error("Expected to find ERROR level")
	}
}

func TestLoggerWithFields(t *testing.T) {
	logger, hook := NewTestLogger()

	// Create a logger with fields
	requestLogger := logger.WithFields("request_id", "12345", "user_id", 42)
	requestLogger.Info("processing request")

	if hook.Count() != 1 {
		t.Fatalf("Expected 1 log entry, got %d", hook.Count())
	}

	entry := hook.LastEntry()
	if entry.Message != "processing request" {
		t.Errorf("Expected message 'processing request', got '%s'", entry.Message)
	}
}

func TestIsLevelEnabled(t *testing.T) {
	logger := New(WithLevel(WARN))

	if logger.IsLevelEnabled(DEBUG) {
		t.Error("DEBUG should not be enabled when level is WARN")
	}

	if logger.IsLevelEnabled(INFO) {
		t.Error("INFO should not be enabled when level is WARN")
	}

	if !logger.IsLevelEnabled(WARN) {
		t.Error("WARN should be enabled when level is WARN")
	}

	if !logger.IsLevelEnabled(ERROR) {
		t.Error("ERROR should be enabled when level is WARN")
	}
}

func TestPackageLevelFunctions(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(WithWriter(buf), WithLevel(DEBUG))
	SetDefault(logger)

	Debug("debug message")
	Info("info message")
	Warn("warn message")
	Error("error message")

	output := buf.String()

	if !strings.Contains(output, "debug message") {
		t.Error("Expected output to contain 'debug message'")
	}
	if !strings.Contains(output, "info message") {
		t.Error("Expected output to contain 'info message'")
	}
	if !strings.Contains(output, "warn message") {
		t.Error("Expected output to contain 'warn message'")
	}
	if !strings.Contains(output, "error message") {
		t.Error("Expected output to contain 'error message'")
	}
}

func TestFatalHandler(t *testing.T) {
	exitCalled := false
	exitCode := 0

	// Set custom exit handler
	SetExitHandler(func(code int) {
		exitCalled = true
		exitCode = code
	})

	logger, _ := NewTestLogger()
	logger.Fatal("fatal error")

	if !exitCalled {
		t.Error("Expected exit handler to be called")
	}

	if exitCode != 1 {
		t.Errorf("Expected exit code 1, got %d", exitCode)
	}

	// Reset exit handler
	SetExitHandler(func(code int) {})
}

func TestContext(t *testing.T) {
	logger, hook := NewTestLogger()

	ctx := ContextWithLogger(context.Background(), logger.Logger)

	FromContext(ctx).Info("message from context")

	if hook.Count() != 1 {
		t.Fatalf("Expected 1 log entry, got %d", hook.Count())
	}

	entry := hook.LastEntry()
	if entry.Message != "message from context" {
		t.Errorf("Expected message 'message from context', got '%s'", entry.Message)
	}
}

func TestContextWithoutLogger(t *testing.T) {
	ctx := context.Background()

	// Should return default logger
	logger := FromContext(ctx)
	if logger == nil {
		t.Error("Expected non-nil logger")
	}
}

func TestHooks(t *testing.T) {
	hookCalled := false
	var capturedEntry *Entry

	hook := func(entry *Entry) error {
		hookCalled = true
		capturedEntry = entry
		return nil
	}

	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithHook(hook),
	)

	logger.Info("test message", "key", "value")

	if !hookCalled {
		t.Error("Expected hook to be called")
	}

	if capturedEntry == nil {
		t.Fatal("Expected captured entry to be non-nil")
	}

	if capturedEntry.Message != "test message" {
		t.Errorf("Expected message 'test message', got '%s'", capturedEntry.Message)
	}

	if capturedEntry.Level != INFO {
		t.Errorf("Expected level INFO, got %v", capturedEntry.Level)
	}
}

func TestHookError(t *testing.T) {
	hookErr := errors.New("hook error")
	hook := func(entry *Entry) error {
		return hookErr
	}

	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithHook(hook),
	)

	// Log should not appear because hook returns error
	logger.Info("test message")

	output := buf.String()
	if strings.Contains(output, "test message") {
		t.Error("Expected log to be suppressed by hook error")
	}
}

func TestTestLogger(t *testing.T) {
	logger, hook := NewTestLogger()

	logger.Info("message 1")
	logger.Warn("message 2")
	logger.Error("message 3")

	if hook.Count() != 3 {
		t.Errorf("Expected 3 entries, got %d", hook.Count())
	}

	if hook.CountLevel(INFO) != 1 {
		t.Errorf("Expected 1 INFO entry, got %d", hook.CountLevel(INFO))
	}

	if hook.CountLevel(WARN) != 1 {
		t.Errorf("Expected 1 WARN entry, got %d", hook.CountLevel(WARN))
	}

	if hook.CountLevel(ERROR) != 1 {
		t.Errorf("Expected 1 ERROR entry, got %d", hook.CountLevel(ERROR))
	}

	lastEntry := hook.LastEntry()
	if lastEntry.Message != "message 3" {
		t.Errorf("Expected last message 'message 3', got '%s'", lastEntry.Message)
	}

	hook.Reset()
	if hook.Count() != 0 {
		t.Errorf("Expected 0 entries after reset, got %d", hook.Count())
	}
}

func TestConsoleFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatConsole),
		WithLevel(DEBUG),
	)

	logger.Info("test message", "key", "value")

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	if !strings.Contains(output, "INFO") {
		t.Errorf("Expected output to contain 'INFO', got: %s", output)
	}
}

func TestJSONFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatJSON),
	)

	logger.Info("test message", "key", "value")

	output := buf.String()
	if !strings.Contains(output, `"msg":"test message"`) {
		t.Errorf("Expected JSON output with message, got: %s", output)
	}
	if !strings.Contains(output, `"key":"value"`) {
		t.Errorf("Expected JSON output with key/value, got: %s", output)
	}
}

func TestTextFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatText),
	)

	logger.Info("test message", "key", "value")

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	if !strings.Contains(output, "key=value") {
		t.Errorf("Expected output to contain 'key=value', got: %s", output)
	}
}

func TestEnvConfiguration(t *testing.T) {
	// This test would require mocking environment variables
	// For now, just test that FromEnv creates a logger
	logger := FromEnv()
	if logger == nil {
		t.Error("Expected non-nil logger from FromEnv")
	}
}

func TestLazyEvaluation(t *testing.T) {
	calls := 0
	fn := func() any {
		calls++
		return "expensive result"
	}

	buf := &bytes.Buffer{}
	logger := New(WithWriter(buf), WithLevel(WARN))
	logger.Debug("m", Lazy(fn))
	if calls != 0 || buf.Len() != 0 {
		t.Errorf("disabled level: calls=%d output=%q, want none", calls, buf.String())
	}

	logger = New(WithWriter(buf), WithLevel(DEBUG))
	logger.Debug("m", Lazy(fn))
	if calls != 1 {
		t.Errorf("enabled level: calls=%d, want 1", calls)
	}
	if !strings.Contains(buf.String(), "expensive result") {
		t.Errorf("expected lazy value in output, got %q", buf.String())
	}
}

func TestMultipleWriters(t *testing.T) {
	buf1 := &bytes.Buffer{}
	buf2 := &bytes.Buffer{}

	logger := New(
		WithWriters(buf1, buf2),
	)

	logger.Info("test message")

	output1 := buf1.String()
	output2 := buf2.String()

	if !strings.Contains(output1, "test message") {
		t.Errorf("Expected output1 to contain 'test message', got: %s", output1)
	}

	if !strings.Contains(output2, "test message") {
		t.Errorf("Expected output2 to contain 'test message', got: %s", output2)
	}
}

func TestTimestampFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatConsole),
		WithTimestampFormat(time.RFC3339Nano),
	)

	logger.Info("test message")

	output := buf.String()
	// Just verify something was logged
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
}

func TestWithoutTimestamp(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatConsole),
		WithoutTimestamp(),
	)

	logger.Info("test message")

	output := buf.String()
	// Verify the message is logged
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	// Verify the output doesn't contain timestamp patterns like "2024" or typical RFC3339 patterns
	// The default timestamp format is RFC3339, so we check for "T" which appears in RFC3339
	if strings.Contains(output, "T") && strings.Count(output, ":") >= 2 {
		t.Errorf("Expected output to not contain timestamp, but got: %s", output)
	}
}

func TestWithoutTimestampJSON(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatJSON),
		WithoutTimestamp(),
	)

	logger.Info("test message")

	output := buf.String()
	// Verify the message is logged
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	// Verify no "time" field in JSON output
	if strings.Contains(output, `"time"`) {
		t.Errorf("Expected JSON output to not contain 'time' field, but got: %s", output)
	}
	// Verify it still contains level and msg
	if !strings.Contains(output, `"level"`) || !strings.Contains(output, `"msg"`) {
		t.Errorf("Expected JSON output to contain 'level' and 'msg' fields, got: %s", output)
	}
}

func TestWithoutTimestampText(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithWriter(buf),
		WithFormat(FormatText),
		WithoutTimestamp(),
	)

	logger.Info("test message")

	output := buf.String()
	// Verify the message is logged
	if !strings.Contains(output, "test message") {
		t.Errorf("Expected output to contain 'test message', got: %s", output)
	}
	// Verify no "time=" field in text output
	if strings.Contains(output, "time=") {
		t.Errorf("Expected text output to not contain 'time=' field, but got: %s", output)
	}
	// Verify it still contains level and msg
	if !strings.Contains(output, "level=") || !strings.Contains(output, "msg=") {
		t.Errorf("Expected text output to contain 'level=' and 'msg=' fields, got: %s", output)
	}
}

func TestErrorWithError(t *testing.T) {
	logger, hook := NewTestLogger()

	testErr := errors.New("test error")
	logger.Error("operation failed", "error", testErr)

	if hook.Count() != 1 {
		t.Fatalf("Expected 1 log entry, got %d", hook.Count())
	}

	entry := hook.LastEntry()
	if entry.Error == nil {
		t.Error("Expected entry to have error set")
	}
	if entry.Error.Error() != "test error" {
		t.Errorf("Expected error 'test error', got '%v'", entry.Error)
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Level
	}{
		// Full level names
		{name: "trace lowercase", input: "trace", want: TRACE},
		{name: "debug lowercase", input: "debug", want: DEBUG},
		{name: "info lowercase", input: "info", want: INFO},
		{name: "warn lowercase", input: "warn", want: WARN},
		{name: "warning lowercase", input: "warning", want: WARN},
		{name: "error lowercase", input: "error", want: ERROR},
		{name: "fatal lowercase", input: "fatal", want: FATAL},

		// Abbreviations
		{name: "trace abbrev", input: "trc", want: TRACE},
		{name: "debug abbrev", input: "dbg", want: DEBUG},
		{name: "info abbrev", input: "inf", want: INFO},
		{name: "error abbrev", input: "err", want: ERROR},
		{name: "fatal abbrev fat", input: "fat", want: FATAL},
		{name: "fatal abbrev fatl", input: "fatl", want: FATAL},
		{name: "fatal abbrev ftl", input: "ftl", want: FATAL},

		// Case insensitivity
		{name: "uppercase TRACE", input: "TRACE", want: TRACE},
		{name: "uppercase DEBUG", input: "DEBUG", want: DEBUG},
		{name: "uppercase INFO", input: "INFO", want: INFO},
		{name: "uppercase WARN", input: "WARN", want: WARN},
		{name: "uppercase ERROR", input: "ERROR", want: ERROR},
		{name: "uppercase FATAL", input: "FATAL", want: FATAL},
		{name: "mixed case TrAcE", input: "TrAcE", want: TRACE},
		{name: "mixed case DeBuG", input: "DeBuG", want: DEBUG},
		{name: "mixed case InFo", input: "InFo", want: INFO},
		{name: "mixed case WaRn", input: "WaRn", want: WARN},
		{name: "mixed case ErRoR", input: "ErRoR", want: ERROR},
		{name: "mixed case FaTaL", input: "FaTaL", want: FATAL},

		// Whitespace handling
		{name: "leading space", input: "  info", want: INFO},
		{name: "trailing space", input: "warn  ", want: WARN},
		{name: "both spaces", input: "  error  ", want: ERROR},
		{name: "tabs and spaces", input: "\t debug \t", want: DEBUG},

		// Invalid inputs (should return ERROR as default)
		{name: "empty string", input: "", want: ERROR},
		{name: "unknown level", input: "unknown", want: ERROR},
		{name: "invalid abbrev", input: "xyz", want: ERROR},
		{name: "numeric", input: "123", want: ERROR},
		{name: "special chars", input: "!@#", want: ERROR},
		{name: "spaces only", input: "   ", want: ERROR},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseLogLevel(tt.input)
			if got != tt.want {
				t.Errorf("ParseLogLevel(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestNewSlogHandler(t *testing.T) {
	t.Run("creates valid handler", func(t *testing.T) {
		handler := NewSlogHandler()
		if handler == nil {
			t.Fatal("NewSlogHandler returned nil")
		}
	})

	t.Run("works with slog.New", func(t *testing.T) {
		buf := &bytes.Buffer{}
		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf),
		)

		logger := slog.New(handler)
		logger.Info("test message", "key", "value")

		output := buf.String()
		if !strings.Contains(output, "test message") {
			t.Errorf("Expected output to contain 'test message', got: %s", output)
		}
		if !strings.Contains(output, "key") {
			t.Errorf("Expected output to contain 'key', got: %s", output)
		}
	})

	t.Run("respects level option", func(t *testing.T) {
		buf := &bytes.Buffer{}
		handler := NewSlogHandler(
			WithLevel(WARN),
			WithFormat(FormatJSON),
			WithWriter(buf),
		)

		logger := slog.New(handler)
		logger.Debug("debug message")
		logger.Info("info message")
		logger.Warn("warn message")

		output := buf.String()
		if strings.Contains(output, "debug message") {
			t.Error("DEBUG message should be filtered")
		}
		if strings.Contains(output, "info message") {
			t.Error("INFO message should be filtered")
		}
		if !strings.Contains(output, "warn message") {
			t.Error("WARN message should be logged")
		}
	})

	t.Run("applies default fields", func(t *testing.T) {
		buf := &bytes.Buffer{}
		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf),
			WithDefaultFields("app", "test", "version", "1.0"),
		)

		logger := slog.New(handler)
		logger.Info("message")

		output := buf.String()
		if !strings.Contains(output, "app") {
			t.Errorf("Expected output to contain 'app', got: %s", output)
		}
		if !strings.Contains(output, "test") {
			t.Errorf("Expected output to contain 'test', got: %s", output)
		}
		if !strings.Contains(output, "version") {
			t.Errorf("Expected output to contain 'version', got: %s", output)
		}
	})

	t.Run("supports all formats", func(t *testing.T) {
		formats := []Format{FormatJSON, FormatText, FormatConsole}
		for _, format := range formats {
			t.Run(string(format), func(t *testing.T) {
				buf := &bytes.Buffer{}
				handler := NewSlogHandler(
					WithLevel(INFO),
					WithFormat(format),
					WithWriter(buf),
				)

				logger := slog.New(handler)
				logger.Info("test message")

				output := buf.String()
				if !strings.Contains(output, "test message") {
					t.Errorf("Format %s: expected output to contain 'test message', got: %s", format, output)
				}
			})
		}
	})

	t.Run("applies hooks", func(t *testing.T) {
		buf := &bytes.Buffer{}
		var hookCalled bool
		hook := func(entry *Entry) error {
			hookCalled = true
			if entry.Message != "test message" {
				t.Errorf("Expected message 'test message', got '%s'", entry.Message)
			}
			return nil
		}

		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf),
			WithHook(hook),
		)

		logger := slog.New(handler)
		logger.Info("test message")

		if !hookCalled {
			t.Error("Hook was not called")
		}
	})

	t.Run("handles odd-length default fields", func(t *testing.T) {
		buf := &bytes.Buffer{}
		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf),
			WithDefaultFields("app", "test", "orphan"),
		)

		logger := slog.New(handler)
		logger.Info("message")

		output := buf.String()
		if !strings.Contains(output, "app") {
			t.Error("Expected 'app' field to be included")
		}
		if !strings.Contains(output, `"!BADKEY":"orphan"`) {
			t.Errorf("Expected orphan argument as !BADKEY, got %q", output)
		}
	})

	t.Run("handles non-string keys in default fields", func(t *testing.T) {
		buf := &bytes.Buffer{}
		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf),
			WithDefaultFields(123, "numeric_key"),
		)

		logger := slog.New(handler)
		logger.Info("message")

		output := buf.String()
		if !strings.Contains(output, "message") {
			t.Error("Message should be logged despite non-string key")
		}
	})
}

func TestNewSlogHandlerFeatureParity(t *testing.T) {
	t.Run("produces same output as New()", func(t *testing.T) {
		buf1 := &bytes.Buffer{}
		buf2 := &bytes.Buffer{}

		// Using New()
		logger1 := New(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf1),
			WithoutTimestamp(),
		)
		logger1.Info("test message", "key", "value")

		// Using NewSlogHandler()
		handler := NewSlogHandler(
			WithLevel(INFO),
			WithFormat(FormatJSON),
			WithWriter(buf2),
			WithoutTimestamp(),
			WithDefaultFields("key", "value"),
		)
		logger2 := slog.New(handler)
		logger2.Info("test message")

		output1 := buf1.String()
		output2 := buf2.String()

		// Both should contain the same key elements
		if !strings.Contains(output1, "test message") || !strings.Contains(output2, "test message") {
			t.Error("Both outputs should contain 'test message'")
		}
		if !strings.Contains(output1, "key") || !strings.Contains(output2, "key") {
			t.Error("Both outputs should contain 'key'")
		}
	})
}

func TestNewHandlerDefaultFieldsMatchNew(t *testing.T) {
	tests := []struct {
		name string
		args []any
		want string
	}{
		{"key value pairs", []any{"service", "api", "version", "1.0"}, `"service":"api"`},
		{"single attr", []any{slog.String("service", "api")}, `"service":"api"`},
		{"several attrs", []any{slog.String("service", "api"), slog.Int("port", 80)}, `"port":80`},
		{"mixed", []any{"service", "api", slog.Int("port", 80), "env", "dev"}, `"env":"dev"`},
		{"odd trailing argument", []any{"service", "api", "orphan"}, `"!BADKEY":"orphan"`},
		{"non-string key", []any{123, "numeric_key"}, `"!BADKEY":123`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var viaNew, viaHandler bytes.Buffer
			New(
				WithFormat(FormatJSON),
				WithWriter(&viaNew),
				WithoutTimestamp(),
				WithDefaultFields(tt.args...),
			).Info("message")
			slog.New(NewHandler(
				WithFormat(FormatJSON),
				WithWriter(&viaHandler),
				WithoutTimestamp(),
				WithDefaultFields(tt.args...),
			)).Info("message")

			if viaNew.String() != viaHandler.String() {
				t.Errorf("NewHandler output differs from New:\n new:     %s handler: %s", viaNew.String(), viaHandler.String())
			}
			if !strings.Contains(viaHandler.String(), tt.want) {
				t.Errorf("output %q does not contain %s", viaHandler.String(), tt.want)
			}
		})
	}
}

func TestLevelImplementsSlogLeveler(t *testing.T) {
	// Verify that Level implements slog.Leveler interface
	var _ slog.Leveler = Level(0)
	var _ slog.Leveler = DEBUG
	var _ slog.Leveler = INFO

	// Test Level() method
	if DEBUG.Level() != slog.Level(DEBUG) {
		t.Errorf("DEBUG.Level() = %v, want %v", DEBUG.Level(), slog.Level(DEBUG))
	}
	if INFO.Level() != slog.LevelInfo {
		t.Errorf("INFO.Level() = %v, want %v", INFO.Level(), slog.LevelInfo)
	}
}

func TestWithSlogLevel(t *testing.T) {
	buf := &bytes.Buffer{}

	// Test with slog.Level directly
	logger := New(
		WithLevel(slog.LevelDebug),
		WithWriter(buf),
		WithFormat(FormatJSON),
	)

	logger.Debug("debug message")
	logger.Info("info message")

	output := buf.String()
	if !strings.Contains(output, "debug message") {
		t.Error("Expected debug message to be logged")
	}
	if !strings.Contains(output, "info message") {
		t.Error("Expected info message to be logged")
	}
}

// Tests for the CLI handler field rendering.

func TestCLIHandlerRendersFields(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLISymbols(),
		WithCLIFields(true),
	)
	logger := slog.New(handler)
	logger.Info("received message", "msg", "hello", "count", 42)

	output := buf.String()
	if !strings.Contains(output, "received message") {
		t.Errorf("expected message in output, got: %s", output)
	}
	if !strings.Contains(output, "msg=hello") {
		t.Errorf("expected msg=hello in output, got: %s", output)
	}
	if !strings.Contains(output, "count=42") {
		t.Errorf("expected count=42 in output, got: %s", output)
	}
}

func TestCLIHandlerRendersFieldsViaLogger(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLISymbols(),
		WithCLIFields(true),
	)
	logger.Info("processing", "user", "alice", "id", 7)

	output := buf.String()
	if !strings.Contains(output, "processing") {
		t.Errorf("expected message in output, got: %s", output)
	}
	if !strings.Contains(output, "user=alice") {
		t.Errorf("expected user=alice in output, got: %s", output)
	}
	if !strings.Contains(output, "id=7") {
		t.Errorf("expected id=7 in output, got: %s", output)
	}
}

func TestCLIHandlerWithAttrs(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLIFields(true),
	)
	// WithAttrs simulates slog attaching persistent fields (e.g. via slog.New(handler).With(...))
	logger := slog.New(handler).With("service", "api", "version", "2")
	logger.Info("started")

	output := buf.String()
	if !strings.Contains(output, "service=api") {
		t.Errorf("expected service=api in output, got: %s", output)
	}
	if !strings.Contains(output, "version=2") {
		t.Errorf("expected version=2 in output, got: %s", output)
	}
}

func TestCLIHandlerWithGroup(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLIFields(true),
	)
	logger := slog.New(handler).WithGroup("req")
	logger.Info("handled", "method", "GET", "path", "/health")

	output := buf.String()
	if !strings.Contains(output, "req.method=GET") {
		t.Errorf("expected req.method=GET in output, got: %s", output)
	}
	if !strings.Contains(output, "req.path=/health") {
		t.Errorf("expected req.path=/health in output, got: %s", output)
	}
}

func TestCLIHandlerNoFieldsNoTrailingSpace(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLISymbols(),
	)
	logger := slog.New(handler)
	logger.Info("simple message")

	output := buf.String()
	// Output should end with "\n", not have a trailing space before newline.
	if strings.Contains(output, " \n") {
		t.Errorf("unexpected trailing space before newline: %q", output)
	}
}

func TestCLIHandlerLevelFiltering(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithLevel(WARN),
	)
	logger := slog.New(handler)
	logger.Info("should be filtered", "key", "value")
	logger.Warn("should appear", "key", "value")

	output := buf.String()
	if strings.Contains(output, "should be filtered") {
		t.Errorf("INFO message should be filtered at WARN level, got: %s", output)
	}
	if !strings.Contains(output, "should appear") {
		t.Errorf("WARN message should appear, got: %s", output)
	}
}

func TestWithCLIFieldsEnabled(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLIFields(true),
	)
	logger.Info("hello", "user", "alice", "count", 3)

	output := buf.String()
	if !strings.Contains(output, "hello") {
		t.Errorf("expected message in output, got: %s", output)
	}
	if !strings.Contains(output, "user=alice") {
		t.Errorf("expected user=alice in output, got: %s", output)
	}
	if !strings.Contains(output, "count=3") {
		t.Errorf("expected count=3 in output, got: %s", output)
	}
}

func TestWithCLIFieldsDisabled(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := New(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLIFields(false),
	)
	logger.Info("hello", "user", "alice", "count", 3)

	output := buf.String()
	if !strings.Contains(output, "hello") {
		t.Errorf("expected message in output, got: %s", output)
	}
	if strings.Contains(output, "user=alice") {
		t.Errorf("fields should be suppressed, got: %s", output)
	}
	if strings.Contains(output, "count=3") {
		t.Errorf("fields should be suppressed, got: %s", output)
	}
}

func TestWithCLIFieldsDisabledSuppressesWithAttrs(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := NewSlogHandler(
		WithFormat(FormatCLI),
		WithWriter(buf),
		WithCLIFields(false),
	)
	// persistent fields via slog.Logger.With should also be suppressed
	logger := slog.New(handler).With("service", "api")
	logger.Info("started")

	output := buf.String()
	if strings.Contains(output, "service=api") {
		t.Errorf("persistent fields should be suppressed when CLIFields=false, got: %s", output)
	}
}

func TestNewCLILoggerDefaultsFieldsOn(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := NewCLILogger(WithWriter(buf))
	logger.Info("hello", "key", "val")

	output := buf.String()
	if !strings.Contains(output, "key=val") {
		t.Errorf("NewCLILogger should render fields by default, got: %s", output)
	}
}

func TestNewCLILoggerFieldsOptOut(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := NewCLILogger(WithWriter(buf), WithCLIFields(false))
	logger.Info("hello", "key", "val")

	output := buf.String()
	if strings.Contains(output, "key=val") {
		t.Errorf("expected fields suppressed with WithCLIFields(false), got: %s", output)
	}
}

func TestDynamicLogLevel(t *testing.T) {
	buf := &bytes.Buffer{}

	// Create a dynamic level
	logLevel := &slog.LevelVar{}
	logLevel.Set(slog.LevelInfo)

	logger := New(
		WithLevel(logLevel),
		WithWriter(buf),
		WithFormat(FormatJSON),
	)

	// Initially at INFO, debug should be filtered
	logger.Debug("debug 1")
	logger.Info("info 1")

	output1 := buf.String()
	if strings.Contains(output1, "debug 1") {
		t.Error("DEBUG message should be filtered at INFO level")
	}
	if !strings.Contains(output1, "info 1") {
		t.Error("INFO message should be logged")
	}

	// Clear buffer
	buf.Reset()

	// Change level to DEBUG at runtime
	logLevel.Set(slog.LevelDebug)

	// Now debug should appear
	logger.Debug("debug 2")
	logger.Info("info 2")

	output2 := buf.String()
	if !strings.Contains(output2, "debug 2") {
		t.Error("DEBUG message should be logged after level change")
	}
	if !strings.Contains(output2, "info 2") {
		t.Error("INFO message should be logged after level change")
	}
}

func TestDynamicLogLevelWithIsLevelEnabled(t *testing.T) {
	logLevel := &slog.LevelVar{}
	logLevel.Set(slog.LevelInfo)

	logger := New(WithLevel(logLevel))

	// Initially at INFO
	if logger.IsLevelEnabled(DEBUG) {
		t.Error("DEBUG should not be enabled at INFO level")
	}
	if !logger.IsLevelEnabled(INFO) {
		t.Error("INFO should be enabled at INFO level")
	}

	// Change to DEBUG
	logLevel.Set(slog.LevelDebug)

	// Now DEBUG is enabled
	if !logger.IsLevelEnabled(DEBUG) {
		t.Error("DEBUG should be enabled after level change")
	}
	if !logger.IsLevelEnabled(INFO) {
		t.Error("INFO should still be enabled after level change")
	}
}

func TestWithLevelBackwardCompatibility(t *testing.T) {
	buf := &bytes.Buffer{}

	// Old API should still work - passing log.Level directly
	logger := New(
		WithLevel(DEBUG),
		WithWriter(buf),
	)

	logger.Debug("debug message")

	output := buf.String()
	if !strings.Contains(output, "debug message") {
		t.Error("Expected debug message with backward compatible API")
	}
}

func TestConfigLevelMethod(t *testing.T) {
	// Test static level
	config := &Config{
		leveler: INFO,
	}
	if config.Level() != INFO {
		t.Errorf("Config.Level() = %v, want %v", config.Level(), INFO)
	}

	// Test dynamic level
	logLevel := &slog.LevelVar{}
	logLevel.Set(slog.LevelDebug)
	config2 := &Config{
		leveler: logLevel,
	}
	if config2.Level() != DEBUG {
		t.Errorf("Config.Level() = %v, want %v", config2.Level(), DEBUG)
	}

	// Change dynamic level
	logLevel.Set(slog.LevelWarn)
	if config2.Level() != WARN {
		t.Errorf("Config.Level() after change = %v, want %v", config2.Level(), WARN)
	}

	// Test nil leveler
	config3 := &Config{
		leveler: nil,
	}
	if config3.Level() != INFO {
		t.Errorf("Config.Level() with nil = %v, want %v (default)", config3.Level(), INFO)
	}
}

func TestPackageFunctionsReportCallerFile(t *testing.T) {
	tests := []struct {
		name string
		call func()
	}{
		{"Trace", func() { Trace("m") }},
		{"Debug", func() { Debug("m") }},
		{"Info", func() { Info("m") }},
		{"Warn", func() { Warn("m") }},
		{"Error", func() { Error("m") }},
		{"Fatal", func() { Fatal("m") }},
		{"Success", func() { Success("m") }},
		{"Failure", func() { Failure("m") }},
		{"Step", func() { Step("m") }},
	}

	replaceExitHandler(t, func(int) {})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := Default()
			SetDefault(New(WithWriter(&buf), WithFormat(FormatJSON), WithCaller(), WithLevel(TRACE)))
			t.Cleanup(func() { SetDefault(prev) })

			tt.call()

			assertSourceFile(t, buf.Bytes(), "log_test.go")
		})
	}
}

func TestLoggerMethodReportsCallerFile(t *testing.T) {
	var buf bytes.Buffer
	logger := New(WithWriter(&buf), WithFormat(FormatJSON), WithCaller())

	logger.Info("m")

	assertSourceFile(t, buf.Bytes(), "log_test.go")
}

func assertSourceFile(t *testing.T, line []byte, wantSuffix string) {
	t.Helper()
	var rec struct {
		Source struct {
			File string `json:"file"`
		} `json:"source"`
	}
	if err := json.Unmarshal(line, &rec); err != nil {
		t.Fatalf("decoding %q: %v", line, err)
	}
	if !strings.HasSuffix(rec.Source.File, wantSuffix) {
		t.Errorf("source.file = %q, want suffix %q", rec.Source.File, wantSuffix)
	}
}

func TestStdHandlersPrintLevelNames(t *testing.T) {
	replaceExitHandler(t, func(int) {})

	tests := []struct {
		name   string
		format Format
		call   func(*Logger)
		want   string
		notIn  string
	}{
		{"json trace", FormatJSON, func(l *Logger) { l.Trace("m") }, `"level":"TRACE"`, "DEBUG-4"},
		{"json fatal", FormatJSON, func(l *Logger) { l.Fatal("m") }, `"level":"FATAL"`, "ERROR+4"},
		{"text trace", FormatText, func(l *Logger) { l.Trace("m") }, `level=TRACE`, "DEBUG-4"},
		{"text fatal", FormatText, func(l *Logger) { l.Fatal("m") }, `level=FATAL`, "ERROR+4"},
		{"json debug", FormatJSON, func(l *Logger) { l.Debug("m") }, `"level":"DEBUG"`, "TRACE"},
		{"json info", FormatJSON, func(l *Logger) { l.Info("m") }, `"level":"INFO"`, "FATAL"},
		{"json warn", FormatJSON, func(l *Logger) { l.Warn("m") }, `"level":"WARN"`, "FATAL"},
		{"json error", FormatJSON, func(l *Logger) { l.Error("m") }, `"level":"ERROR"`, "FATAL"},
		{"text debug", FormatText, func(l *Logger) { l.Debug("m") }, `level=DEBUG`, "TRACE"},
		{"text error", FormatText, func(l *Logger) { l.Error("m") }, `level=ERROR`, "FATAL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			tt.call(New(WithWriter(&buf), WithFormat(tt.format), WithLevel(TRACE)))

			got := buf.String()
			if !strings.Contains(got, tt.want) {
				t.Errorf("output %q does not contain %q", got, tt.want)
			}
			if strings.Contains(got, tt.notIn) {
				t.Errorf("output %q contains %q", got, tt.notIn)
			}
		})
	}
}

func TestStdHandlersKeepIntermediateLevelOffsets(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(WithWriter(&buf), WithFormat(FormatJSON))
	rec := slog.NewRecord(time.Now(), slog.Level(2), "m", 0)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"level":"INFO+2"`) {
		t.Errorf("output %q does not keep INFO+2", buf.String())
	}
}

func TestStdHandlersLeaveUserLevelAttrAlone(t *testing.T) {
	var buf bytes.Buffer
	New(WithWriter(&buf), WithFormat(FormatJSON)).Info("m", slog.Group("g", slog.String("level", "gold")))

	if !strings.Contains(buf.String(), `"g":{"level":"gold"}`) {
		t.Errorf("group attribute rewritten: %q", buf.String())
	}
}

func TestStdHandlersLevelNamesWithoutTimestamp(t *testing.T) {
	replaceExitHandler(t, func(int) {})

	for _, format := range []Format{FormatJSON, FormatText} {
		t.Run(string(format), func(t *testing.T) {
			var buf bytes.Buffer
			New(WithWriter(&buf), WithFormat(format), WithoutTimestamp()).Fatal("m")

			got := buf.String()
			if strings.Contains(got, "time") {
				t.Errorf("output %q has a time key", got)
			}
			if !strings.Contains(got, "FATAL") {
				t.Errorf("output %q does not print FATAL", got)
			}
		})
	}
}

func TestGetDefaultLevelFromEnv(t *testing.T) {
	tests := []struct {
		env  string
		want Level
	}{
		{"err", ERROR},
		{" Debug ", DEBUG},
		{"ftl", FATAL},
		{"trc", TRACE},
		{"warning", WARN},
		{"nonsense", INFO},
		{"", INFO},
	}

	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tt.env)
			if got := getDefaultLevel(); got != tt.want {
				t.Errorf("LOG_LEVEL=%q: got %v, want %v", tt.env, got, tt.want)
			}
		})
	}
}

func TestGetDefaultFormatFromEnv(t *testing.T) {
	tests := []struct {
		env  string
		want Format
	}{
		{"cli", FormatCLI},
		{" JSON ", FormatJSON},
		{"nonsense", FormatConsole},
		{"", FormatConsole},
	}

	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv("LOG_FORMAT", tt.env)
			if got := getDefaultFormat(); got != tt.want {
				t.Errorf("LOG_FORMAT=%q: got %v, want %v", tt.env, got, tt.want)
			}
		})
	}
}

func TestParseLogLevelUnknownIsError(t *testing.T) {
	if got := ParseLogLevel("nonsense"); got != ERROR {
		t.Errorf("ParseLogLevel(nonsense) = %v, want ERROR", got)
	}
}
