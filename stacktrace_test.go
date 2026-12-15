package log

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("decoding %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestWithStackTraceAddsTraceAtAndAboveLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := New(WithWriter(&buf), WithFormat(FormatJSON), WithStackTrace(ERROR))

	logger.Info("below")
	logger.Error("at")

	lines := decodeLines(t, &buf)
	if _, ok := lines[0]["stacktrace"]; ok {
		t.Errorf("INFO record has a stacktrace: %v", lines[0])
	}
	st, ok := lines[1]["stacktrace"].(string)
	if !ok {
		t.Fatalf("ERROR record has no stacktrace string: %v", lines[1])
	}
	if !strings.Contains(st, "TestWithStackTraceAddsTraceAtAndAboveLevel") {
		t.Errorf("stacktrace does not name the test function:\n%s", st)
	}
}

func TestStackTraceOffByDefault(t *testing.T) {
	var buf bytes.Buffer
	logger := New(WithWriter(&buf), WithFormat(FormatJSON))

	logger.Error("boom")

	if _, ok := decodeLines(t, &buf)[0]["stacktrace"]; ok {
		t.Errorf("stacktrace present without WithStackTrace: %s", buf.String())
	}
}

func TestWithStackTraceOnNewHandler(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewHandler(WithWriter(&buf), WithFormat(FormatJSON), WithStackTrace(WARN)))

	logger.Warn("careful")

	if _, ok := decodeLines(t, &buf)[0]["stacktrace"].(string); !ok {
		t.Errorf("WARN record has no stacktrace: %s", buf.String())
	}
}

func TestStackTraceReachesHooks(t *testing.T) {
	var fields []any
	logger := New(
		WithWriter(&bytes.Buffer{}),
		WithStackTrace(ERROR),
		WithHook(func(e *Entry) error {
			fields = e.Fields
			return nil
		}),
	)

	logger.Error("boom")

	if !slices.Contains(fields, any("stacktrace")) {
		t.Errorf("hook fields lack stacktrace: %v", fields)
	}
}
