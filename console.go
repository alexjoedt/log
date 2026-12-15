package log

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorGray   = "\033[90m"
	colorCyan   = "\033[36m"
	colorWhite  = "\033[97m"
)

// consoleHandler is a custom slog.Handler for beautiful console output.
type consoleHandler struct {
	writer       io.Writer
	mu           *sync.Mutex
	leveler      slog.Leveler
	useColors    bool
	config       *Config
	preformatted []byte
	groups       []string
}

// newConsoleHandler creates a new console handler.
func newConsoleHandler(w io.Writer, config *Config) *consoleHandler {
	return &consoleHandler{
		writer:    w,
		mu:        &sync.Mutex{},
		leveler:   config.leveler,
		useColors: isTerminal(w),
		config:    config,
		groups:    []string{},
	}
}

// isTerminal detects if the writer is a terminal (TTY).
func isTerminal(w io.Writer) bool {
	// Check if writer is os.Stdout or os.Stderr
	if f, ok := w.(*os.File); ok {
		// Check if it's a terminal using file descriptor
		fd := f.Fd()
		return isatty(int(fd))
	}
	return false
}

// isatty checks if a file descriptor is a terminal.
// This is a simplified version - for production use a library like mattn/go-isatty
func isatty(fd int) bool {
	// Simple check for Unix-like systems
	var termios [128]byte
	_, _, errno := syscallTermios(fd, &termios)
	return errno == 0
}

// Enabled reports whether the handler handles records at the given level.
func (h *consoleHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.leveler.Level()
}

// Handle formats and writes a log record.
func (h *consoleHandler) Handle(_ context.Context, r slog.Record) error {
	buf := make([]byte, 0, 1024)

	// Timestamp
	if !h.config.DisableTimestamp && h.config.TimestampFormat != "" {
		timestamp := r.Time.Format(h.config.TimestampFormat)
		if h.useColors {
			buf = append(buf, colorGray...)
		}
		buf = append(buf, timestamp...)
		if h.useColors {
			buf = append(buf, colorReset...)
		}
		buf = append(buf, ' ')
	}

	// Level with color
	level := Level(r.Level)
	buf = append(buf, h.formatLevel(level)...)
	buf = append(buf, ' ')

	// Caller info if enabled
	if h.config.ShowCaller && r.PC != 0 {
		fs := runtime.CallersFrames([]uintptr{r.PC})
		f, _ := fs.Next()
		file := filepath.Base(f.File)
		caller := file + ":" + strconv.Itoa(f.Line)

		if h.useColors {
			buf = append(buf, colorGray...)
		}
		buf = append(buf, caller...)
		if h.useColors {
			buf = append(buf, colorReset...)
		}
		buf = append(buf, ' ')
	}

	// Message
	if strings.IndexFunc(r.Message, isEscapedControl) >= 0 {
		buf = appendEscapedMessage(buf, r.Message)
	} else {
		buf = append(buf, r.Message...)
	}

	// Attributes
	buf = append(buf, h.preformatted...)
	r.Attrs(func(a slog.Attr) bool {
		buf = appendSpaced(buf, a, h.groups, h.useColors)
		return true
	})

	// Add newline
	buf = append(buf, '\n')

	// Write
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.writer.Write(buf)
	return err
}

// formatLevel formats the level with optional colors.
func (h *consoleHandler) formatLevel(level Level) string {
	var color string
	var levelStr string

	switch level {
	case TRACE:
		color = colorCyan
		levelStr = "TRACE"
	case DEBUG:
		color = colorBlue
		levelStr = "DEBUG"
	case INFO:
		color = colorWhite
		levelStr = "INFO "
	case WARN:
		color = colorYellow
		levelStr = "WARN "
	case ERROR:
		color = colorRed
		levelStr = "ERROR"
	case FATAL:
		color = colorRed
		levelStr = "FATAL"
	default:
		color = colorWhite
		levelStr = "UNKNOWN"
	}

	if h.useColors {
		return fmt.Sprintf("%s%s%s", color, levelStr, colorReset)
	}
	return fmt.Sprintf("%s", levelStr)
}

// appendSpaced appends a preceded by a space, or nothing if a renders nothing.
func appendSpaced(buf []byte, a slog.Attr, groups []string, useColors bool) []byte {
	pre := len(buf)
	buf = append(buf, ' ')
	buf, wrote := appendAttr(buf, a, groups, useColors)
	if !wrote {
		buf = buf[:pre]
	}
	return buf
}

