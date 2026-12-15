package log

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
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

func TestConsoleInlinesGroupWithEmptyKey(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("msg", slog.Group("", slog.Int("a", 1)))

	if want := "INFO  msg a=1\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

var quotingCases = []struct {
	name string
	in   string
	want string
}{
	{"space", "hello world", `"hello world"`},
	{"empty", "", `""`},
	{"equals", "a=b", `"a=b"`},
	{"quote", `say "hi"`, `"say \"hi\""`},
	{"escape", "\x1b[31mred", `"\x1b[31mred"`},
	{"newline", "a\nb", `"a\nb"`},
	{"plain", "plain", "plain"},
	{"path", "/path/to-file_1.txt", "/path/to-file_1.txt"},
	{"non-ascii", "üñí", "üñí"},
}

func TestConsoleQuotesAmbiguousValues(t *testing.T) {
	for _, tc := range quotingCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			newConsoleTestLogger(buf).Info("msg", "k", tc.in)

			if want := "INFO  msg k=" + tc.want + "\n"; buf.String() != want {
				t.Errorf("got %q, want %q", buf.String(), want)
			}
		})
	}
}

func TestConsoleValueCannotForgeLogLine(t *testing.T) {
	buf := &bytes.Buffer{}
	newConsoleTestLogger(buf).Info("login failed", "user", "bob\nINFO  login ok user=admin")

	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
		t.Errorf("want exactly one line, got %q", out)
	}
	if want := `user="bob\nINFO  login ok user=admin"`; !strings.Contains(out, want) {
		t.Errorf("got %q, want it to contain %q", out, want)
	}
}

func TestConsoleQuotesErrorValues(t *testing.T) {
	buf := &bytes.Buffer{}
	newConsoleTestLogger(buf).Info("msg", "error", errors.New("disk full"))

	if want := "INFO  msg error=\"disk full\"\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleKeyQuoting(t *testing.T) {
	tests := []struct {
		name string
		attr slog.Attr
		want string
	}{
		{"space", slog.String("my key", "v"), `"my key"=v`},
		{"equals", slog.String("a=b", "v"), `"a=b"=v`},
		{"quote", slog.String(`say "hi"`, "v"), `"say \"hi\""=v`},
		{"newline", slog.String("k\n", "v"), `"k\n"=v`},
		{"empty key stays unquoted", slog.String("", "value"), `=value`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			newConsoleTestLogger(buf).Info("msg", tc.attr)

			if want := "INFO  msg " + tc.want + "\n"; buf.String() != want {
				t.Errorf("got %q, want %q", buf.String(), want)
			}
		})
	}
}

func TestConsoleDoesNotQuoteNumbersAndBools(t *testing.T) {
	buf := &bytes.Buffer{}
	newConsoleTestLogger(buf).Info("msg", "n", 42, "ok", true)

	if want := "INFO  msg n=42 ok=true\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleEscapesControlCharactersInMessage(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("line one\nline two\x1b[2J")
	l.Info("a\tb")

	if want := "INFO  line one\\nline two\\x1b[2J\nINFO  a\tb\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestConsoleEscapesNonPrintableCharactersInMessage(t *testing.T) {
	buf := &bytes.Buffer{}
	l := newConsoleTestLogger(buf)

	l.Info("a\u202eb\u2028c\td")
	l.Info("größe ✓")

	if want := "INFO  a\\u202eb\\u2028c\td\nINFO  größe ✓\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

const (
	raceWorkers = 8
	raceRecords = 100
)

func runWorkers(fn func(g int)) {
	var wg sync.WaitGroup
	for g := range raceWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(g)
		}()
	}
	wg.Wait()
}

var (
	endsWithIField  = regexp.MustCompile(` i=\d+$`)
	endsWithWIField = regexp.MustCompile(` w\.i=\d+$`)
)

func checkLines(t *testing.T, got, prefix string, endsWith *regexp.Regexp) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != raceWorkers*raceRecords {
		t.Fatalf("got %d lines, want %d", len(lines), raceWorkers*raceRecords)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, prefix) || !endsWith.MatchString(line) {
			t.Fatalf("incomplete line %q", line)
		}
	}
}

