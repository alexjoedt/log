package log

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestCLIHelpersKeepTheirSymbolBehindHooks(t *testing.T) {
	buf := &bytes.Buffer{}
	var levels []Level
	logger := NewCLILogger(WithWriter(buf), WithHook(func(e *Entry) error {
		levels = append(levels, e.Level)
		return nil
	}))

	logger.Success("done")
	logger.Failure("bad")
	logger.Step("next")

	if want := "✓ done\n✗ bad\n• next\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
	if len(levels) != 3 || levels[0] != INFO || levels[1] != ERROR || levels[2] != INFO {
		t.Errorf("expected hooks to see INFO, ERROR, INFO, got %v", levels)
	}
}

func TestCLIHelpersRespectLevel(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := NewCLILogger(WithWriter(buf), WithLevel(ERROR))

	logger.Success("done")
	logger.Step("next")
	logger.Failure("bad")

	if want := "✗ bad\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestCLIHelpersRenderMessageOnly(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := NewCLILogger(WithWriter(buf)).WithFields("request_id", "42")

	logger.Success("done")
	logger.Info("info")

	if want := "✓ done\n• info request_id=42\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestCLIQualifiesKeysWithGroupsOpenWhenAdded(t *testing.T) {
	buf := &bytes.Buffer{}
	h := NewHandler(WithFormat(FormatCLI), WithWriter(buf), WithCLIFields(true))

	slog.New(h).With("a", 1).WithGroup("req").With("id", 2).Info("msg", "k", "v")

	if want := "msg a=1 req.id=2 req.k=v\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestCLIQuotesAmbiguousValues(t *testing.T) {
	for _, tc := range quotingCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			NewCLILogger(WithWriter(buf)).Info("msg", "k", tc.in)

			if want := "• msg k=" + tc.want + "\n"; buf.String() != want {
				t.Errorf("got %q, want %q", buf.String(), want)
			}
		})
	}
}

func TestCLIKeepsMessageUnchanged(t *testing.T) {
	buf := &bytes.Buffer{}
	NewCLILogger(WithWriter(buf)).Info("line one\nline two")

	if want := "• line one\nline two\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}