// appendAttr appends a single slog.Attr as key=value to buf. Group values
// are flattened to dotted keys. groups is the current group prefix stack.
// It returns the updated buffer and whether any content was written.
// Callers must add a separator (space) only when this returns true.
func appendAttr(buf []byte, a slog.Attr, groups []string, useColors bool) ([]byte, bool) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return buf, false
	}

	if a.Value.Kind() == slog.KindGroup {
		newGroups := groups
		if a.Key != "" {
			newGroups = append(groups[:len(groups):len(groups)], a.Key)
		}
		n := len(buf)
		for _, ga := range a.Value.Group() {
			attrStart := len(buf)
			if len(buf) > n {
				buf = append(buf, ' ')
			}
			var wrote bool
			buf, wrote = appendAttr(buf, ga, newGroups, useColors)
			if !wrote {
				buf = buf[:attrStart]
			}
		}
		return buf, len(buf) > n
	}

	key := a.Key
	if len(groups) > 0 {
		key = strings.Join(groups, ".") + "." + key
	}

	if useColors {
		buf = append(buf, colorCyan...)
	}
	// An empty key (as Lazy produces) stays unquoted.
	if key != "" && needsQuoting(key) {
		buf = strconv.AppendQuote(buf, key)
	} else {
		buf = append(buf, key...)
	}
	if useColors {
		buf = append(buf, colorReset...)
	}
	buf = append(buf, '=')
	return appendValue(buf, a.Value), true
}

// appendValue formats a slog.Value into buf.
func appendValue(buf []byte, v slog.Value) []byte {
	switch v.Kind() {
	case slog.KindString:
		return appendQuotedIfNeeded(buf, v.String())
	case slog.KindInt64:
		return strconv.AppendInt(buf, v.Int64(), 10)
	case slog.KindUint64:
		return strconv.AppendUint(buf, v.Uint64(), 10)
	case slog.KindFloat64:
		return strconv.AppendFloat(buf, v.Float64(), 'f', -1, 64)
	case slog.KindBool:
		return strconv.AppendBool(buf, v.Bool())
	case slog.KindTime:
		return append(buf, v.Time().Format(time.RFC3339)...)
	case slog.KindDuration:
		return append(buf, v.Duration().String()...)
	default:
		return appendQuotedIfNeeded(buf, fmt.Sprint(v.Any()))
	}
}

func appendQuotedIfNeeded(buf []byte, s string) []byte {
	if needsQuoting(s) {
		return strconv.AppendQuote(buf, s)
	}
	return append(buf, s...)
}

// needsQuoting reports whether s would be ambiguous in a key=value line.
func needsQuoting(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if r == ' ' || r == '=' || r == '"' || !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}

func isEscapedControl(r rune) bool {
	return r != '\t' && unicode.IsControl(r)
}

// appendEscapedMessage appends msg with control characters other than tab
// escaped like strconv.Quote does, without the surrounding quotes.
func appendEscapedMessage(buf []byte, msg string) []byte {
	for i := 0; i < len(msg); {
		r, size := utf8.DecodeRuneInString(msg[i:])
		if isEscapedControl(r) {
			q := strconv.QuoteRune(r)
			buf = append(buf, q[1:len(q)-1]...)
		} else {
			buf = append(buf, msg[i:i+size]...)
		}
		i += size
	}
	return buf
}

// WithAttrs returns a new handler with additional attributes.
func (h *consoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	pre := append([]byte(nil), h.preformatted...)
	for _, a := range attrs {
		pre = appendSpaced(pre, a, h.groups, h.useColors)
	}

	return &consoleHandler{
		writer:       h.writer,
		mu:           h.mu,
		leveler:      h.leveler,
		useColors:    h.useColors,
		config:       h.config,
		preformatted: pre,
		groups:       h.groups,
	}
}

// WithGroup returns a new handler with a group name.
func (h *consoleHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	newGroups := make([]string, len(h.groups)+1)
	copy(newGroups, h.groups)
	newGroups[len(h.groups)] = name

	return &consoleHandler{
		writer:       h.writer,
		mu:           h.mu,
		leveler:      h.leveler,
		useColors:    h.useColors,
		config:       h.config,
		preformatted: h.preformatted,
		groups:       newGroups,
	}
}

// syscallTermios is a platform-specific syscall for terminal detection.
// For simplicity, we'll implement a basic version.
func syscallTermios(fd int, termios *[128]byte) (uintptr, uintptr, int) {
	// This is a simplified placeholder
	// In production, use golang.org/x/term or mattn/go-isatty
	if fd == int(os.Stdout.Fd()) || fd == int(os.Stderr.Fd()) {
		return 0, 0, 0
	}
	return 0, 0, 1
}