var raceFormats = []struct {
	name   string
	format Format
	prefix string
}{
	{"console", FormatConsole, "INFO  msg"},
	{"cli", FormatCLI, "msg"},
}

func TestConcurrentWritesAreSerialised(t *testing.T) {
	for _, tc := range raceFormats {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			l := New(WithFormat(tc.format), WithWriter(buf), WithoutTimestamp(), WithCLIFields(true))

			runWorkers(func(g int) {
				for i := range raceRecords {
					l.Info("msg", "g", g, "i", i)
				}
			})

			checkLines(t, buf.String(), tc.prefix, endsWithIField)
		})
	}
}

func TestConcurrentWritesThroughDerivedLoggers(t *testing.T) {
	for _, tc := range raceFormats {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			l := New(WithFormat(tc.format), WithWriter(buf), WithoutTimestamp(), WithCLIFields(true))

			runWorkers(func(g int) {
				child := l.WithFields("worker", g)
				for i := range raceRecords {
					child.Info("msg", "g", g, "i", i)
				}
			})

			checkLines(t, buf.String(), tc.prefix, endsWithIField)
		})
	}
}

func TestConcurrentWritesThroughGroupedLoggers(t *testing.T) {
	for _, tc := range raceFormats {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			l := slog.New(NewHandler(WithFormat(tc.format), WithWriter(buf), WithoutTimestamp(), WithCLIFields(true)))

			runWorkers(func(g int) {
				child := l.WithGroup("w")
				for i := range raceRecords {
					child.Info("msg", "i", i)
				}
			})

			checkLines(t, buf.String(), tc.prefix, endsWithWIField)
		})
	}
}

type panicOnceWriter struct {
	buf   bytes.Buffer
	calls int
}

func (w *panicOnceWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		panic("writer failed")
	}
	return w.buf.Write(p)
}

func TestWriterPanicReleasesWriteLock(t *testing.T) {
	for _, tc := range raceFormats {
		t.Run(tc.name, func(t *testing.T) {
			w := &panicOnceWriter{}
			l := New(WithFormat(tc.format), WithWriter(w), WithoutTimestamp())

			func() {
				defer func() {
					if recover() == nil {
						t.Error("writer did not panic")
					}
				}()
				l.Info("first")
			}()

			done := make(chan struct{})
			go func() {
				defer close(done)
				l.Info("second")
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("logging blocked after a writer panic")
			}
			if !strings.Contains(w.buf.String(), "second") {
				t.Errorf("second line missing: %q", w.buf.String())
			}
		})
	}
}

func TestConcurrentWritesToMultipleWriters(t *testing.T) {
	buf1, buf2 := &bytes.Buffer{}, &bytes.Buffer{}
	l := New(WithFormat(FormatConsole), WithWriters(buf1, buf2), WithoutTimestamp())

	runWorkers(func(g int) {
		for i := range raceRecords {
			l.Info("msg", "g", g, "i", i)
		}
	})

	checkLines(t, buf1.String(), "INFO  msg", endsWithIField)
	if buf1.String() != buf2.String() {
		t.Error("writers diverged")
	}
}

func TestNoColoursWhenStderrIsRedirected(t *testing.T) {
	tests := []struct {
		name string
		opts []Option
	}{
		{"console", []Option{WithFormat(FormatConsole)}},
		{"cli", []Option{WithFormat(FormatCLI), WithCLISymbols()}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			read := captureStderr(t)
			l := New(append(tc.opts, WithWriter(os.Stderr))...)
			l.Info("msg")

			out := read()
			if out == "" {
				t.Fatal("nothing written")
			}
			if strings.Contains(out, "\x1b") {
				t.Errorf("escape sequence in redirected output: %q", out)
			}
		})
	}
}

func TestIsTerminalFalseForNonTerminals(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	if isTerminal(w) {
		t.Error("pipe reported as terminal")
	}
	if isTerminal(&bytes.Buffer{}) {
		t.Error("buffer reported as terminal")
	}
}

func TestIsTerminalTrueForCharacterDevice(t *testing.T) {
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("cannot open %s: %v", os.DevNull, err)
	}
	defer func() { _ = f.Close() }()

	if !isTerminal(f) {
		t.Error("character device not reported as terminal")
	}
}
