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

func TestHookEntryResolvesLazyFields(t *testing.T) {
	var got *Entry
	logger := New(WithWriter(&bytes.Buffer{}), WithHook(func(e *Entry) error {
		got = e
		return nil
	}))
	cause := errors.New("boom")

	logger.Error("failed",
		slog.Any("n", Lazy(func() any { return 7 }).Value),
		slog.Any("error", Lazy(func() any { return cause }).Value),
	)

	want := []any{"n", int64(7), "error", cause}
	if !slices.Equal(got.Fields, want) {
		t.Errorf("got fields %v, want %v", got.Fields, want)
	}
	if got.Error != cause {
		t.Errorf("got Entry.Error %v, want %v", got.Error, cause)
	}
}

type testValuer struct{}

func (testValuer) LogValue() slog.Value { return slog.StringValue("resolved") }

func TestHookEntryKeepsOtherLogValuersUnresolved(t *testing.T) {
	var got []any
	logger := New(WithWriter(&bytes.Buffer{}), WithHook(func(e *Entry) error {
		got = e.Fields
		return nil
	}))

	logger.Info("msg", "v", testValuer{})

	if _, ok := got[1].(testValuer); !ok {
		t.Errorf("expected the hook to see the testValuer itself, got %T", got[1])
	}
}

func TestLazyRunsOnceForHooksAndOnceForOutput(t *testing.T) {
	calls := 0
	logger := New(WithWriter(&bytes.Buffer{}), WithHook(func(*Entry) error { return nil }))

	logger.Info("msg", slog.Any("k", Lazy(func() any { calls++; return 1 }).Value))

	if calls != 2 {
		t.Errorf("got %d calls, want 2", calls)
	}
}

func TestLazyInDerivedLoggerRunsOnce(t *testing.T) {
	hook := WithHook(func(*Entry) error { return nil })
	tests := []struct {
		name string
		log  func(fn LazyFunc)
	}{
		{"WithFields", func(fn LazyFunc) {
			l := New(WithWriter(&bytes.Buffer{})).WithFields(slog.Any("k", Lazy(fn).Value))
			l.Info("one")
			l.Info("two")
		}},
		{"WithFields with hook", func(fn LazyFunc) {
			l := New(WithWriter(&bytes.Buffer{}), hook).WithFields(slog.Any("k", Lazy(fn).Value))
			l.Info("one")
			l.Info("two")
		}},
		{"WithDefaultFields", func(fn LazyFunc) {
			l := New(WithWriter(&bytes.Buffer{}), WithDefaultFields(slog.Any("k", Lazy(fn).Value)))
			l.Info("one")
			l.Info("two")
		}},
		{"WithDefaultFields with hook", func(fn LazyFunc) {
			l := New(WithWriter(&bytes.Buffer{}), hook, WithDefaultFields(slog.Any("k", Lazy(fn).Value)))
			l.Info("one")
			l.Info("two")
		}},
		{"slog With", func(fn LazyFunc) {
			l := slog.New(NewHandler(WithWriter(&bytes.Buffer{}))).With(slog.Any("k", Lazy(fn).Value))
			l.Info("one")
			l.Info("two")
		}},
		{"slog With and hook", func(fn LazyFunc) {
			l := slog.New(NewHandler(WithWriter(&bytes.Buffer{}), hook)).With(slog.Any("k", Lazy(fn).Value))
			l.Info("one")
			l.Info("two")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			tt.log(func() any { calls++; return 1 })
			if calls != 1 {
				t.Errorf("got %d calls, want 1", calls)
			}
		})
	}
}

func TestResolveLazyLeavesTheCallersSliceAlone(t *testing.T) {
	attrs := []slog.Attr{slog.Int("a", 1), slog.Any("k", Lazy(func() any { return 2 }).Value)}

	got := resolveLazy(attrs)

	if _, ok := attrs[1].Value.Any().(*lazyValue); !ok {
		t.Errorf("caller's slice was modified: %v", attrs[1].Value)
	}
	if v := got[1].Value.Any(); v != int64(2) {
		t.Errorf("got %v (%T), want int64(2)", v, v)
	}
}
