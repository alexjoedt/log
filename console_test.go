package log

import (
	"bytes"
	"log/slog"
	"testing"
)

func newConsoleTestLogger(buf *bytes.Buffer, opts ...Option) *Logger {
	return New(append([]Option{WithFormat(FormatConsole), WithWriter(buf), WithoutTimestamp()}, opts...)...)
}

func TestConsoleRendersLoggerFields(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf, WithDefaultFields("service", "api"))

	l.WithFields("request_id", "42").Info("msg", "k", "v")

	if want := "INFO  msg service=api request_id=42 k=v\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleQualifiesKeysWithGroupsOpenWhenAdded(t *testing.T) {
	buf := &bytes.Buffer{}
	h := NewHandler(WithFormat(FormatConsole), WithWriter(buf), WithoutTimestamp())

	slog.New(h).With("a", 1).WithGroup("req").With("id", 2).Info("msg", "k", "v")

	if want := "INFO  msg a=1 req.id=2 req.k=v\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleGroupValueUsesDottedKeys(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("msg", slog.Group("g", slog.Int("a", 1), slog.Int("b", 2)))

	if want := "INFO  msg g.a=1 g.b=2\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleEmptyGroupRendersNothing(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("msg", slog.Group("empty"))
	slog.New(NewHandler(WithFormat(FormatConsole), WithWriter(buf), WithoutTimestamp())).With(slog.Group("empty"), slog.Attr{}).Info("msg")

	if want := "INFO  msg\nINFO  msg\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleResolvesLazyValues(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("msg", Lazy(func() any { return "expensive" }))

	if want := "INFO  msg =expensive\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleDerivedLoggersDoNotShareFields(t *testing.T) {
	buf := &bytes.Buffer{}
	base := newConsoleTestLogger(buf).WithFields("a", 1)
	x := base.WithFields("x", 1)
	y := base.WithFields("y", 2)

	x.Info("m")
	y.Info("m")

	if want := "INFO  m a=1 x=1\nINFO  m a=1 y=2\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}
