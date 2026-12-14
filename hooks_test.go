package log

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"testing"
)

// resetGlobalHooks removes hooks registered during the test.
func resetGlobalHooks(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		globalHooksLock.Lock()
		defer globalHooksLock.Unlock()
		globalHooks = nil
	})
}

func TestRegisterHookReachesExistingLoggers(t *testing.T) {
	resetGlobalHooks(t)
	logger := New(WithWriter(&bytes.Buffer{}))

	var got []string
	RegisterHook(func(e *Entry) error {
		got = append(got, e.Message)
		return nil
	})
	logger.Info("after registration")

	if len(got) != 1 || got[0] != "after registration" {
		t.Errorf("expected the hook to see the entry of a logger created before it, got %v", got)
	}
}

func TestHookEntryIncludesLoggerFields(t *testing.T) {
	var got []any
	logger := New(
		WithWriter(&bytes.Buffer{}),
		WithDefaultFields("service", "api"),
		WithHook(func(e *Entry) error {
			got = e.Fields
			return nil
		}),
	)

	logger.WithFields("request_id", "42").Info("msg", "k", "v")

	want := []any{"service", "api", "request_id", "42", "k", "v"}
	if !slices.Equal(got, want) {
		t.Errorf("got fields %v, want %v", got, want)
	}
}

func TestHookEntryQualifiesGroupedFields(t *testing.T) {
	var got []any
	handler := NewHandler(
		WithWriter(&bytes.Buffer{}),
		WithHook(func(e *Entry) error {
			got = e.Fields
			return nil
		}),
	)

	slog.New(handler).With("a", 1).WithGroup("req").With("id", 2).Info("msg", "k", "v")

	want := []any{"a", int64(1), "req.id", int64(2), "req.k", "v"}
	if !slices.Equal(got, want) {
		t.Errorf("got fields %v, want %v", got, want)
	}
}

func TestHookEntryErrorFromLoggerFields(t *testing.T) {
	var got error
	logger := New(WithWriter(&bytes.Buffer{}), WithHook(func(e *Entry) error {
		got = e.Error
		return nil
	}))
	cause := errors.New("boom")

	logger.WithFields("error", cause).Error("failed")

	if got != cause {
		t.Errorf("got Entry.Error %v, want %v", got, cause)
	}
}
